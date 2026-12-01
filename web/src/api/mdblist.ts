import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from './client'

/** The server's MDBList key as the administrator sees it (the key itself never leaves the server). */
export interface MDBListKeyInfo {
  configured: boolean
  /** null (like checkedAt) when no key is set. */
  last4: string | null
  checkedAt: string | null
}

export const mdblistKeyKey = ['admin', 'mdblist'] as const

export function useMDBListKey() {
  return useQuery({ queryKey: mdblistKeyKey, queryFn: () => api<MDBListKeyInfo>('/admin/mdblist') })
}

/** Checks the key with MDBList and saves it if it works. */
export function useSetMDBListKey() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (key: string) => api<MDBListKeyInfo>('/admin/mdblist', { method: 'PUT', body: JSON.stringify({ key }) }),
    onSuccess: async (info) => {
      // A status read started before the change must not overwrite it.
      await qc.cancelQueries({ queryKey: mdblistKeyKey })
      qc.setQueryData(mdblistKeyKey, info)
      // Movies show other sites' ratings only while there is a key.
      void qc.invalidateQueries({ queryKey: ['movie'] })
    },
  })
}

export function useDeleteMDBListKey() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => api<void>('/admin/mdblist', { method: 'DELETE' }),
    onSuccess: async () => {
      await qc.cancelQueries({ queryKey: mdblistKeyKey })
      qc.setQueryData<MDBListKeyInfo>(mdblistKeyKey, { configured: false, last4: null, checkedAt: null })
      void qc.invalidateQueries({ queryKey: ['movie'] })
    },
  })
}
