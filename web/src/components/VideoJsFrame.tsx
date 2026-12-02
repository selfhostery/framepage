import '@videojs/react/video/skin.css'
import { I18nProvider } from '@videojs/react/i18n'
import { YouTubeVideo } from '@videojs/react/media/youtube-video'
import { VideoPlayer, VideoSkin } from '@videojs/react/video'
import { videoThumbUrl, type Video } from '../api/catalog'
import { useLocale } from '../lib/useLocale'

/**
 * Video.js over YouTube's privacy-enhanced mode, with its own controls instead of YouTube's.
 * Loaded lazily by VideoFrame (components/VideoBits.tsx): nothing of it, nor of YouTube, is fetched before play.
 */
export default function VideoJsFrame({ video }: { video: Video }) {
  const locale = useLocale()
  return (
    <I18nProvider locale={locale}>
      <VideoPlayer poster={videoThumbUrl(video.key)}>
        <VideoSkin className="framepage-player size-full">
          <YouTubeVideo
            autoplay
            playsInline
            source={{ src: `https://www.youtube-nocookie.com/embed/${video.key}`, engine: { youtube: { rel: 0, iv_load_policy: 3, hl: locale } } }}
          />
        </VideoSkin>
      </VideoPlayer>
    </I18nProvider>
  )
}
