package llm

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"google.golang.org/genai"
)

const (
	defaultVideoPollInterval = 15 * time.Second
	defaultVideoMaxPolls     = 40
	maxDownloadedVideoBytes  = 512 << 20
)

type GeneratedVideo struct {
	Bytes        []byte
	MimeType     string
	ProviderKind string
	Model        string
	URI          string
}

type VideoGenerationRequest struct {
	Prompt           string
	AspectRatio      string
	Resolution       string
	NegativePrompt   string
	PersonGeneration string
	DurationSeconds  int32
	FPS              int32
	GenerateAudio    *bool
	PollInterval     time.Duration
	MaxPolls         int
	InputImage       *ContentPart
}

func GenerateVideoWithResolvedConfig(ctx context.Context, cfg ResolvedGatewayConfig, req VideoGenerationRequest) (GeneratedVideo, error) {
	req.Prompt = strings.TrimSpace(req.Prompt)
	if req.Prompt == "" && req.InputImage == nil {
		return GeneratedVideo{}, GatewayError{ErrorClass: ErrorClassConfigInvalid, Message: "video generation prompt or input image is required"}
	}
	switch cfg.ProtocolKind {
	case ProtocolKindGeminiGenerateContent:
		if cfg.Gemini == nil {
			return GeneratedVideo{}, GatewayError{ErrorClass: ErrorClassConfigInvalid, Message: "missing gemini protocol config"}
		}
		gateway := NewGeminiGatewaySDK(GeminiGatewayConfig{Transport: cfg.Transport, Protocol: *cfg.Gemini}).(*geminiSDKGateway)
		return gateway.GenerateVideo(ctx, cfg.Model, req)
	default:
		return GeneratedVideo{}, GatewayError{ErrorClass: ErrorClassConfigInvalid, Message: fmt.Sprintf("video generation unsupported for protocol: %s", cfg.ProtocolKind)}
	}
}

func (g *geminiSDKGateway) GenerateVideo(ctx context.Context, model string, req VideoGenerationRequest) (GeneratedVideo, error) {
	if g == nil {
		return GeneratedVideo{}, GatewayError{ErrorClass: ErrorClassConfigMissing, Message: "gemini gateway is not initialized"}
	}
	if g.configErr != nil {
		return GeneratedVideo{}, GatewayError{ErrorClass: ErrorClassConfigInvalid, Message: g.configErr.Error()}
	}
	if g.transport.baseURLErr != nil {
		return GeneratedVideo{}, GatewayError{ErrorClass: ErrorClassConfigInvalid, Message: "Gemini base_url blocked", Details: map[string]any{"reason": g.transport.baseURLErr.Error()}}
	}
	client, err := g.vertexClient(ctx)
	if err != nil {
		return GeneratedVideo{}, err
	}
	source := &genai.GenerateVideosSource{Prompt: strings.TrimSpace(req.Prompt)}
	if req.InputImage != nil {
		mimeType, data, err := modelInputImage(*req.InputImage)
		if err != nil {
			return GeneratedVideo{}, GatewayError{ErrorClass: ErrorClassConfigInvalid, Message: "video input image encoding failed", Details: map[string]any{"reason": err.Error()}}
		}
		source.Image = &genai.Image{ImageBytes: data, MIMEType: mimeType}
	}
	operation, err := client.Models.GenerateVideosFromSource(ctx, strings.TrimSpace(model), source, vertexVideoGenerationConfig(req))
	if err != nil {
		return GeneratedVideo{}, geminiSDKErrorToGateway(err, 0)
	}
	pollInterval := req.PollInterval
	if pollInterval <= 0 {
		pollInterval = defaultVideoPollInterval
	}
	maxPolls := req.MaxPolls
	if maxPolls <= 0 {
		maxPolls = defaultVideoMaxPolls
	}
	for polls := 0; operation != nil && !operation.Done && polls < maxPolls; polls++ {
		timer := time.NewTimer(pollInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return GeneratedVideo{}, ctx.Err()
		case <-timer.C:
		}
		operation, err = client.Operations.GetVideosOperation(ctx, operation, nil)
		if err != nil {
			return GeneratedVideo{}, geminiSDKErrorToGateway(err, 0)
		}
	}
	if operation == nil {
		return GeneratedVideo{}, GatewayError{ErrorClass: ErrorClassProviderNonRetryable, Message: "video generation returned no operation"}
	}
	if !operation.Done {
		return GeneratedVideo{}, GatewayError{ErrorClass: ErrorClassProviderRetryable, Message: "video generation operation did not complete before polling limit", Details: map[string]any{"operation": operation.Name}}
	}
	if len(operation.Error) > 0 {
		return GeneratedVideo{}, GatewayError{ErrorClass: ErrorClassProviderNonRetryable, Message: "video generation operation failed", Details: operation.Error}
	}
	return generatedVideoFromOperation(ctx, operation, strings.TrimSpace(model), g.transport.client)
}

func vertexVideoGenerationConfig(req VideoGenerationRequest) *genai.GenerateVideosConfig {
	cfg := &genai.GenerateVideosConfig{NumberOfVideos: 1}
	if req.AspectRatio != "" {
		cfg.AspectRatio = strings.TrimSpace(req.AspectRatio)
	}
	if req.Resolution != "" {
		cfg.Resolution = strings.TrimSpace(req.Resolution)
	}
	if req.NegativePrompt != "" {
		cfg.NegativePrompt = strings.TrimSpace(req.NegativePrompt)
	}
	if req.PersonGeneration != "" {
		cfg.PersonGeneration = strings.TrimSpace(req.PersonGeneration)
	}
	if req.DurationSeconds > 0 {
		cfg.DurationSeconds = &req.DurationSeconds
	}
	if req.FPS > 0 {
		cfg.FPS = &req.FPS
	}
	if req.GenerateAudio != nil {
		cfg.GenerateAudio = req.GenerateAudio
	}
	return cfg
}

func generatedVideoFromOperation(ctx context.Context, operation *genai.GenerateVideosOperation, model string, client *http.Client) (GeneratedVideo, error) {
	if operation.Response == nil || len(operation.Response.GeneratedVideos) == 0 {
		return GeneratedVideo{}, GatewayError{ErrorClass: ErrorClassProviderNonRetryable, Message: "video generation response contained no generated video"}
	}
	video := operation.Response.GeneratedVideos[0].Video
	if video == nil {
		return GeneratedVideo{}, GatewayError{ErrorClass: ErrorClassProviderNonRetryable, Message: "video generation response contained empty video"}
	}
	if len(video.VideoBytes) == 0 {
		downloaded, contentType, err := downloadGeneratedVideoURI(ctx, client, strings.TrimSpace(video.URI))
		if err != nil {
			return GeneratedVideo{}, err
		}
		video.VideoBytes = downloaded
		if strings.TrimSpace(video.MIMEType) == "" {
			video.MIMEType = contentType
		}
	}
	mimeType := strings.TrimSpace(video.MIMEType)
	if mimeType == "" {
		mimeType = http.DetectContentType(video.VideoBytes)
	}
	if !strings.HasPrefix(strings.ToLower(mimeType), "video/") {
		mimeType = "video/mp4"
	}
	return GeneratedVideo{Bytes: video.VideoBytes, MimeType: mimeType, ProviderKind: "zenmux", Model: model, URI: strings.TrimSpace(video.URI)}, nil
}

func downloadGeneratedVideoURI(ctx context.Context, client *http.Client, uri string) ([]byte, string, error) {
	if uri == "" {
		return nil, "", GatewayError{ErrorClass: ErrorClassProviderNonRetryable, Message: "video generation returned no downloadable bytes or URI"}
	}
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, uri, nil)
	if err != nil {
		return nil, "", GatewayError{ErrorClass: ErrorClassProviderNonRetryable, Message: "video generation returned an invalid URI", Details: map[string]any{"uri": uri, "reason": err.Error()}}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", GatewayError{ErrorClass: ErrorClassProviderRetryable, Message: "download generated video failed", Details: map[string]any{"uri": uri, "reason": err.Error()}}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, "", GatewayError{ErrorClass: classifyHTTPStatus(resp.StatusCode), Message: fmt.Sprintf("download generated video failed with HTTP %d", resp.StatusCode), Details: map[string]any{"uri": uri, "status": resp.StatusCode}}
	}
	limited := io.LimitReader(resp.Body, maxDownloadedVideoBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, "", GatewayError{ErrorClass: ErrorClassProviderRetryable, Message: "read generated video failed", Details: map[string]any{"uri": uri, "reason": err.Error()}}
	}
	if len(data) > maxDownloadedVideoBytes {
		return nil, "", GatewayError{ErrorClass: ErrorClassProviderNonRetryable, Message: "generated video is too large to download", Details: map[string]any{"uri": uri, "max_bytes": maxDownloadedVideoBytes}}
	}
	contentType := strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0])
	return data, contentType, nil
}
