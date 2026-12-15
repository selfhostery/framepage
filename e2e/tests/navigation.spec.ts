import { expect, test, type Locator, type Page } from '@playwright/test'
import { movieId } from './env'
import { gotoMovie, signInAs } from './fixtures'

// The shell around the pages (DESIGN.md, Navigation): the sidebar, the icon rail
// and the bottom bar with its drawer. Tests start as the shared administrator;
// a regular user is the shared 'searcher', who only looks.

const SOON = ['Manga']
const noOverflow = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)

test.describe('expanded', () => {
  test.use({ viewport: { width: 1280, height: 800 } })

  test('the sidebar has the library without the types a library can’t hold yet, and Movies is the current one', async ({ page }) => {
    await page.goto('/movies')
    const nav = page.getByRole('navigation', { name: 'Main navigation' })
    await expect(nav).toBeVisible()
    await expect(nav.getByRole('link', { name: 'Home', exact: true })).toHaveAttribute('href', '/')
    const library = nav.getByRole('group', { name: 'Library' })
    await expect(library.getByRole('link', { name: 'Home', exact: true })).toHaveCount(0)
    const movies = library.getByRole('link', { name: 'Movies', exact: true })
    await expect(movies).toHaveAttribute('href', '/movies')
    await expect(movies).toHaveAttribute('aria-current', 'page')
    // Manga is not in any library yet, and Books is off for a new account: the Library group has no item for them.
    for (const name of SOON) await expect(library.getByRole('button', { name: new RegExp(`^${name}`) })).toHaveCount(0)
    await expect(library.getByRole('link', { name: 'Books' })).toHaveCount(0)
    await expect(library).not.toContainText('Soon')
    // Anime is a category of movie or series (the category filter), not an item of its own.
    await expect(library.getByRole('button', { name: /^Anime/ })).toHaveCount(0)
    await expect(library.getByRole('link', { name: 'TV Series' })).toHaveAttribute('href', '/series')
    await expect(library.getByRole('link')).toHaveCount(2)
    // The brand and the search are in the shell; the page is beside the sidebar.
    await expect(page.getByRole('link', { name: 'Framepage', exact: true })).toBeVisible()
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
    const series = admin.getByRole('link', { name: /^TV Series \d+$/ })
    await expect(series).toHaveAttribute('href', '/catalog/series')
    await expect(series).not.toHaveAttribute('aria-current', 'page')
    const books = admin.getByRole('link', { name: /^Books \d+$/ })
    await expect(books).toHaveAttribute('href', '/catalog/books')
    await expect(books).not.toHaveAttribute('aria-current', 'page')
    for (const name of SOON) await expect(admin.getByRole('button', { name: new RegExp(`^${name}`) })).toBeDisabled()
    const server = admin.getByRole('link', { name: 'Server settings' })
    await expect(server).toHaveAttribute('href', '/server')
    await expect(server).not.toHaveAttribute('aria-current', 'page')

    await people.click()
    await expect(page).toHaveURL(/\/catalog\/people$/)
    await expect(people).toHaveAttribute('aria-current', 'page')
    await server.click()
    await expect(page).toHaveURL(/\/server$/)
    await expect(page.getByRole('heading', { level: 1, name: 'Server settings' })).toBeVisible()
    await expect(server).toHaveAttribute('aria-current', 'page')
    await expect(people).not.toHaveAttribute('aria-current', 'page')
    // Not in the account menu any more.
    await page.getByRole('button', { name: 'Account menu' }).click()
    await expect(page.getByRole('menuitem')).toHaveText(['Settings', 'Sign out'])
  })

  test('a regular user does not see Administration', async ({ page }) => {
    await signInAs(page, 'searcher')
    await page.goto('/')
    await expect(page.getByRole('group', { name: 'Library' })).toBeVisible()
    await expect(page.getByRole('group', { name: 'Administration' })).toHaveCount(0)
    await expect(page.getByRole('link', { name: 'Server settings' })).toHaveCount(0)
    await page.getByRole('button', { name: 'Account menu' }).click()
    await expect(page.getByRole('menuitem')).toHaveText(['Settings', 'Sign out'])
  })

  test('/server leads a regular user back to the start page', async ({ page }) => {
    await signInAs(page, 'searcher')
    await page.goto('/server')
    await expect(page).toHaveURL(/\/$/)
  })
})

/** From the menu of the given width every catalog section is reachable, the current one is marked and the page has no tabs. */
async function walkCatalog(page: Page, open: () => Promise<Locator>, link: (menu: Locator, section: string) => Locator) {
  for (const [section, path, title] of [
    ['Movies', '/catalog', 'Catalog · Movies'],
    ['People', '/catalog/people', 'Catalog · People'],
    ['TV Series', '/catalog/series', 'Catalog · TV Series'],
  ]) {
    const menu = await open()
    await link(menu, section).click()
    await expect(page).toHaveURL(new RegExp(`${path}$`))
    await expect(page.getByRole('heading', { level: 1, name: title })).toBeVisible()
    await expect(page.getByRole('navigation', { name: 'Catalog sections' })).toHaveCount(0)
    const current = await open()
    await expect(link(current, section)).toHaveAttribute('aria-current', 'page')
    await expect(current.locator('[aria-current="page"]')).toHaveCount(1)
    if (await page.getByRole('dialog', { name: 'Menu' }).count()) await page.keyboard.press('Escape')
  }
}

test('wide: every catalog section is in the sidebar and the current one is marked', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 })
  await page.goto('/')
  await walkCatalog(page, async () => page.getByRole('group', { name: 'Administration' }), (m, s) => m.getByRole('link', { name: new RegExp(`^${s} \\d+$`) }))
})

test('medium: every catalog section is in the rail and the current one is marked', async ({ page }) => {
  await page.setViewportSize({ width: 800, height: 800 })
  await page.goto('/')
  await walkCatalog(page, async () => page.getByRole('navigation', { name: 'Main navigation' }).getByRole('group', { name: 'Catalog' }), (m, s) => m.getByRole('link', { name: `Catalog: ${s}` }))
})

test('compact: every catalog section is in the drawer and the current one is marked', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 800 })
  await page.goto('/')
  await walkCatalog(
    page,
    async () => {
      if (!(await page.getByRole('dialog', { name: 'Menu' }).count())) await page.getByRole('navigation', { name: 'Quick navigation' }).getByRole('button', { name: 'Menu' }).click()
      return page.getByRole('dialog', { name: 'Menu' }).getByRole('group', { name: 'Administration' })
    },
    (m, s) => m.getByRole('link', { name: new RegExp(`^${s} \\d+$`) }),
  )
})

test.describe('medium', () => {
  test.use({ viewport: { width: 800, height: 800 } })

  test('the sidebar becomes an icon rail with short labels', async ({ page }) => {
    await page.goto('/movies')
    const nav = page.getByRole('navigation', { name: 'Main navigation' })
    await expect(nav.getByRole('link', { name: 'Home', exact: true })).toHaveAttribute('href', '/')
    await expect(nav.getByRole('link', { name: 'Movies', exact: true })).toHaveAttribute('aria-current', 'page')
    // A short label on screen, the full one as the link's name.
    const series = nav.getByRole('link', { name: 'TV Series', exact: true })
    await expect(series).toHaveAttribute('href', '/series')
    await expect(series).toHaveText('Series')
    await expect(nav.getByRole('link', { name: 'Users', exact: true })).toHaveAttribute('href', '/users')
    // In the rail too, the library has no Manga or Books; only the catalog lists Books (Manga is not built yet).
    for (const name of SOON) await expect(nav.getByRole('button', { name: name })).toHaveCount(0)
    const server = nav.getByRole('link', { name: 'Server settings' })
    await expect(server).toHaveAttribute('href', '/server')
    await expect(server).toHaveText('Server')
    // The catalog's sections are separate items, as in the sidebar.
    const catalog = nav.getByRole('group', { name: 'Catalog' })
    await expect(catalog.getByRole('link')).toHaveCount(4)
    await expect(catalog.getByRole('link', { name: 'Catalog: Movies' })).toHaveAttribute('href', '/catalog')
    await expect(catalog.getByRole('link', { name: 'Catalog: People' })).toHaveAttribute('href', '/catalog/people')
    await expect(catalog.getByRole('link', { name: 'Catalog: TV Series' })).toHaveAttribute('href', '/catalog/series')
    await expect(catalog.getByRole('link', { name: 'Catalog: Books' })).toHaveAttribute('href', '/catalog/books')
    const box = (await page.getByRole('complementary').boundingBox())!
    expect(box.width).toBeGreaterThan(70)
    expect(box.width).toBeLessThan(82)
    await expect(page.getByRole('navigation', { name: 'Quick navigation' })).toBeHidden()
    expect(await noOverflow(page)).toBe(true)
  })

  test.describe('in Russian', () => {
    test.use({ locale: 'ru-RU' })

    test('long labels stay inside their rail items', async ({ page }) => {
      await page.goto('/users')
      const nav = page.getByRole('navigation', { name: 'Основная навигация' })
      // The link's name is the full label, whatever the short one on screen.
      await expect(nav.getByRole('link', { name: 'Пользователи', exact: true })).toHaveAttribute('aria-current', 'page')
      for (const name of ['Фильмы', 'Сериалы', 'Каталог: Фильмы', 'Каталог: Люди', 'Каталог: Сериалы']) {
        await expect(nav.getByRole('link', { name, exact: true }).or(nav.getByRole('button', { name, exact: true }))).toBeVisible()
      }
      // Every item's label fits its item: nothing sticks out of the highlight.
      const items = nav.getByRole('link').or(nav.getByRole('button'))
      expect(await items.count()).toBeGreaterThan(5)
      for (const item of await items.all()) {
        const label = item.locator('span').last()
        const [i, l] = [(await item.boundingBox())!, (await label.boundingBox())!]
        expect(l.x).toBeGreaterThanOrEqual(i.x)
        expect(l.x + l.width).toBeLessThanOrEqual(i.x + i.width + 0.5)
        expect(await label.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)
      }
    })

    test('no short label of the rail breaks in the middle of a word', async ({ page }) => {
      await page.goto('/users')
      const nav = page.getByRole('navigation', { name: 'Основная навигация' })
      await expect(nav).toBeVisible()
      const labels = nav.locator('a > span:last-child')
      expect(await labels.count()).toBeGreaterThan(5)
      for (const label of await labels.all()) {
        // One word, one line: a label that wrapped is taller than a line.
        const [text, h, lh] = await label.evaluate((el) => [el.textContent, el.getBoundingClientRect().height, parseFloat(getComputedStyle(el).lineHeight)])
        expect(h, String(text)).toBeLessThanOrEqual(Number(lh) * 1.5)
      }
      // The short labels outside the Catalog group differ, and so do the names of all links.
      const own = await nav.locator('li > a > span:last-child').evaluateAll((els) => els.filter((el) => !el.closest('[role=group]')).map((el) => el.textContent))
      expect(new Set(own).size).toBe(own.length)
      const names = await nav.getByRole('link').evaluateAll((els) => els.map((el) => el.getAttribute('aria-label')))
      expect(new Set(names).size).toBe(names.length)
    })
  })

  test('the rail has Server settings for the administrator, marked on its page', async ({ page }) => {
    await page.goto('/server')
    const link = page.getByRole('navigation', { name: 'Main navigation' }).getByRole('link', { name: 'Server settings' })
    await expect(link).toHaveAttribute('href', '/server')
    await expect(link).toHaveAttribute('aria-current', 'page')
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

  test('there is no sidebar: the bottom bar has Home, Movies, Series, Search and Menu', async ({ page }) => {
    await page.goto('/movies')
    await expect(page.getByRole('complementary')).toBeHidden()
    const bar = page.getByRole('navigation', { name: 'Quick navigation' })
    await expect(bar).toBeVisible()
    await expect(bar.getByRole('link', { name: 'Home' })).toHaveAttribute('href', '/')
    await expect(bar.getByRole('link', { name: 'Movies' })).toHaveAttribute('aria-current', 'page')
    await expect(bar.getByRole('link', { name: 'Movies' })).toHaveAttribute('href', '/movies')
    await expect(bar.getByRole('link', { name: 'Series' })).toHaveAttribute('href', '/series')
    await expect(bar.getByRole('button', { name: 'Search' })).toBeVisible()
    await expect(bar.getByRole('button', { name: 'Menu' })).toBeVisible()
    const box = (await bar.boundingBox())!
    expect(box.y + box.height).toBeCloseTo(800, 0)
    expect(box.height).toBeGreaterThanOrEqual(44)
    await expect(page.getByRole('link', { name: 'Framepage', exact: true })).toBeVisible()
    expect(await noOverflow(page)).toBe(true)
  })

  test('Search focuses the search field in the top bar', async ({ page }) => {
    await page.goto('/')
    await page.getByRole('navigation', { name: 'Quick navigation' }).getByRole('button', { name: 'Search' }).click()
    await expect(page.getByRole('combobox', { name: 'Search movies' })).toBeFocused()
  })

  test('Menu opens a drawer with the whole menu; Escape closes it and focus returns', async ({ page }) => {
    await page.goto('/movies')
    const menuButton = page.getByRole('navigation', { name: 'Quick navigation' }).getByRole('button', { name: 'Menu' })
    await menuButton.click()
    const drawer = page.getByRole('dialog', { name: 'Menu' })
    await expect(drawer).toBeVisible()
    await expect(drawer.getByRole('group', { name: 'Library' }).getByRole('link', { name: 'Movies', exact: true })).toHaveAttribute('aria-current', 'page')
    await expect(drawer.getByRole('group', { name: 'Library' }).getByRole('button', { name: /^Manga/ })).toHaveCount(0)
    await expect(drawer.getByRole('group', { name: 'Administration' }).getByRole('link', { name: /^People \d+$/ })).toBeVisible()
    const server = drawer.getByRole('group', { name: 'Administration' }).getByRole('link', { name: 'Server settings' })
    await expect(server).toHaveAttribute('href', '/server')
    // The account lives in the top bar, not in the drawer.
    await expect(drawer.getByRole('link', { name: 'Settings', exact: true })).toHaveCount(0)
    await expect(drawer.getByRole('button', { name: 'Sign out' })).toHaveCount(0)
    await expect(drawer.getByRole('button', { name: 'Account menu' })).toHaveCount(0)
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
    await drawer.getByRole('link', { name: /^People \d+$/ }).click()
    await expect(page).toHaveURL(/\/catalog\/people$/)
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
    await expect(drawer.getByRole('link', { name: 'Server settings' })).toHaveCount(0)
  })

  test('the bottom bar never covers the end of the page', async ({ page }) => {
    await page.goto('/server')
    await expect(page.getByRole('heading', { level: 1, name: 'Server settings' })).toBeVisible()
    await page.evaluate(() => window.scrollTo(0, document.body.scrollHeight))
    const bar = (await page.getByRole('navigation', { name: 'Quick navigation' }).boundingBox())!
    // The page ends with the footer: its last line stays above the bar, and its
    // bottom padding reaches under it.
    const footer = (await page.getByRole('contentinfo').boundingBox())!
    const lastBottom = await page.getByRole('contentinfo').evaluate((el) => {
      const last = el.querySelector(':scope > *:last-child') as HTMLElement
      return last.getBoundingClientRect().bottom
    })
    expect(lastBottom).toBeLessThanOrEqual(bar.y)
    expect(footer.y + footer.height).toBeGreaterThan(bar.y)
  })
})

test.describe('in Russian', () => {
  test.use({ locale: 'ru-RU', viewport: { width: 1280, height: 800 } })

  test('the labels are translated', async ({ page }) => {
    await page.goto('/catalog')
    const nav = page.getByRole('navigation', { name: 'Основная навигация' })
    const library = nav.getByRole('group', { name: 'Библиотека' })
    await expect(library.getByRole('link', { name: 'Фильмы', exact: true })).toBeVisible()
    await expect(library.getByRole('link', { name: 'Сериалы', exact: true })).toHaveAttribute('href', '/series')
    await expect(library).not.toContainText('Манга')
    await expect(library).not.toContainText('Книги')
    const admin = nav.getByRole('group', { name: 'Администрирование' })
    await expect(admin.getByText('Каталог', { exact: true })).toBeVisible()
    await expect(admin.getByRole('link', { name: /^Фильмы \d+$/ })).toHaveAttribute('aria-current', 'page')
    await expect(admin.getByRole('link', { name: /^Люди \d+$/ })).toBeVisible()
    await expect(admin.getByRole('link', { name: 'Настройки сервера' })).toHaveAttribute('href', '/server')
    await page.getByRole('button', { name: 'Меню аккаунта' }).click()
    await expect(page.getByRole('menuitem', { name: 'Настройки сервера' })).toHaveCount(0)
  })

  test('the drawer and the bottom bar on a phone', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 800 })
    await page.goto('/')
    const bar = page.getByRole('navigation', { name: 'Быстрая навигация' })
    await expect(bar.getByRole('link', { name: 'Фильмы' })).toBeVisible()
    await expect(bar.getByRole('button', { name: 'Поиск' })).toBeVisible()
    await bar.getByRole('button', { name: 'Меню' }).click()
    await expect(page.getByRole('dialog', { name: 'Меню' }).getByRole('button', { name: 'Выйти' })).toHaveCount(0)
    await expect(page.getByRole('dialog', { name: 'Меню' }).getByRole('link', { name: 'Server settings' })).toHaveCount(0)
  })
})

test('on a phone a notification sits above the bottom bar, so the bar stays usable', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 800 })
  await signInAs(page, 'navToast')
  expect((await page.request.post('/api/library?lang=en', { data: { id: movieId(27205), status: 'planning' } })).status()).toBe(201)
  await gotoMovie(page, 27205)
  await page.getByRole('region', { name: 'Mine' }).getByRole('button', { name: 'Remove from library' }).click()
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

// The account: an avatar in the top bar's right corner at every size.
test.describe('the account menu', () => {
  for (const [width, short] of [[1280, true], [800, false], [390, false]] as const) {
    test(`the avatar is in the top right corner at ${width} px`, async ({ page }) => {
      await page.setViewportSize({ width, height: 800 })
      await page.goto('/')
      const button = page.getByRole('button', { name: 'Account menu' })
      await expect(button).toBeVisible()
      const header = (await page.getByRole('banner').boundingBox())!
      const b = (await button.boundingBox())!
      expect(b.y).toBeLessThan(header.y + header.height)
      expect(b.y + b.height).toBeLessThanOrEqual(header.y + header.height)
      expect(b.x + b.width).toBeGreaterThan(width - 40)
      expect(b.height).toBeGreaterThanOrEqual(44)
      // The short name beside the avatar only from 1024 px.
      // (the visible text: the initials alone, or the initials and the name)
      const shown = (await button.innerText()).replace(/\s+/g, ' ').trim()
      if (short) expect(shown.length).toBeGreaterThan(2)
      else expect(shown.length).toBeLessThanOrEqual(2)
      // Not in the sidebar, the rail or the bottom bar.
      for (const side of [page.getByRole('complementary'), page.getByRole('navigation', { name: 'Quick navigation' })]) {
        await expect(side.getByRole('button', { name: 'Account menu' })).toHaveCount(0)
      }
      expect(await noOverflow(page)).toBe(true)
    })
  }

  test('the menu shows name, e-mail, role, Settings and Sign out; Escape closes it and returns focus', async ({ page }) => {
    await signInAs(page, 'navAccount')
    await page.goto('/settings/profile')
    await page.getByLabel('Name').fill('Ada Lovelace')
    await page.getByRole('region', { name: 'Profile' }).getByRole('button', { name: 'Save' }).click()
    await expect(page.getByRole('region', { name: 'Profile' }).getByRole('status')).toBeVisible()
    const button = page.getByRole('button', { name: 'Account menu' })
    await expect(button).toContainText('Ada Lovelace')
    await expect(button).toContainText('AL')
    await button.focus()
    await page.keyboard.press('Enter')
    const menu = page.getByRole('menu')
    await expect(menu).toBeVisible()
    await expect(menu.getByText('Ada Lovelace', { exact: true })).toBeVisible()
    await expect(menu.getByText(/@example\.com$/)).toBeVisible()
    await expect(menu.getByText('user', { exact: true })).toBeVisible()
    await expect(menu.getByRole('menuitem')).toHaveText(['Settings', 'Sign out'])
    await page.keyboard.press('Escape')
    await expect(menu).toHaveCount(0)
    await expect(button).toBeFocused()
  })

  test('the menu opens with Space and ArrowDown, and Settings leads to the settings', async ({ page }) => {
    await page.goto('/')
    const button = page.getByRole('button', { name: 'Account menu' })
    await button.focus()
    await page.keyboard.press('Space')
    await expect(page.getByRole('menu')).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('menu')).toHaveCount(0)
    // The menu gives the focus back to its button a moment after it closes; a key pressed before goes nowhere.
    await expect(button).toBeFocused()
    await page.keyboard.press('ArrowDown')
    await expect(page.getByRole('menu')).toBeVisible()
    await page.getByRole('menuitem', { name: 'Settings', exact: true }).click()
    await expect(page.getByRole('heading', { level: 1, name: 'Settings' })).toBeVisible()
  })
})

test('"/" and Ctrl+K jump to the search; "/" types normally inside a field', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 })
  await page.goto('/')
  const search = page.getByRole('combobox', { name: 'Search movies' })
  await page.locator('main').click({ position: { x: 5, y: 5 } })
  await page.keyboard.press('/')
  await expect(search).toBeFocused()
  await expect(search).toHaveValue('')
  await page.keyboard.type('a/b')
  await expect(search).toHaveValue('a/b')
  await search.fill('')
  await page.locator('main').click({ position: { x: 5, y: 5 } })
  await page.keyboard.press('Control+k')
  await expect(search).toBeFocused()
})

test('Ctrl+K inside a field keeps the focus there', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 })
  await page.goto('/settings/profile')
  const field = page.getByRole('textbox').first()
  await field.click()
  await page.keyboard.press('Control+k')
  await expect(field).toBeFocused()
})
