/**
 * Panel updates (docs/API.md "Panel updates") on the admin pages: the version card on /admin/system
 * and the dashboard banner. The sidebar dot lives in the shell (components/layout/AppShell.tsx); all
 * of them share one query (`updateStatusQuery`, admins only).
 */
import type { Locale, UpdateStatus } from '@/lib/api/types'

/** What the version card leads with. */
export type UpdateView = 'disabled' | 'available' | 'dev' | 'current' | 'failed' | 'never'

export function updateView(s: UpdateStatus): UpdateView {
  if (!s.enabled) return 'disabled'
  if (s.available) return 'available'
  if (s.current_base === null) return 'dev'
  if (s.checked_at) return 'current'
  return s.error ? 'failed' : 'never'
}

/** The release whose security banner was dismissed (one at a time: a newer one shows again). */
export const BANNER_DISMISSED_KEY = 'gg-update-banner'

export function bannerDismissed(version: string): boolean {
  try {
    return globalThis.localStorage?.getItem(BANNER_DISMISSED_KEY) === version
  } catch {
    return false
  }
}

export function dismissBanner(version: string) {
  try {
    globalThis.localStorage?.setItem(BANNER_DISMISSED_KEY, version)
  } catch {
    /* private mode / quota: shown again next time */
  }
}

/** The upgrade section of the deployment guide (binary installs, rollbacks). */
export function upgradeDocsUrl(locale: Locale): string {
  return locale === 'zh-CN'
    ? 'https://github.com/linusxiong/ggboard/blob/main/docs/DEPLOY.zh-CN.md#8-升级'
    : 'https://github.com/linusxiong/ggboard/blob/main/docs/DEPLOY.md#8-upgrading'
}

/** The compose commands of a prebuilt-image upgrade (docs/DEPLOY.md §1 step 5). */
export const COMPOSE_UPGRADE = [
  'docker compose -f docker-compose.prebuilt.yml pull',
  'docker compose -f docker-compose.prebuilt.yml up -d',
].join('\n')
