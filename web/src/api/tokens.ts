import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, post } from './client'

/** A personal access token as listed (never the token itself). */
export interface AccessToken {
  id: number
  name: string
  scopes: ('read' | 'write')[]
  createdAt: string
  /** null: never expires. */
  expiresAt: string | null
  /** null: never used. */
  lastUsedAt: string | null
  expired: boolean
}

/** The answer to creating a token: the token string comes only once. */
export interface AccessTokenCreated extends AccessToken {
  token: string
}

export interface AccessTokenInput {
  name: string
  scopes: ('read' | 'write')[]
  /** 30, 90, 365 or null (never). */
  expiresInDays: 30 | 90 | 365 | null
}

export const tokensKey = ['me', 'tokens'] as const

export function useTokens() {
  return useQuery({ queryKey: tokensKey, queryFn: async () => (await api<{ tokens: AccessToken[] }>('/me/tokens')).tokens })
}

/**
 * The answer holds the token itself, so it is kept out of caches: gcTime 0
 * drops the mutation's result as soon as nothing watches it, and the page
 * keeps the token only in its own state.
 */
export function useCreateToken() {
  const qc = useQueryClient()
  return useMutation({
    gcTime: 0,
    mutationFn: (input: AccessTokenInput) => api<AccessTokenCreated>('/me/tokens', post(input)),
    // Not awaited: the new token must show even if the list is slow to reload.
    onSettled: () => {
      void qc.invalidateQueries({ queryKey: tokensKey })
    },
  })
}

export function useDeleteToken() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: number) => api<void>(`/me/tokens/${id}`, { method: 'DELETE' }),
    onSettled: () => qc.invalidateQueries({ queryKey: tokensKey }),
  })
}
