import { useState } from 'react'
import { useRefreshMediaServerAccount, type MediaServer } from '../api/media'

/** Why a media server can't be read, as translation keys. Spelled out so TypeScript checks that every key exists. */
export const SERVER_PROBLEMS = {
  unreachable: { title: 'media.problem.unreachable', text: 'media.problem.unreachableText' },
  address_not_allowed: { title: 'media.problem.address_not_allowed', text: 'media.problem.address_not_allowedText' },
  wrong_server: { title: 'media.problem.wrong_server', text: 'media.problem.wrong_serverText' },
  token_refused: { title: 'media.problem.token_refused', text: 'media.problem.token_refusedText' },
} as const satisfies Record<NonNullable<MediaServer['error']>, { title: string; text: string }>

/**
 * "Check again" of an account's servers: it only starts the check, the
 * background sync does it (busy: a sync runs), and `checking` says so until
 * that sync ended. useMedia follows the sync and brings what it read.
 */
export function useCheckAgain(accountId: number, busy: boolean) {
  const refresh = useRefreshMediaServerAccount()
  const [asked, setAsked] = useState(false)
  if (asked && !busy && !refresh.isPending) setAsked(false)
  return {
    checking: refresh.isPending || (asked && busy),
    error: refresh.error,
    check: () => {
      setAsked(true)
      refresh.mutate(accountId)
    },
  }
}
