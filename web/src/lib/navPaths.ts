/** Home: what the user is in the middle of (Continue watching). */
export function isHomePath(path: string) {
  return path === '/'
}

/** The pages of the Movies section: my movies (/movies), a movie, a person, a franchise. */
export function isLibraryPath(path: string) {
  return /^\/(movies|people|franchises)(\/|$)/.test(path)
}

/** The pages of the Books section: my books and a book. */
export function isBooksPath(path: string) {
  return /^\/books(\/|$)/.test(path)
}

/** The pages of the Manga section: my manga and a manga. */
export function isMangaPath(path: string) {
  return /^\/manga(\/|$)/.test(path)
}

/** The pages of the TV Series section: my series, a series and its seasons. */
export function isSeriesPath(path: string) {
  return /^\/series(\/|$)/.test(path)
}
