/** `GET /admin/settings` for the pages that edit settings (settings, questions of the home page), and its upkeep. */
import { type QueryClient, queryOptions } from '@tanstack/react-query'
import { adminApi } from '@/lib/api'
import { guestConfigQuery, qk } from '@/lib/api/queries'

export const settingsQuery = () =>
  queryOptions({
    queryKey: [...qk.admin.settings(), 'meta'] as const,
    queryFn: ({ signal }) => adminApi.settingsWithMeta(signal),
  })

/**
 * After a save: public settings (site name, logo, accent, currency, home page…) reach this very window through
 * `/guest/config`. It is asked for, not only marked stale: no component may be reading it, as the document brought
 * the brand along.
 */
export const refreshSettings = (qc: QueryClient) =>
  Promise.all([
    qc.invalidateQueries({ queryKey: qk.admin.settings() }),
    qc.query({ ...guestConfigQuery(), staleTime: 0 }).catch(() => undefined),
  ])
