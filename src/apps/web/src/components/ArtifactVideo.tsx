import { useCallback, useEffect, useState } from 'react'
import { Download, ExternalLink } from 'lucide-react'
import { apiBaseUrl } from '@arkloop/shared/api'
import type { ArtifactRef } from '../storage'

type Props = {
  artifact: ArtifactRef
  accessToken: string
  pathPrefix?: string
}

export function ArtifactVideo({ artifact, accessToken, pathPrefix = '/v1/artifacts' }: Props) {
  const [blobUrl, setBlobUrl] = useState<string | null>(null)
  const [error, setError] = useState(false)

  useEffect(() => {
    let cancelled = false
    const url = `${apiBaseUrl()}${pathPrefix}/${artifact.key}`
    fetch(url, { headers: { Authorization: `Bearer ${accessToken}` } })
      .then((res) => {
        if (!res.ok) throw new Error(`${res.status}`)
        return res.blob()
      })
      .then((blob) => {
        if (!cancelled) setBlobUrl(URL.createObjectURL(blob))
      })
      .catch(() => {
        if (!cancelled) setError(true)
      })
    return () => { cancelled = true }
  }, [artifact.key, accessToken, pathPrefix])

  useEffect(() => {
    return () => { if (blobUrl) URL.revokeObjectURL(blobUrl) }
  }, [blobUrl])

  const handleDownload = useCallback(() => {
    if (!blobUrl) return
    const a = document.createElement('a')
    a.href = blobUrl
    a.download = artifact.filename
    a.click()
  }, [blobUrl, artifact.filename])

  if (error) return null

  return (
    <div
      style={{
        width: 'min(100%, 620px)',
        border: '0.5px solid var(--c-border-subtle)',
        borderRadius: 8,
        padding: 8,
        background: 'var(--c-bg-sub)',
        margin: '8px 0',
      }}
    >
      {blobUrl ? (
        <video
          src={blobUrl}
          controls
          playsInline
          preload="metadata"
          style={{
            width: '100%',
            maxHeight: '70vh',
            display: 'block',
            borderRadius: 6,
            background: 'var(--c-bg-deep)',
          }}
        />
      ) : (
        <div
          className="attachment-shimmer"
          style={{ width: '100%', aspectRatio: '16 / 9', borderRadius: 6, background: 'var(--c-bg-deep)' }}
        />
      )}
      <div style={{ display: 'flex', alignItems: 'center', gap: 6, marginTop: 8 }}>
        <a
          href={blobUrl ?? undefined}
          target="_blank"
          rel="noopener noreferrer"
          draggable={false}
          style={{
            display: 'inline-flex',
            alignItems: 'center',
            gap: 8,
            minWidth: 0,
            padding: '7px 12px',
            borderRadius: 8,
            border: '0.5px solid var(--c-border-subtle)',
            background: 'var(--c-bg-page)',
            color: 'var(--c-text-primary)',
            fontSize: 13,
            textDecoration: 'none',
          }}
        >
          <span style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>{artifact.filename}</span>
          <ExternalLink size={14} style={{ color: 'var(--c-text-icon)', flexShrink: 0 }} />
        </a>
        <button
          type="button"
          onClick={handleDownload}
          disabled={!blobUrl}
          title="Download"
          style={{
            display: 'inline-flex',
            alignItems: 'center',
            justifyContent: 'center',
            width: 34,
            height: 34,
            borderRadius: 8,
            border: '0.5px solid var(--c-border-subtle)',
            background: 'var(--c-bg-page)',
            color: 'var(--c-text-icon)',
            cursor: blobUrl ? 'pointer' : 'default',
            opacity: blobUrl ? 1 : 0.5,
          }}
        >
          <Download size={15} />
        </button>
      </div>
    </div>
  )
}
