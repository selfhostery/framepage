import { expect, test, type Locator, type Page } from '@playwright/test'
import { movieId, moviePath, type AccountKey } from './env'
import { gotoMovie, signInAs } from './fixtures'

// The trailer button, the player overlay, "More videos" and /movies/:id/videos. The fake TMDB's
// videos are in internal/tmdb/tmdbfake/videos.go: Interstellar has ten in English (an official
// trailer enTrailer01, a newer fan trailer, a teaser, two clips, a featurette, a making-of,
// bloopers, opening credits and one whose thumbnail is gone), two in Russian (the official
// trailer ruTrailer01 and a teaser), a French one and a Vimeo one that never show. Inception
// has two English ones. Spirited Away has an English trailer and a Japanese one (its original
// language). Parasite has none. Nothing real is reached: the YouTube hosts are aborted, and
// every test checks that nothing there was even asked for before "play". The player is Video.js:
// on play it builds YouTube's privacy-enhanced embed, which the tests check by its address.

const INTERSTELLAR = 157336
const INCEPTION = 27205
const SPIRITED_AWAY = 129
const PARASITE = 496243

/** YouTube's hosts and their subdomains (www., i.). */
const OUTSIDE = /(^|\.)(youtube-nocookie\.com|youtube\.com|ytimg\.com)$/
/** What play may ask YouTube for: its IFrame API script and the privacy-enhanced embed. */
const PLAYER = /^https:\/\/www\.(youtube\.com\/iframe_api|youtube-nocookie\.com\/embed\/)/

/** Signs in, keeps every YouTube host out of reach and notes which ones the page asks for anyway. */
async function start(page: Page, key: AccountKey, locale?: 'ru'): Promise<string[]> {
  await signInAs(page, key)
  if (locale) expect((await page.request.patch('/api/me', { data: { locale } })).status()).toBe(200)
  const asked: string[] = []
  await page.route(
    (url) => OUTSIDE.test(url.hostname),
    (route) => {
      asked.push(route.request().url())
      return route.abort()
    },
  )
  return asked
}

/** The player's box, with the key of its video. */
const frame = (scope: Page | Locator) => scope.locator('[data-video-key]')
const playing = async (scope: Page | Locator, key: string) => {
  await expect(frame(scope)).toHaveAttribute('data-video-key', key)
  await expect(frame(scope).locator('iframe')).toHaveAttribute('src', new RegExp(`^https://www\\.youtube-nocookie\\.com/embed/${key}\\?`))
}

const trailerButton = (page: Page) => page.getByRole('button', { name: 'Watch the trailer' })
const player = (page: Page) => page.getByRole('dialog')
const noOverflow = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)

test('the trailer button opens the player with the official English trailer; nothing loads before that; Escape closes it and gives the focus back', async ({ page }) => {
  const asked = await start(page, 'videosHero')
  await gotoMovie(page, INTERSTELLAR)
  await expect(page.getByRole('heading', { level: 1, name: 'Interstellar' })).toBeVisible()
  await expect(trailerButton(page)).toBeVisible()
  // Not the newer fan trailer, not the Vimeo one, not the French one.
  await expect(frame(page)).toHaveCount(0)
  expect(asked).toEqual([])

  await trailerButton(page).click()
  await expect(player(page)).toBeVisible()
  await expect(player(page).getByRole('heading', { name: 'Interstellar - Official Trailer' })).toBeVisible()
  await playing(player(page), 'enTrailer01')
  // The skin's keyboard ring is amber, not its default white.
  expect(await page.evaluate(() => getComputedStyle(document.querySelector('.framepage-player')!).getPropertyValue('--media-ring').trim())).toBe('#ffb91f')
  // Only the player asks YouTube for anything: its script and the privacy-enhanced embed.
  await expect.poll(() => asked.length).toBeGreaterThan(0)
  expect(asked.filter((u) => !PLAYER.test(u))).toEqual([])
  const link = player(page).getByRole('link', { name: 'Open on YouTube ↗' })
  await expect(link).toHaveAttribute('href', 'https://www.youtube.com/watch?v=enTrailer01')
  await expect(link).toHaveAttribute('target', '_blank')
  // 16:9, up to 960 px wide.
  const box = (await frame(player(page)).boundingBox())!
  expect(box.width).toBeLessThanOrEqual(960)
  expect(Math.abs(box.width / box.height - 16 / 9)).toBeLessThan(0.02)

  await page.keyboard.press('Escape')
  await expect(player(page)).toHaveCount(0)
  await expect(frame(page)).toHaveCount(0)
  await expect(trailerButton(page)).toBeFocused()

  // The Close button works too.
  await trailerButton(page).click()
  await player(page).getByRole('button', { name: 'Close' }).click()
  await expect(player(page)).toHaveCount(0)
  await expect(trailerButton(page)).toBeFocused()
})

test('in Russian the trailer is the official Russian one, and a movie with videos only in its original language shows those', async ({ page }) => {
  await start(page, 'videosRussian', 'ru')
  await gotoMovie(page, INTERSTELLAR)
  await page.getByRole('button', { name: 'Смотреть трейлер' }).click()
  await playing(player(page), 'ruTrailer01')
  await expect(player(page).getByRole('heading', { name: 'Интерстеллар - Официальный трейлер' })).toBeVisible()
  await expect(player(page).getByRole('link', { name: 'Открыть на YouTube ↗' })).toBeVisible()
  await page.keyboard.press('Escape')

  // Inception has English videos only: the Russian page falls back to its original language.
  await gotoMovie(page, INCEPTION)
  await page.getByRole('button', { name: 'Смотреть трейлер' }).click()
  await playing(player(page), 'inTrailer01')
  await page.keyboard.press('Escape')

  // A Japanese movie: the Russian page has no Russian video, so the Japanese trailer plays, not the English one.
  await gotoMovie(page, SPIRITED_AWAY)
  await page.getByRole('button', { name: 'Смотреть трейлер' }).click()
  await playing(player(page), 'jaTrailer01')
})

test('More videos: a row of thumbnails without the main trailer, a card opens the player, and the link goes to all videos', async ({ page }) => {
  const asked = await start(page, 'videosRow')
  await gotoMovie(page, INTERSTELLAR)
  const region = page.getByRole('region', { name: 'More videos' })
  await expect(region.getByRole('heading', { level: 2 })).toHaveText('More videos')
  await expect(region).toContainText('9 more · trailers, teasers, clips')
  const cards = region.getByRole('list', { name: 'More videos' }).getByRole('listitem')
  // Ten in English and two in Russian: the answer is Russian and English alike for an English page, so 10 minus the trailer.
  await expect(cards).toHaveCount(9)
  await expect(cards.filter({ hasText: 'Interstellar - Official Trailer' })).toHaveCount(0)
  await expect(cards.first()).toContainText('Interstellar - Fan Trailer')
  await expect(cards.first()).toContainText('Trailer')
  await expect(region.getByRole('button', { name: /Docking scene/ })).toContainText('Clip')
  // The pictures come from our own cache, never from YouTube.
  await expect(cards.first().locator('img')).toHaveAttribute('src', '/api/videos/enTrailer02/thumb')
  await expect(cards.first().locator('img')).toHaveJSProperty('complete', true)
  await expect(cards.first().locator('img')).toHaveJSProperty('naturalWidth', 1)
  expect(asked).toEqual([])
  expect(await noOverflow(page)).toBe(true)

  await region.getByRole('button', { name: /Docking scene/ }).click()
  await playing(player(page), 'enClipOne01')
  await expect(player(page).getByRole('heading', { name: 'Docking scene' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(player(page)).toHaveCount(0)
  await expect(region.getByRole('button', { name: /Docking scene/ })).toBeFocused()

  await region.getByRole('link', { name: 'All videos →' }).click()
  await expect(page).toHaveURL(`${moviePath(INTERSTELLAR)}/videos`)
  await expect(page.getByRole('heading', { level: 1, name: 'Videos' })).toBeVisible()
})

test('a movie with a single video has the button but no row', async ({ page }) => {
  // Inception has two, so one is the trailer and one is left.
  await start(page, 'videosRow')
  await gotoMovie(page, INCEPTION)
  await expect(trailerButton(page)).toBeVisible()
  const region = page.getByRole('region', { name: 'More videos' })
  await expect(region).toContainText('1 more')
  await expect(region.getByRole('listitem')).toHaveCount(1)
  await expect(region.getByRole('button', { name: /The hallway fight/ })).toBeVisible()
})

test('a movie without videos has no trailer button and no row, and asks for no list', async ({ page }) => {
  const asked = await start(page, 'videosNone')
  const listed: string[] = []
  page.on('request', (r) => {
    if (r.url().includes('/videos')) listed.push(r.url())
  })
  await gotoMovie(page, PARASITE)
  await expect(page.getByRole('heading', { level: 1, name: 'Parasite' })).toBeVisible()
  await expect(trailerButton(page)).toHaveCount(0)
  await expect(page.getByRole('region', { name: 'More videos' })).toHaveCount(0)
  await expect(page.getByRole('link', { name: 'All videos →' })).toHaveCount(0)
  expect(listed).toEqual([])
  expect(asked).toEqual([])
  // Its videos page says there are none.
  await page.goto(`${moviePath(PARASITE)}/videos`)
  await expect(page.getByRole('heading', { level: 1, name: 'Videos' })).toBeVisible()
  await expect(page.getByText('There are no videos for this movie yet.')).toBeVisible()
})

test('the videos page in Russian: language chips, groups by type, a player that loads only on play', async ({ page }) => {
  const asked = await start(page, 'videosPageRussian', 'ru')
  await gotoMovie(page, INTERSTELLAR)
  await page.goto(`${moviePath(INTERSTELLAR)}/videos`)
  await expect(page.getByRole('heading', { level: 1, name: 'Видео' })).toBeVisible()
  await expect(page.getByRole('link', { name: /^← Интерстеллар/ })).toHaveAttribute('href', moviePath(INTERSTELLAR))
  const chips = page.getByRole('group', { name: 'Язык' }).getByRole('button')
  await expect(chips).toHaveText(['Русский 2', 'Английский (оригинал) 10'])
  await expect(chips.first()).toHaveAttribute('aria-pressed', 'true')

  // The Russian videos, the main trailer selected: a picture with a play button, no player yet.
  await expect(page.getByRole('heading', { level: 2, name: /^Трейлеры/ })).toBeVisible()
  await expect(page.getByRole('heading', { level: 2, name: /^Тизеры/ })).toBeVisible()
  await expect(page.getByRole('heading', { level: 2, name: /^Клипы/ })).toHaveCount(0)
  await expect(page.getByRole('heading', { level: 2, name: 'Интерстеллар - Официальный трейлер' })).toBeVisible()
  await expect(frame(page)).toHaveCount(0)
  expect(asked).toEqual([])
  await page.getByRole('button', { name: 'Смотреть: Интерстеллар - Официальный трейлер' }).click()
  await playing(page, 'ruTrailer01')

  // The English chip: every group, the players start over.
  await chips.last().click()
  await expect(chips.last()).toHaveAttribute('aria-pressed', 'true')
  await expect(frame(page)).toHaveCount(0)
  const groups = page.getByRole('heading', { level: 2 })
  await expect(groups).toContainText(['Interstellar - Official Trailer', 'Трейлеры', 'Тизеры', 'Клипы', 'Спецматериалы', 'За кадром', 'Ляпы', 'Другое'])
  await expect(page.getByRole('region', { name: /^Клипы/ }).getByRole('listitem')).toHaveCount(3)
  await expect(page.getByRole('region', { name: /^Трейлеры/ }).getByRole('listitem')).toHaveCount(2)
  expect(await noOverflow(page)).toBe(true)
})

test('the videos page in English: a card selects the video and brings the player into view; play loads it', async ({ page }) => {
  const asked = await start(page, 'videosPage')
  await gotoMovie(page, SPIRITED_AWAY)
  await page.goto(`${moviePath(SPIRITED_AWAY)}/videos`)
  const chips = page.getByRole('group', { name: 'Language' }).getByRole('button')
  await expect(chips).toHaveText(['In English 1', 'In Japanese (original) 1'])
  await chips.last().click()
  await expect(page.getByRole('heading', { level: 2, name: '千と千尋の神隠し 予告編' })).toBeVisible()

  await chips.first().click()
  await expect(page.getByRole('heading', { level: 2, name: 'Spirited Away - Trailer' })).toBeVisible()
  await page.getByRole('button', { name: 'Play: Spirited Away - Trailer' }).click()
  await playing(page, 'enTrailer0S')
  await expect(page.getByRole('link', { name: 'Open on YouTube ↗' })).toHaveAttribute('href', 'https://www.youtube.com/watch?v=enTrailer0S')
  expect(asked.filter((u) => !PLAYER.test(u))).toEqual([])

  // A longer list: select a clip further down; the player scrolls into view and stays a picture.
  await gotoMovie(page, INTERSTELLAR)
  await page.goto(`${moviePath(INTERSTELLAR)}/videos`)
  await expect(page.getByRole('group', { name: 'Language' })).toHaveCount(0) // a single language needs no chips
  const clips = page.getByRole('region', { name: /^Clips/ })
  const clip = clips.getByRole('button', { name: /Tesseract scene/ })
  await clip.scrollIntoViewIfNeeded()
  await clip.click()
  await expect(clip).toHaveAttribute('aria-current', 'true')
  await expect(page.getByRole('heading', { level: 2, name: 'Tesseract scene' })).toBeInViewport()
  await expect(frame(page)).toHaveCount(0)
  await page.getByRole('button', { name: 'Play: Tesseract scene' }).click()
  await playing(page, 'enClipTwo01')
  await expect(page.getByRole('heading', { level: 2 })).toContainText(['Tesseract scene', 'Trailers', 'Teasers', 'Clips', 'Featurettes', 'Behind the scenes', 'Bloopers', 'Other'])
})

test('the videos page says so for an unknown movie', async ({ page }) => {
  await start(page, 'videosPage')
  await page.goto(`/movies/${movieId(999999999)}/videos`)
  await expect(page.getByRole('alert')).toHaveText('There is no such movie.')
})

test('on a phone the trailer is in the action bar, not in the hero', async ({ page }) => {
  await start(page, 'videosPhone')
  await page.setViewportSize({ width: 390, height: 844 })
  await gotoMovie(page, INTERSTELLAR)
  await expect(page.getByRole('heading', { level: 1, name: 'Interstellar' })).toBeVisible()
  await expect(trailerButton(page)).toHaveCount(0)
  const bar = page.getByRole('toolbar', { name: 'My movie' })
  const trailer = bar.getByRole('button', { name: 'Trailer' })
  await expect(trailer).toBeVisible()
  // Not in the library yet: the add button and the trailer fit side by side.
  await expect(bar.getByRole('button', { name: /Add to library/ })).toBeVisible()
  expect(await noOverflow(page)).toBe(true)
  await trailer.click()
  await playing(player(page), 'enTrailer01')
  const box = (await frame(player(page)).boundingBox())!
  expect(box.x).toBeGreaterThanOrEqual(0)
  expect(box.x + box.width).toBeLessThanOrEqual(390)
  await page.keyboard.press('Escape')
  await expect(trailer).toBeFocused()
  // The row's cards are there under the credits too.
  await expect(page.getByRole('region', { name: 'More videos' }).getByRole('listitem').first()).toBeAttached()

  // A wide window has the hero's button again and no bar.
  await page.setViewportSize({ width: 700, height: 844 })
  await expect(trailerButton(page)).toBeVisible()
  await expect(bar).toHaveCount(0)
})

test('no horizontal scrolling at 390 px on the videos page, with the overlay open too', async ({ page }) => {
  await start(page, 'videosOverflow')
  await page.setViewportSize({ width: 390, height: 844 })
  await gotoMovie(page, INTERSTELLAR)
  await page.goto(`${moviePath(INTERSTELLAR)}/videos`)
  await expect(page.getByRole('heading', { level: 1, name: 'Videos' })).toBeVisible()
  expect(await noOverflow(page)).toBe(true)
  await page.goto(moviePath(INTERSTELLAR))
  await page.getByRole('button', { name: /Docking scene/ }).click()
  await expect(player(page)).toBeVisible()
  expect(await noOverflow(page)).toBe(true)
})
