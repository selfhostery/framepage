import type { TFunction } from 'i18next'

/** Plyr's control labels in the interface language (its own are English only). */
export function plyrTexts(t: TFunction) {
  return {
    play: t('player.play'),
    pause: t('player.pause'),
    played: t('player.played'),
    seek: t('player.seek'),
    currentTime: t('player.currentTime'),
    duration: t('player.duration'),
    volume: t('player.volume'),
    mute: t('player.mute'),
    unmute: t('player.unmute'),
    enterFullscreen: t('player.enterFullscreen'),
    exitFullscreen: t('player.exitFullscreen'),
    captions: t('player.captions'),
    settings: t('player.settings'),
    pip: t('player.pip'),
    speed: t('player.speed'),
    normal: t('player.normal'),
    quality: t('player.quality'),
    disabled: t('player.disabled'),
    enabled: t('player.enabled'),
    menuBack: t('player.menuBack'),
  }
}
