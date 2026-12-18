/** Why Framepage doesn't read a Plex library, as a translation key, by the library's Plex type. */
const UNSUPPORTED = {
  artist: 'plexImport.choose.unsupported.music',
  photo: 'plexImport.choose.unsupported.photo',
} as const

export const unsupportedKey = (type: string) => UNSUPPORTED[type as keyof typeof UNSUPPORTED] ?? 'plexImport.choose.unsupported.other'
