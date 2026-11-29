import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { meKey, type Credentials, type User } from './auth'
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
    onSuccess: (data) => qc.setQueryData(registrationKey, data),
  })
}

/** Sign up; on success the new user is signed in. */
export function useRegister() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: Credentials) => api<User>('/register', post(input)),
    onSuccess: (user) => qc.setQueryData(meKey, user),
  })
}
