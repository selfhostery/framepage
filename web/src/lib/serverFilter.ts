import { SERVER_FILTERS, type ServerFilter } from '../api/catalog'

/** The library's server filter from the URL (?server=yes|no); anything else is "any server". */
export function serverFilterOf(value: string | null): ServerFilter {
  return SERVER_FILTERS.find((f) => f === value) ?? 'any'
}
