import { useCallback, useRef, useState } from 'react'
import type { Video } from '../api/catalog'

/**
 * The state behind the player overlay: the video being played (null: the overlay
 * is closed and no player exists) and what to give the focus back to when it closes.
 * The overlay is opened from several buttons, not one trigger, so it has to remember
 * which of them was pressed.
 */
export function useVideoPlayer() {
  const [video, setVideo] = useState<Video | null>(null)
  const opener = useRef<HTMLElement | null>(null)
  const play = useCallback((v: Video) => {
    opener.current = document.activeElement instanceof HTMLElement ? document.activeElement : null
    setVideo(v)
  }, [])
  const close = useCallback(() => setVideo(null), [])
  const restoreFocus = useCallback(() => opener.current?.focus(), [])
  return { video, play, close, restoreFocus }
}

export type VideoPlayer = ReturnType<typeof useVideoPlayer>
