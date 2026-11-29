import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from './client'

/** The server's TMDB key as the administrator sees it (the key itself never leaves the server). */
export interface TMDBKeyInfo {
  configured: boolean
  format?: 'token' | 'api_key'
  last4?: string
  checkedAt?: string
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
    },
  })
}

export function useDeleteTMDBKey() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => api<void>('/admin/tmdb', { method: 'DELETE' }),
    onSuccess: async () => {
      await qc.cancelQueries({ queryKey: tmdbKeyKey })
      qc.setQueryData(tmdbKeyKey, { configured: false })
    },
  })
}
