import { useMutation, useQueryClient } from '@tanstack/react-query'
import type { Category } from '../lib/categories'
import { api } from './client'

/** What setting or resetting a title's categories answers. */
export interface TitleCategories {
  categories: Category[]
  categoriesManual: boolean
}

/**
 * Administrator: set a movie's, a series' or a book's categories by hand (categories), or put them
 * back under the automatic rule (null). Everything that shows categories is asked again.
 */
export function useSetCategories(id: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (categories: Category[] | null) =>
      api<TitleCategories>(
        `/admin/catalog/${id}/categories`,
        categories === null ? { method: 'DELETE' } : { method: 'PUT', body: JSON.stringify({ categories }) },
      ),
    // The title pages' refresh is returned, so the save stays pending until the
    // page has the new categories: the edit must not be reopened with the old ones.
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['library'] })
      void qc.invalidateQueries({ queryKey: ['admin', 'catalog'] })
      return Promise.all([qc.invalidateQueries({ queryKey: ['movie'] }), qc.invalidateQueries({ queryKey: ['series'] }), qc.invalidateQueries({ queryKey: ['book'] })])
    },
  })
}
