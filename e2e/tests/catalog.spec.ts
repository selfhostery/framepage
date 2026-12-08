import { expect, test } from '@playwright/test'
import { movieId, moviePath, seriesPath } from './env'
import { signInAs } from './fixtures'

// The administrator's view of the shared catalog: how it fills up and what is in
// it. Tests start as the shared administrator (global.setup.ts). The catalog is
// shared by every test, so assertions look for the movies a test opened itself.

test('the administrator finds the catalog in the menu, with how it fills up', async ({ page }) => {
  await page.goto('/')
  await page.getByRole('group', { name: 'Administration' }).getByRole('link', { name: /^Movies/ }).click()
  await expect(page).toHaveURL(/\/catalog$/)
  await expect(page.getByRole('heading', { level: 1, name: 'Catalog · Movies' })).toBeVisible()
  const how = page.getByRole('region', { name: 'How the catalog fills up' })
  await expect(how).toContainText('the first time someone opens it')
  await how.getByRole('link', { name: 'TMDB key →' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Server settings' })).toBeVisible()
  // And back from the TMDB key section.
  await page.getByRole('link', { name: 'How the catalog fills up →' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Catalog · Movies' })).toBeVisible()
})

test('a movie someone opened is in the catalog, and the catalog can be searched', async ({ page }) => {
  // Opening a movie (as its preview or page does) imports it.
  const opened = await page.request.get(`/api/movies/${movieId(329865)}?lang=en`)
  expect(opened.status(), await opened.text()).toBe(200)

  await page.goto('/catalog')
  const list = page.getByRole('list', { name: 'Catalog' })
  await expect(list.getByRole('listitem').first()).toBeVisible()
  await expect(page.getByText(/^Movies: \d+$/)).toBeVisible()

  await page.getByRole('searchbox', { name: 'Search the catalog' }).fill('arrival')
  const item = list.getByRole('listitem').filter({ hasText: 'Arrival' })
  await expect(item).toHaveCount(1)
  await expect(item).toContainText('2016')
  await expect(item).toContainText('Added')
  await expect(item).toContainText('Updated')
  await item.getByRole('link', { name: 'Arrival' }).click()
  await expect(page).toHaveURL(new RegExp(`${moviePath(329865)}$`))
  await expect(page.getByRole('heading', { level: 1, name: 'Arrival' })).toBeVisible()
})

test('a series someone opened is in the TV Series section, with its years and size, and opens its page', async ({ page }) => {
  // Opening a series (as its preview or page does) imports it.
  const opened = await page.request.get(`/api/series/${seriesPath(1429).split('/').pop()}?lang=en`)
  expect(opened.status(), await opened.text()).toBe(200)

  await page.goto('/')
  await page.getByRole('group', { name: 'Administration' }).getByRole('link', { name: /^TV Series/ }).click()
  await expect(page).toHaveURL(/\/catalog\/series$/)
  await expect(page.getByRole('heading', { level: 1, name: 'Catalog · TV Series' })).toBeVisible()
  await expect(page.getByRole('navigation', { name: 'Catalog sections' })).toHaveCount(0)
  await expect(page.getByRole('group', { name: 'Administration' }).getByRole('link', { name: /^TV Series \d+$/ })).toHaveAttribute('aria-current', 'page')
  await expect(page.getByText(/^Series: \d+$/)).toBeVisible()

  const list = page.getByRole('list', { name: 'Catalog' })
  await page.getByRole('searchbox', { name: 'Search the catalog' }).fill('titan')
  const item = list.getByRole('listitem').filter({ hasText: 'Attack on Titan' })
  await expect(item).toHaveCount(1)
  await expect(item).toContainText('進撃の巨人 · 2013 · 1 season · 1 episode')
  await expect(item.getByText('Ended', { exact: true })).toBeVisible()
  await expect(item).toContainText('Added')
  // Movies stay on their own tab.
  await expect(list.getByRole('listitem')).toHaveCount(1)
  await item.getByRole('link', { name: 'Attack on Titan' }).click()
  await expect(page).toHaveURL(new RegExp(`${seriesPath(1429)}$`))
  await expect(page.getByRole('heading', { level: 1, name: 'Attack on Titan' })).toBeVisible()
})

test('a series that still airs is marked as returning', async ({ page }) => {
  const opened = await page.request.get(`/api/series/${seriesPath(95396).split('/').pop()}?lang=en`)
  expect(opened.status(), await opened.text()).toBe(200)
  await page.goto('/catalog/series')
  await page.getByRole('searchbox', { name: 'Search the catalog' }).fill('severance')
  const item = page.getByRole('list', { name: 'Catalog' }).getByRole('listitem').filter({ hasText: 'Severance' })
  await expect(item.getByText('Returning', { exact: true })).toBeVisible()
  await expect(item).toContainText('2022–')
})

test('the TV Series tab lists no movies', async ({ page }) => {
  const opened = await page.request.get(`/api/movies/${movieId(329865)}?lang=en`)
  expect(opened.status(), await opened.text()).toBe(200)
  await page.goto('/catalog/series')
  await page.getByRole('searchbox', { name: 'Search the catalog' }).fill('arrival')
  await expect(page.getByText('Nothing found.')).toBeVisible()
})

test('a search with no match says so', async ({ page }) => {
  await page.goto('/catalog')
  await page.getByRole('searchbox', { name: 'Search the catalog' }).fill('no movie is called like this')
  await expect(page.getByText('Nothing found.')).toBeVisible()
})

test('regular users have no catalog page', async ({ page }) => {
  await signInAs(page, 'searcher')
  await page.goto('/')
  await expect(page.getByRole('group', { name: 'Administration' })).toHaveCount(0)
  // No way into the catalog: neither the sidebar's People entry nor a Catalog item.
  await expect(page.getByRole('link', { name: /^People/ })).toHaveCount(0)
  await expect(page.getByText('Catalog', { exact: true })).toHaveCount(0)
  for (const path of ['/catalog', '/catalog/series']) {
    await page.goto(path)
    await expect(page).toHaveURL(/\/$/)
    await expect(page.getByRole('heading', { level: 1, name: 'My list' })).toBeVisible()
  }
})
