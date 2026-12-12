import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { clearAccountCache, meKey, type Credentials, type Account } from './auth'
import { api, post } from './client'

export const registrationKey = ['registration'] as const

/**
 * Whether sign-up is open (public). Asked again whenever a screen needs it
 * (staleTime 0), so the sign-up link follows what the administrator just did.
 */
export function useRegistrationStatus() {
  return useQuery({
    queryKey: registrationKey,
    queryFn: () => api<{ open: boolean }>('/registration'),
    staleTime: 0,
  })
}

/** Administrator: open or close sign-up. */
export function useSetRegistration() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (open: boolean) =>
      api<{ open: boolean }>('/admin/registration', { method: 'PUT', body: JSON.stringify({ open }) }),
    onSuccess: async (data) => {
      // A status request started before the change must not overwrite it.
      await qc.cancelQueries({ queryKey: registrationKey })
      qc.setQueryData(registrationKey, data)
    },
  })
}

/** Sign up; on success the new user is signed in. */
export function useRegister() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: Credentials) => api<Account>('/register', post(input)),
    onSuccess: async (account) => {
      await qc.cancelQueries({ queryKey: meKey })
      clearAccountCache(qc)
      qc.setQueryData(meKey, account)
    },
  })
}
