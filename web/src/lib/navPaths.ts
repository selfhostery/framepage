/** The pages of the Movies section: my list, a movie, a person, a franchise. */
export function isLibraryPath(path: string) {
  return path === '/' || /^\/(movies|people|franchises)(\/|$)/.test(path)
}

/** The pages of the TV Series section: my series, a series and its seasons. */
export function isSeriesPath(path: string) {
  return /^\/series(\/|$)/.test(path)
}
