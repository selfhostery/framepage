import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Dialog } from 'radix-ui'
import { Play, X } from 'lucide-react'
import { videoThumbUrl, type Video } from '../api/catalog'
import { cn } from '@/lib/utils'
import type { VideoPlayer } from '../lib/useVideoPlayer'
import { embedUrl, videoTypeName, watchUrl } from '../lib/videos'

/** The picture of a video: our cached thumbnail, a calm ground while it loads or when YouTube had none. */
export function VideoThumb({ video, className }: { video: Video; className?: string }) {
  const [failedKey, setFailedKey] = useState<string | null>(null)
  return (
    <div className={cn('relative aspect-video overflow-hidden rounded-xl bg-gradient-to-br from-brand to-muted', className)}>
      {failedKey !== video.key && (
        <img
          src={videoThumbUrl(video.key)}
          alt=""
          loading="lazy"
          decoding="async"
          onError={() => setFailedKey(video.key)}
          className="size-full object-cover"
        />
      )}
    </div>
  )
}

/** The round play mark over a thumbnail (decoration: the button around it has the name). */
export function PlayBadge({ big = false }: { big?: boolean }) {
  return (
    <span
      aria-hidden="true"
      className={cn(
        'absolute top-1/2 left-1/2 grid -translate-x-1/2 -translate-y-1/2 place-items-center rounded-full bg-brand/75 text-white ring-1 ring-white/40 transition group-hover:bg-brand/90',
        big ? 'size-16 min-[600px]:size-20' : 'size-11',
      )}
    >
      <Play fill="currentColor" strokeWidth={0} className={big ? 'size-7 min-[600px]:size-9' : 'size-5'} />
    </span>
  )
}

/** A video as a card: the thumbnail with a play mark, the name (two lines at most) and the kind under it. */
export function VideoCard({ video, selected = false, onSelect }: { video: Video; selected?: boolean; onSelect: () => void }) {
  const { t } = useTranslation()
  return (
    <button
      type="button"
      onClick={onSelect}
      aria-current={selected ? 'true' : undefined}
      className="group flex w-full flex-col gap-2 rounded-xl text-left"
    >
      <span className={cn('relative block rounded-xl', selected && 'ring-2 ring-accent-text ring-offset-2 ring-offset-bg')}>
        <VideoThumb video={video} />
        <PlayBadge />
      </span>
      <span className="line-clamp-2 text-sm leading-snug font-bold group-hover:underline">{video.name}</span>
      <span className="text-[13px] leading-snug text-muted">{videoTypeName(t, video.type)}</span>
    </button>
  )
}

/** "Open on YouTube ↗", a link the user follows on purpose. */
export function YouTubeLink({ video, className }: { video: Video; className?: string }) {
  const { t } = useTranslation()
  return (
    <a href={watchUrl(video.key)} target="_blank" rel="noopener noreferrer" className={cn('text-sm font-bold text-accent-text hover:underline', className)}>
      {t('videos.openOnYouTube')}
    </a>
  )
}

/** The YouTube player itself; it exists only once it is rendered, which happens on a press of "play". */
export function VideoFrame({ video, className }: { video: Video; className?: string }) {
  const src = embedUrl(video.key)
  if (!src) return null
  return (
    <iframe
      src={src}
      title={video.name}
      allow="autoplay; encrypted-media; picture-in-picture; fullscreen"
      allowFullScreen
      referrerPolicy="strict-origin-when-cross-origin"
      className={cn('aspect-video w-full rounded-xl border-0 bg-brand', className)}
    />
  )
}

/**
 * The player overlay: a dark scrim and a 16:9 frame up to 960 px, the name and
 * "Open on YouTube" under it. Closes with the button, Escape or a click outside, and
 * the focus goes back to what opened it. The iframe is created only while it is open.
 */
export function PlayerOverlay({ player: { video, close, restoreFocus } }: { player: VideoPlayer }) {
  const { t } = useTranslation()
  return (
    <Dialog.Root open={video !== null} onOpenChange={(open) => !open && close()}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-40 bg-brand/90 backdrop-blur-sm data-[state=open]:animate-in data-[state=open]:fade-in-0 motion-reduce:animate-none" />
        <Dialog.Content
          aria-describedby={undefined}
          onCloseAutoFocus={(e) => {
            // Radix gives the focus back only to a Dialog.Trigger; the buttons that open this one are elsewhere.
            e.preventDefault()
            restoreFocus()
          }}
          className="fixed top-1/2 left-1/2 z-50 flex w-[min(960px,calc(100vw-2rem))] max-h-[calc(100dvh-2rem)] -translate-x-1/2 -translate-y-1/2 flex-col gap-3 text-white"
        >
          <div className="flex justify-end">
            <Dialog.Close className="inline-flex min-h-11 items-center gap-1.5 rounded-lg px-3 text-sm font-bold text-white hover:bg-white/15">
              <X aria-hidden="true" strokeWidth={1.75} className="size-5" />
              {t('videos.close')}
            </Dialog.Close>
          </div>
          {video && (
            <>
              <VideoFrame video={video} />
              <div className="flex flex-wrap items-baseline justify-between gap-x-6 gap-y-1">
                <Dialog.Title className="min-w-0 text-fluid-base font-bold">{video.name}</Dialog.Title>
                <YouTubeLink video={video} className="text-white underline-offset-4 hover:underline" />
              </div>
            </>
          )}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
