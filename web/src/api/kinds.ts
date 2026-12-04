import { useMutation, useQueryClient } from '@tanstack/react-query'
import type { Kind } from '../lib/kinds'
import { api } from './client'

/** What setting or resetting a title's kinds answers. */
export interface TitleKinds {
  kinds: Kind[]
  kindsManual: boolean
}

/**
 * Administrator: set a movie's or a series' kinds by hand (kinds), or put them
 * back under the automatic rule (null). Everything that shows kinds is asked again.
 */
export function useSetKinds(id: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (kinds: Kind[] | null) =>
      api<TitleKinds>(
        `/admin/catalog/${id}/kinds`,
        kinds === null ? { method: 'DELETE' } : { method: 'PUT', body: JSON.stringify({ kinds }) },
      ),
    // The title pages' refresh is returned, so the save stays pending until the
    // page has the new kinds: the edit must not be reopened with the old ones.
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['list'] })
      void qc.invalidateQueries({ queryKey: ['admin', 'catalog'] })
      return Promise.all([qc.invalidateQueries({ queryKey: ['movie'] }), qc.invalidateQueries({ queryKey: ['series'] })])
    },
  })
}
