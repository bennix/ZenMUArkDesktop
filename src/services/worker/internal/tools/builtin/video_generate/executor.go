package videogenerate

import (
	"context"
	"encoding/json"
	"fmt"
	"mime"
	"path/filepath"
	"strings"
	"time"

	sharedconfig "arkloop/services/shared/config"
	"arkloop/services/shared/objectstore"
	workerdata "arkloop/services/worker/internal/data"
	"arkloop/services/worker/internal/llm"
	"arkloop/services/worker/internal/pipeline"
	"arkloop/services/worker/internal/routing"
	"arkloop/services/worker/internal/tools"

	"github.com/google/uuid"
)

const (
	videoGenerateConfigKey    = "video_generative.model"
	defaultGeneratedVideoName = "generated-video"
)

type ToolExecutor struct {
	store         objectstore.Store
	db            workerdata.QueryDB
	config        sharedconfig.Resolver
	routingLoader *routing.ConfigLoader
	generate      func(context.Context, llm.ResolvedGatewayConfig, llm.VideoGenerationRequest) (llm.GeneratedVideo, error)
}

func NewToolExecutor(
	store objectstore.Store,
	db workerdata.QueryDB,
	config sharedconfig.Resolver,
	routingLoader *routing.ConfigLoader,
) *ToolExecutor {
	return &ToolExecutor{
		store:         store,
		db:            db,
		config:        config,
		routingLoader: routingLoader,
		generate:      llm.GenerateVideoWithResolvedConfig,
	}
}

func (e *ToolExecutor) Execute(
	ctx context.Context,
	_ string,
	args map[string]any,
	execCtx tools.ExecutionContext,
	_ string,
) tools.ExecutionResult {
	started := time.Now()
	if e == nil || e.store == nil {
		return errResult("tool.not_configured", "video generation storage is not configured", started)
	}
	if execCtx.AccountID == nil {
		return errResult("tool.execution_failed", "account context is required", started)
	}
	prompt := strings.TrimSpace(stringArg(args, "prompt"))
	if prompt == "" {
		return errResult("tool.args_invalid", "parameter prompt is required", started)
	}
	selected, err := e.resolveSelectedRoute(ctx, *execCtx.AccountID, execCtx.RunID)
	if err != nil {
		return errResult("tool.not_configured", err.Error(), started)
	}
	resolved, err := pipeline.ResolveGatewayConfigFromSelectedRoute(*selected, false, 0)
	if err != nil {
		return errResult("tool.execution_failed", fmt.Sprintf("resolve video model failed: %s", err.Error()), started)
	}
	request := llm.VideoGenerationRequest{
		Prompt:          prompt,
		AspectRatio:     strings.TrimSpace(stringArg(args, "aspect_ratio")),
		Resolution:      strings.TrimSpace(stringArg(args, "resolution")),
		NegativePrompt:  strings.TrimSpace(stringArg(args, "negative_prompt")),
		DurationSeconds: int32Arg(args, "duration_seconds"),
		FPS:             int32Arg(args, "fps"),
		GenerateAudio:   boolPtrArg(args, "generate_audio"),
	}
	if inputImages := tools.ReferenceImagesFromPipelineRC(execCtx.PipelineRC, 1); len(inputImages) > 0 {
		request.InputImage = &inputImages[0]
	}
	generator := e.generate
	if generator == nil {
		generator = llm.GenerateVideoWithResolvedConfig
	}
	video, err := generator(ctx, resolved, request)
	if err != nil {
		return errResultWithDetails(errorClassForGenerateError(err), err.Error(), errorDetailsForGenerateError(err), started)
	}
	if len(video.Bytes) == 0 {
		return errResult("tool.execution_failed", "video provider returned empty video bytes", started)
	}
	contentType := normalizeVideoContentType(video.MimeType)
	filename := defaultGeneratedVideoName + fileExtForContentType(contentType)
	key := buildArtifactKey(execCtx, filename)
	var threadID *string
	if execCtx.ThreadID != nil {
		value := execCtx.ThreadID.String()
		threadID = &value
	}
	metadata := objectstore.ArtifactMetadata(objectstore.ArtifactOwnerKindRun, execCtx.RunID.String(), execCtx.AccountID.String(), threadID)
	if err := e.store.PutObject(ctx, key, video.Bytes, objectstore.PutOptions{ContentType: contentType, Metadata: metadata}); err != nil {
		return errResult("tool.upload_failed", fmt.Sprintf("save generated video failed: %s", err.Error()), started)
	}
	result := map[string]any{
		"provider":  video.ProviderKind,
		"model":     video.Model,
		"mime_type": contentType,
		"bytes":     len(video.Bytes),
		"artifacts": []map[string]any{
			{
				"key":       key,
				"filename":  filename,
				"size":      len(video.Bytes),
				"mime_type": contentType,
				"title":     defaultGeneratedVideoName,
				"display":   "inline",
			},
		},
	}
	if strings.TrimSpace(video.URI) != "" {
		result["provider_uri"] = strings.TrimSpace(video.URI)
	}
	return tools.ExecutionResult{ResultJSON: result, DurationMs: durationMs(started)}
}

func (e *ToolExecutor) IsAvailableForAccount(ctx context.Context, accountID uuid.UUID) bool {
	if accountID == uuid.Nil {
		return false
	}
	_, err := e.resolveSelectedRoute(ctx, accountID, uuid.Nil)
	return err == nil
}

func (e *ToolExecutor) resolveSelectedRoute(ctx context.Context, accountID uuid.UUID, runID uuid.UUID) (*routing.SelectedProviderRoute, error) {
	if e.routingLoader == nil {
		return nil, fmt.Errorf("video generation routing is not configured")
	}
	selector := ""
	if e.db != nil && runID != uuid.Nil {
		selector = strings.TrimSpace(e.runGenerationModelOverride(ctx, runID, "video"))
	}
	if selector == "" && e.db != nil {
		_ = e.db.QueryRow(ctx,
			`SELECT value FROM account_entitlement_overrides
			  WHERE account_id = $1 AND key = $2
			    AND (expires_at IS NULL OR expires_at > CURRENT_TIMESTAMP)
			  LIMIT 1`,
			accountID, videoGenerateConfigKey,
		).Scan(&selector)
	}
	selector = strings.TrimSpace(selector)
	if selector == "" && e.config != nil {
		if value, err := e.config.Resolve(ctx, videoGenerateConfigKey, sharedconfig.Scope{}); err == nil {
			selector = strings.TrimSpace(value)
		}
	}
	if selector == "" {
		return nil, fmt.Errorf("video generation model is not configured")
	}
	cfg, err := e.routingLoader.Load(ctx, &accountID)
	if err != nil {
		return nil, fmt.Errorf("load video routing config failed: %w", err)
	}
	credName, modelName, exact := splitModelSelector(selector)
	if exact {
		if route, cred, ok := cfg.GetHighestPriorityRouteByCredentialAndModel(credName, modelName, map[string]any{}); ok {
			selected := routing.CoerceZenMuxGenerationRoute(routing.SelectedProviderRoute{Route: route, Credential: cred})
			return &selected, nil
		}
		if route, cred, ok := cfg.GetHighestPriorityRouteByCredentialName(credName, map[string]any{}); ok {
			route.Model = modelName
			selected := routing.CoerceZenMuxGenerationRoute(routing.SelectedProviderRoute{Route: route, Credential: cred})
			return &selected, nil
		}
		return nil, fmt.Errorf("video generation route not found for selector: %s", selector)
	}
	if route, cred, ok := cfg.GetHighestPriorityRouteByModel(selector, map[string]any{}); ok {
		selected := routing.CoerceZenMuxGenerationRoute(routing.SelectedProviderRoute{Route: route, Credential: cred})
		return &selected, nil
	}
	return nil, fmt.Errorf("video generation route not found for selector: %s", selector)
}

func (e *ToolExecutor) runGenerationModelOverride(ctx context.Context, runID uuid.UUID, task string) string {
	var raw string
	if err := e.db.QueryRow(ctx,
		`SELECT data_json FROM run_events
		  WHERE run_id = $1 AND type = 'run.started'
		  ORDER BY seq ASC LIMIT 1`,
		runID,
	).Scan(&raw); err != nil {
		return ""
	}
	var data map[string]any
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		return ""
	}
	rawTask, _ := data["generation_task"].(string)
	if !strings.EqualFold(strings.TrimSpace(rawTask), task) {
		return ""
	}
	model, _ := data["generation_model"].(string)
	return strings.TrimSpace(model)
}

func splitModelSelector(selector string) (string, string, bool) {
	parts := strings.SplitN(strings.TrimSpace(selector), "^", 2)
	if len(parts) != 2 {
		return "", strings.TrimSpace(selector), false
	}
	credentialName := strings.TrimSpace(parts[0])
	modelName := strings.TrimSpace(parts[1])
	if credentialName == "" || modelName == "" {
		return "", strings.TrimSpace(selector), false
	}
	return credentialName, modelName, true
}

func buildArtifactKey(execCtx tools.ExecutionContext, filename string) string {
	accountID := "_anonymous"
	if execCtx.AccountID != nil {
		accountID = execCtx.AccountID.String()
	}
	return filepath.ToSlash(fmt.Sprintf("%s/%s/%s", accountID, execCtx.RunID.String(), filename))
}

func normalizeVideoContentType(contentType string) string {
	cleaned := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	if strings.HasPrefix(cleaned, "video/") {
		return cleaned
	}
	return "video/mp4"
}

func fileExtForContentType(contentType string) string {
	switch strings.ToLower(strings.TrimSpace(contentType)) {
	case "video/mp4":
		return ".mp4"
	case "video/webm":
		return ".webm"
	case "video/quicktime":
		return ".mov"
	default:
		exts, err := mime.ExtensionsByType(contentType)
		if err == nil && len(exts) > 0 {
			return exts[0]
		}
		return ".mp4"
	}
}

func stringArg(args map[string]any, key string) string {
	if args == nil {
		return ""
	}
	if value, ok := args[key].(string); ok {
		return value
	}
	return ""
}

func int32Arg(args map[string]any, key string) int32 {
	if args == nil {
		return 0
	}
	switch value := args[key].(type) {
	case int:
		return int32(value)
	case int32:
		return value
	case int64:
		return int32(value)
	case float64:
		return int32(value)
	default:
		return 0
	}
}

func boolPtrArg(args map[string]any, key string) *bool {
	if args == nil {
		return nil
	}
	if value, ok := args[key].(bool); ok {
		return &value
	}
	return nil
}

func errResult(errorClass, message string, started time.Time) tools.ExecutionResult {
	return errResultWithDetails(errorClass, message, nil, started)
}

func errResultWithDetails(errorClass, message string, details map[string]any, started time.Time) tools.ExecutionResult {
	return tools.ExecutionResult{
		Error:      &tools.ExecutionError{ErrorClass: errorClass, Message: message, Details: copyMap(details)},
		DurationMs: durationMs(started),
	}
}

func errorClassForGenerateError(err error) string {
	if err == nil {
		return "tool.execution_failed"
	}
	if gatewayErr, ok := err.(llm.GatewayError); ok {
		return gatewayErr.ErrorClass
	}
	if gatewayErr, ok := err.(*llm.GatewayError); ok && gatewayErr != nil {
		return gatewayErr.ErrorClass
	}
	return "tool.execution_failed"
}

func errorDetailsForGenerateError(err error) map[string]any {
	if err == nil {
		return nil
	}
	if gatewayErr, ok := err.(llm.GatewayError); ok {
		return copyMap(gatewayErr.Details)
	}
	if gatewayErr, ok := err.(*llm.GatewayError); ok && gatewayErr != nil {
		return copyMap(gatewayErr.Details)
	}
	return nil
}

func copyMap(src map[string]any) map[string]any {
	if len(src) == 0 {
		return nil
	}
	dst := make(map[string]any, len(src))
	for key, value := range src {
		dst[key] = value
	}
	return dst
}

func durationMs(started time.Time) int {
	elapsed := time.Since(started)
	if elapsed < 0 {
		return 0
	}
	return int(elapsed / time.Millisecond)
}
