import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { setupKey, type SetupStatus } from './auth'
import { api } from './client'

/** The server's TMDB key as the administrator sees it (the key itself never leaves the server). */
export interface TMDBKeyInfo {
  configured: boolean
  /** null (like the two below) when no key is set. */
  format: 'token' | 'api_key' | null
  last4: string | null
  checkedAt: string | null
}

export const tmdbKeyKey = ['admin', 'tmdb'] as const

export function useTMDBKey() {
  return useQuery({ queryKey: tmdbKeyKey, queryFn: () => api<TMDBKeyInfo>('/admin/tmdb') })
}

/** Checks the key with TMDB and saves it if it works. */
export function useSetTMDBKey() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (key: string) => api<TMDBKeyInfo>('/admin/tmdb', { method: 'PUT', body: JSON.stringify({ key }) }),
    onSuccess: async (info) => {
      // A status read started before the change must not overwrite it.
      await qc.cancelQueries({ queryKey: tmdbKeyKey })
      qc.setQueryData(tmdbKeyKey, info)
      await setFooterTMDB(qc, true)
    },
  })
}

/**
 * The footer's TMDB attribution follows the key at once (other users see it on
 * their next visit). A status read still on its way (e.g. after signing in) must
 * not bring the old value back, so it is cancelled, then asked for again.
 */
async function setFooterTMDB(qc: QueryClient, tmdb: boolean) {
  await qc.cancelQueries({ queryKey: setupKey })
  qc.setQueryData<SetupStatus>(setupKey, (s) => s && { ...s, tmdb })
  void qc.invalidateQueries({ queryKey: setupKey })
}

export function useDeleteTMDBKey() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => api<void>('/admin/tmdb', { method: 'DELETE' }),
    onSuccess: async () => {
      await qc.cancelQueries({ queryKey: tmdbKeyKey })
      qc.setQueryData<TMDBKeyInfo>(tmdbKeyKey, { configured: false, format: null, last4: null, checkedAt: null })
      await setFooterTMDB(qc, false)
    },
  })
}
