import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from './client'

/** Administrator: sign-in protection settings. */
export interface SecuritySettings {
  /** Failed attempts for one e-mail before sign-in is locked (3–20). */
  maxLoginAttempts: number
}

export const securityKey = ['admin', 'security'] as const

export function useSecurity() {
  return useQuery({ queryKey: securityKey, queryFn: () => api<SecuritySettings>('/admin/security') })
}

export function useSetSecurity() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (s: SecuritySettings) => api<SecuritySettings>('/admin/security', { method: 'PUT', body: JSON.stringify(s) }),
    onSuccess: async (s) => {
      // A read started before the save must not overwrite what was just saved.
      await qc.cancelQueries({ queryKey: securityKey })
      qc.setQueryData(securityKey, s)
    },
  })
}
