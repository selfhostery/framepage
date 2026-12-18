/** Why Framepage doesn't read a Plex library, as a translation key, by the library's Plex type. */
const UNSUPPORTED = {
  artist: 'plexImport.choose.unsupported.music',
  photo: 'plexImport.choose.unsupported.photo',
} as const

export const unsupportedKey = (type: string) => UNSUPPORTED[type as keyof typeof UNSUPPORTED] ?? 'plexImport.choose.unsupported.other'

/**
 * A library of movies or series whose type of titles the user turned off:
 * the note that says so, and the label of the link that turns it on, by the
 * library's Plex type.
 */
export const typeOffKey = (type: string) => (type === 'show' ? 'plexImport.choose.typeOff.series' : 'plexImport.choose.typeOff.movies')
export const turnTypeOnKey = (type: string) => (type === 'show' ? 'plexImport.choose.turnOnSeries' : 'plexImport.choose.turnOnMovies')
