import { expect, test, type Page } from '@playwright/test'
import { movieId } from './env'
import { gotoMovie, signInAs } from './fixtures'

// The shell around the pages (DESIGN.md, Navigation): the sidebar, the icon rail
// and the bottom bar with its drawer. Tests start as the shared administrator;
// a regular user is the shared 'searcher', who only looks.

const SOON = ['TV Series', 'Anime', 'Manga', 'Books']
const noOverflow = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)

test.describe('expanded', () => {
  test.use({ viewport: { width: 1280, height: 800 } })

  test('the sidebar has the library, the soon items are disabled, and Movies is the current one', async ({ page }) => {
    await page.goto('/')
    const nav = page.getByRole('navigation', { name: 'Main navigation' })
    await expect(nav).toBeVisible()
    const library = nav.getByRole('group', { name: 'Library' })
    const movies = library.getByRole('link', { name: 'Movies', exact: true })
    await expect(movies).toHaveAttribute('href', '/')
    await expect(movies).toHaveAttribute('aria-current', 'page')
    for (const name of SOON) {
      const item = library.getByRole('button', { name: new RegExp(`^${name}`) })
      await expect(item).toBeDisabled()
      await expect(item).toHaveAttribute('aria-disabled', 'true')
      await expect(item).toContainText('Soon')
    }
    await expect(library.getByRole('link')).toHaveCount(1)
    // The brand, the account and the search are in the shell; the page is beside the sidebar.
    await expect(page.getByRole('link', { name: 'Framepage' })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Account menu' })).toBeVisible()
    await expect(page.getByRole('combobox', { name: 'Search movies' })).toBeVisible()
    const box = (await page.getByRole('complementary').boundingBox())!
    expect(box.width).toBeGreaterThan(240)
    expect(box.width).toBeLessThan(256)
    expect(await noOverflow(page)).toBe(true)
  })

  test('Movies is the current item on a franchise page, and is not the current one in settings', async ({ page }) => {
    await page.goto('/settings')
    const movies = page.getByRole('group', { name: 'Library' }).getByRole('link', { name: 'Movies' })
    await expect(page.getByRole('heading', { level: 1, name: 'Settings' })).toBeVisible()
    await expect(movies).not.toHaveAttribute('aria-current', 'page')
    await page.goto('/franchises/unknown')
    await expect(movies).toHaveAttribute('aria-current', 'page')
  })

  test('the administrator has Administration: the catalog with its totals, and the server settings', async ({ page }) => {
    await page.goto('/catalog')
    const admin = page.getByRole('group', { name: 'Administration' })
    await expect(admin).toBeVisible()
    const movies = admin.getByRole('link', { name: /^Movies \d+$/ })
    const people = admin.getByRole('link', { name: /^People \d+$/ })
    await expect(movies).toHaveAttribute('href', '/catalog')
    await expect(movies).toHaveAttribute('aria-current', 'page')
    await expect(people).toHaveAttribute('href', '/catalog/people')
    await expect(people).not.toHaveAttribute('aria-current', 'page')
    for (const name of SOON) await expect(admin.getByRole('button', { name: new RegExp(`^${name}`) })).toBeDisabled()
    await expect(admin.getByRole('link', { name: 'Server settings' })).toHaveAttribute('href', '/server')

    await people.click()
    await expect(page).toHaveURL(/\/catalog\/people$/)
    await expect(people).toHaveAttribute('aria-current', 'page')
    await admin.getByRole('link', { name: 'Server settings' }).click()
    await expect(page.getByRole('heading', { level: 1, name: 'Server settings' })).toBeVisible()
    await expect(admin.getByRole('link', { name: 'Server settings' })).toHaveAttribute('aria-current', 'page')
  })

  test('a regular user does not see Administration', async ({ page }) => {
    await signInAs(page, 'searcher')
    await page.goto('/')
    await expect(page.getByRole('group', { name: 'Library' })).toBeVisible()
    await expect(page.getByRole('group', { name: 'Administration' })).toHaveCount(0)
    await expect(page.getByRole('link', { name: 'Server settings' })).toHaveCount(0)
  })

  test('the account at the bottom opens Settings and Sign out, as the menu always did', async ({ page }) => {
    await page.goto('/')
    await page.getByRole('button', { name: 'Account menu' }).click()
    const menu = page.getByRole('menu')
    await expect(menu.getByRole('menuitem')).toHaveText(['Settings', 'Sign out'])
    await page.keyboard.press('Escape')
    await expect(menu).toHaveCount(0)
  })
})

test.describe('medium', () => {
  test.use({ viewport: { width: 800, height: 800 } })

  test('the sidebar becomes an icon rail with short labels', async ({ page }) => {
    await page.goto('/')
    const nav = page.getByRole('navigation', { name: 'Main navigation' })
    await expect(nav.getByRole('link', { name: 'Movies', exact: true })).toHaveAttribute('aria-current', 'page')
    for (const name of ['Series', 'Anime', 'Manga', 'Books']) await expect(nav.getByRole('button', { name: name })).toBeDisabled()
    await expect(nav.getByRole('link', { name: 'Catalog' })).toHaveAttribute('href', '/catalog')
    await expect(nav.getByRole('link', { name: 'Server' })).toHaveAttribute('href', '/server')
    // No sub-items, no group titles, no totals.
    await expect(page.getByRole('group', { name: 'Administration' })).toHaveCount(0)
    await expect(page.getByRole('link', { name: /^People/ })).toHaveCount(0)
    const box = (await page.getByRole('complementary').boundingBox())!
    expect(box.width).toBeGreaterThan(70)
    expect(box.width).toBeLessThan(82)
    await expect(page.getByRole('navigation', { name: 'Quick navigation' })).toBeHidden()
    await expect(page.getByRole('button', { name: 'Account menu' })).toBeVisible()
    expect(await noOverflow(page)).toBe(true)
  })

  test('a regular user has no Catalog or Server in the rail', async ({ page }) => {
    await signInAs(page, 'searcher')
    await page.goto('/')
    const nav = page.getByRole('navigation', { name: 'Main navigation' })
    await expect(nav.getByRole('link', { name: 'Movies', exact: true })).toBeVisible()
    await expect(nav.getByRole('link', { name: 'Catalog' })).toHaveCount(0)
    await expect(nav.getByRole('link', { name: 'Server' })).toHaveCount(0)
  })
})

test.describe('compact', () => {
  test.use({ viewport: { width: 390, height: 800 } })

  test('there is no sidebar: the bottom bar has Movies, Search and Menu', async ({ page }) => {
    await page.goto('/')
    await expect(page.getByRole('complementary')).toBeHidden()
    const bar = page.getByRole('navigation', { name: 'Quick navigation' })
    await expect(bar).toBeVisible()
    await expect(bar.getByRole('link', { name: 'Movies' })).toHaveAttribute('aria-current', 'page')
    await expect(bar.getByRole('button', { name: 'Search' })).toBeVisible()
    await expect(bar.getByRole('button', { name: 'Menu' })).toBeVisible()
    const box = (await bar.boundingBox())!
    expect(box.y + box.height).toBeCloseTo(800, 0)
    expect(box.height).toBeGreaterThanOrEqual(44)
    await expect(page.getByRole('link', { name: 'Framepage' })).toBeVisible()
    expect(await noOverflow(page)).toBe(true)
  })

  test('Search focuses the search field in the top bar', async ({ page }) => {
    await page.goto('/')
    await page.getByRole('navigation', { name: 'Quick navigation' }).getByRole('button', { name: 'Search' }).click()
    await expect(page.getByRole('combobox', { name: 'Search movies' })).toBeFocused()
  })

  test('Menu opens a drawer with the whole menu; Escape closes it and focus returns', async ({ page }) => {
    await page.goto('/')
    const menuButton = page.getByRole('navigation', { name: 'Quick navigation' }).getByRole('button', { name: 'Menu' })
    await menuButton.click()
    const drawer = page.getByRole('dialog', { name: 'Menu' })
    await expect(drawer).toBeVisible()
    await expect(drawer.getByRole('group', { name: 'Library' }).getByRole('link', { name: 'Movies', exact: true })).toHaveAttribute('aria-current', 'page')
    await expect(drawer.getByRole('group', { name: 'Library' }).getByRole('button', { name: /^Anime/ })).toBeDisabled()
    await expect(drawer.getByRole('group', { name: 'Administration' }).getByRole('link', { name: /^People \d+$/ })).toBeVisible()
    await expect(drawer.getByRole('link', { name: 'Server settings' })).toBeVisible()
    await expect(drawer.getByRole('link', { name: 'Settings', exact: true })).toBeVisible()
    await expect(drawer.getByRole('button', { name: 'Sign out' })).toBeVisible()
    // Focus is trapped in the drawer.
    for (let i = 0; i < 25; i++) {
      await page.keyboard.press('Tab')
      expect(await drawer.evaluate((el) => el.contains(document.activeElement))).toBe(true)
    }
    await page.keyboard.press('Escape')
    await expect(drawer).toHaveCount(0)
    await expect(menuButton).toBeFocused()
  })

  test('a click on the scrim closes the drawer, and a link in it goes there and closes it', async ({ page }) => {
    await page.goto('/')
    const menuButton = page.getByRole('navigation', { name: 'Quick navigation' }).getByRole('button', { name: 'Menu' })
    await menuButton.click()
    const drawer = page.getByRole('dialog', { name: 'Menu' })
    await expect(drawer).toBeVisible()
    await page.mouse.click(385, 400)
    await expect(drawer).toHaveCount(0)

    await menuButton.click()
    await drawer.getByRole('link', { name: 'Server settings' }).click()
    await expect(page).toHaveURL(/\/server$/)
    await expect(drawer).toHaveCount(0)
    expect(await noOverflow(page)).toBe(true)
  })

  test('a regular user has no Administration in the drawer', async ({ page }) => {
    await signInAs(page, 'searcher')
    await page.goto('/')
    await page.getByRole('navigation', { name: 'Quick navigation' }).getByRole('button', { name: 'Menu' }).click()
    const drawer = page.getByRole('dialog', { name: 'Menu' })
    await expect(drawer.getByRole('group', { name: 'Library' })).toBeVisible()
    await expect(drawer.getByRole('group', { name: 'Administration' })).toHaveCount(0)
  })

  test('the bottom bar never covers the end of the page', async ({ page }) => {
    await page.goto('/server')
    await expect(page.getByRole('heading', { level: 1, name: 'Server settings' })).toBeVisible()
    await page.evaluate(() => window.scrollTo(0, document.body.scrollHeight))
    const bar = (await page.getByRole('navigation', { name: 'Quick navigation' }).boundingBox())!
    const main = (await page.getByRole('main').boundingBox())!
    const lastBottom = await page.getByRole('main').evaluate((el) => {
      const last = el.querySelector(':scope > *:last-child') as HTMLElement
      return last.getBoundingClientRect().bottom
    })
    expect(lastBottom).toBeLessThanOrEqual(bar.y)
    expect(main.y + main.height).toBeGreaterThan(bar.y)
  })
})

test.describe('in Russian', () => {
  test.use({ locale: 'ru-RU', viewport: { width: 1280, height: 800 } })

  test('the labels are translated', async ({ page }) => {
    await page.goto('/catalog')
    const nav = page.getByRole('navigation', { name: 'Основная навигация' })
    const library = nav.getByRole('group', { name: 'Библиотека' })
    await expect(library.getByRole('link', { name: 'Фильмы', exact: true })).toBeVisible()
    for (const name of ['Сериалы', 'Аниме', 'Манга', 'Книги']) {
      const item = library.getByRole('button', { name: new RegExp(`^${name}`) })
      await expect(item).toBeDisabled()
      await expect(item).toContainText('Скоро')
    }
    const admin = nav.getByRole('group', { name: 'Администрирование' })
    await expect(admin.getByText('Каталог', { exact: true })).toBeVisible()
    await expect(admin.getByRole('link', { name: /^Фильмы \d+$/ })).toHaveAttribute('aria-current', 'page')
    await expect(admin.getByRole('link', { name: /^Люди \d+$/ })).toBeVisible()
    await expect(admin.getByRole('link', { name: 'Настройки сервера' })).toBeVisible()
  })

  test('the drawer and the bottom bar on a phone', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 800 })
    await page.goto('/')
    const bar = page.getByRole('navigation', { name: 'Быстрая навигация' })
    await expect(bar.getByRole('link', { name: 'Фильмы' })).toBeVisible()
    await expect(bar.getByRole('button', { name: 'Поиск' })).toBeVisible()
    await bar.getByRole('button', { name: 'Меню' }).click()
    await expect(page.getByRole('dialog', { name: 'Меню' }).getByRole('button', { name: 'Выйти' })).toBeVisible()
  })
})

test('on a phone a notification sits above the bottom bar, so the bar stays usable', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 800 })
  await signInAs(page, 'navToast')
  expect((await page.request.post('/api/list?lang=en', { data: { id: movieId(27205), status: 'planning' } })).status()).toBe(201)
  await gotoMovie(page, 27205)
  await page.getByRole('region', { name: 'Mine' }).getByRole('button', { name: 'Remove from my list' }).click()
  const toast = page.getByRole('status').filter({ has: page.getByRole('button', { name: 'Undo' }) })
  await expect(toast).toBeVisible()
  const bar = page.getByRole('navigation', { name: 'Quick navigation' })
  const t = (await toast.boundingBox())!
  const b = (await bar.boundingBox())!
  expect(t.y + t.height).toBeLessThanOrEqual(b.y)
  // On a movie page the phone's action bar is above the bottom bar: the notification clears it too.
  const actions = page.getByRole('toolbar', { name: 'My movie' })
  await expect(actions).toBeVisible()
  expect(t.y + t.height).toBeLessThanOrEqual((await actions.boundingBox())!.y)
})

test('an open drawer closes when the window grows past the phone layout', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 800 })
  await page.goto('/')
  await page.getByRole('navigation', { name: 'Quick navigation' }).getByRole('button', { name: 'Menu' }).click()
  await expect(page.getByRole('dialog')).toBeVisible()
  await page.setViewportSize({ width: 800, height: 800 })
  await expect(page.getByRole('dialog')).toHaveCount(0)
})
