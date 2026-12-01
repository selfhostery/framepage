import type { Movie } from '../api/catalog'

/** Whether the movie has any fact to show (then the MovieFacts card is drawn). */
export function hasFacts(m: Movie): boolean {
  return !!m.releaseDate || m.countries.length > 0 || !!m.originalLanguage || m.companies.length > 0 || m.budget !== null || m.revenue !== null
}
