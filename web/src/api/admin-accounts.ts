import { keepPreviousData, useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { meKey } from './auth'
import { api, post } from './client'

/** An account as the administrator's list of users shows it. */
export interface AdminAccount {
  id: number
  email: string
  /** "" until the user sets a name. */
  displayName: string
  role: 'admin' | 'user'
  createdAt: string
  /** null: no sign-in recorded. */
  lastSignInAt: string | null
  /** How many titles are in the user's library. */
  titles: number
  /** When the administrator blocked the account; null = not blocked. */
  blockedAt: string | null
}

export interface AdminAccountsPage {
  /** Every match of the search, not only this page. */
  total: number
  accounts: AdminAccount[]
}

/** A one-time link to set a new password: the token comes only once. */
export interface PasswordReset {
  token: string
  expiresAt: string
}

const PAGE_SIZE = 50
const accountsKey = ['admin', 'accounts'] as const

/** Administrator: every account, newest first, a page at a time ("Show more"). */
export function useAdminAccounts(q: string) {
  return useInfiniteQuery({
    queryKey: [...accountsKey, q],
    queryFn: ({ pageParam }) => {
      const p = new URLSearchParams({ offset: String(pageParam), limit: String(PAGE_SIZE) })
      if (q) p.set('q', q)
      return api<AdminAccountsPage>(`/admin/accounts?${p}`)
    },
    initialPageParam: 0,
    getNextPageParam: (last, pages) => {
      const loaded = pages.reduce((n, p) => n + p.accounts.length, 0)
      return loaded < last.total && last.accounts.length > 0 ? loaded : undefined
    },
    placeholderData: keepPreviousData,
  })
}

export function useDeleteAccount() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: number) => api<void>(`/admin/accounts/${id}`, { method: 'DELETE' }),
    onSettled: () => qc.invalidateQueries({ queryKey: accountsKey }),
  })
}

/** Block (or unblock) an account; blocking also ends its sessions at once. */
export function useBlockAccount() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: { id: number; block: boolean }) =>
      api<void>(`/admin/accounts/${input.id}/${input.block ? 'block' : 'unblock'}`, post()),
    onSettled: () => qc.invalidateQueries({ queryKey: accountsKey }),
  })
}

/** The answer holds the token, so it is kept out of caches (like a new access token). */
export function useCreatePasswordReset() {
  return useMutation({
    gcTime: 0,
    mutationFn: (id: number) => api<PasswordReset>(`/admin/accounts/${id}/password-reset`, post()),
  })
}

/** The address of the page where the user sets the new password; the token is after # so it never reaches a server log. */
export function resetLink(token: string) {
  return `${window.location.origin}/reset-password#${token}`
}

/** Whose password a reset link sets; fails with reset_link_invalid for a link that doesn't work. */
export function useCheckPasswordReset(token: string) {
  return useQuery({
    queryKey: ['password-reset', token],
    queryFn: () => api<{ email: string }>('/password-reset/check', post({ token })),
    enabled: token !== '',
    retry: false,
    gcTime: 0,
    staleTime: Infinity,
  })
}

export function useResetPassword() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: { token: string; password: string }) => api<void>('/password-reset', post(input)),
    // Every session of the account may have ended, perhaps this browser's too
    // (also when the answer was lost after the server committed). Here, not in
    // the form: it runs even if the form is gone by the time the answer comes.
    // Not awaited: the form shows the answer at once, whatever /me takes.
    onSettled: () => {
      void qc.invalidateQueries({ queryKey: meKey })
    },
  })
}
