import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { meKey, type User } from './auth'
import { api, post } from './client'
import type { MediaServer, UnmatchedItem } from './media'

/** A Plex account on the administrator's server, with its link. */
export interface AdminMediaAccount {
  /** Its plex.tv id: what an offer names. */
  id: string
  name: string
  kind: 'owner' | 'friend' | 'home'
  /** none; self (linked by the user); an administrator's link offered, accepted or declined. */
  link: 'none' | 'self' | 'offered' | 'accepted' | 'declined'
  /** blocked: the administrator blocked the user, so nothing is read for the link. */
  user: { id: number; name: string; blocked: boolean } | null
  /** When it was offered (offered), answered or linked. */
  changedAt: string | null
}

/** A server the administrator's own Plex account owns. */
export interface AdminMediaServer {
  id: number
  kind: 'plex'
  name: string
  connection: MediaServer['connection']
  checkedAt: string
  syncedAt: string | null
  error: MediaServer['error']
  /** Movies and shows not matched, in every library. */
  unmatched: number
  libraries: { key: string; title: string; type: 'movie' | 'show'; items: number; unmatched: number; syncedAt: string | null }[]
  accounts: AdminMediaAccount[]
}

export interface AdminMedia {
  servers: AdminMediaServer[]
  /** The users a link may be offered to (not blocked, not the administrator). */
  users: { id: number; name: string }[]
  /** The administrator's sync waits or runs. */
  syncing: boolean
}

export const adminMediaKey = ['admin', 'media'] as const
const adminUnmatchedKey = ['admin', 'media', 'unmatched'] as const

/** How often the page asks whether a sync it asked for is done. */
const SYNC_POLL_MS = 2000

/** Administration → Media servers (from Framepage's database only); read again every two seconds while a sync runs. */
export function useAdminMedia() {
  const qc = useQueryClient()
  return useQuery({
    queryKey: adminMediaKey,
    queryFn: async () => {
      const before = qc.getQueryData<AdminMedia>(adminMediaKey)
      const now = await api<AdminMedia>('/admin/media/servers')
      if (before?.syncing && !now.syncing) void qc.invalidateQueries({ queryKey: adminUnmatchedKey })
      return now
    },
    refetchInterval: (q) => (q.state.data?.syncing ? SYNC_POLL_MS : false),
  })
}

/** "Sync now" for a server: nudges the administrator's sync; useAdminMedia follows it. */
export function useAdminMediaSync() {
  const qc = useQueryClient()
  const account = () => qc.getQueryData<User | null>(meKey)?.id ?? null
  return useMutation({
    mutationFn: (serverId: number) => api<AdminMedia>(`/admin/media/servers/${serverId}/sync`, post()),
    onMutate: () => ({ account: account() }),
    onSuccess: (data, _v, ctx) => {
      // Not when another account signed in meanwhile: the answer isn't theirs.
      if (ctx.account !== account()) return
      qc.setQueryData(adminMediaKey, data)
      // A short sync may be over already: then nothing follows it to read the not-matched list again.
      if (!data.syncing) void qc.invalidateQueries({ queryKey: adminUnmatchedKey })
    },
  })
}

/** Offers to link a Plex account on the server to a user. */
export function useOfferLink() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (v: { serverId: number; accountId: string; userId: number }) =>
      api<AdminMedia>(`/admin/media/servers/${v.serverId}/accounts/${encodeURIComponent(v.accountId)}`, {
        method: 'PUT',
        body: JSON.stringify({ userId: v.userId }),
      }),
    onSettled: () => qc.invalidateQueries({ queryKey: adminMediaKey }),
  })
}

/** Takes back an offer the user hasn't answered. */
export function useWithdrawOffer() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (v: { serverId: number; accountId: string }) =>
      api<void>(`/admin/media/servers/${v.serverId}/accounts/${encodeURIComponent(v.accountId)}`, { method: 'DELETE' }),
    onSettled: () => qc.invalidateQueries({ queryKey: adminMediaKey }),
  })
}

/** The items not matched in every library of the administrator's servers (from Framepage's database only). */
export function useAdminUnmatched() {
  return useQuery({
    queryKey: adminUnmatchedKey,
    queryFn: () => api<{ items: UnmatchedItem[]; pending: number }>('/admin/media/unmatched'),
  })
}
