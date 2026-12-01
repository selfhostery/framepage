/** The pages of the Movies section: my list, a movie, a person, a franchise. */
export function isLibraryPath(path: string) {
  return path === '/' || /^\/(movies|people|franchises)(\/|$)/.test(path)
}
