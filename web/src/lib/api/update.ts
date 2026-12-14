/** Helpers on `UpdateStatus` (docs/API.md "Panel updates") shared by the admin shell and pages. */
import type { UpdateStatus } from './types'

/**
 * A reminder (the sidebar dot, the dashboard banner) is due: checks are on and a newer release is
 * known. Turning `update_check` off silences them too; the version card still shows the last result.
 */
export function updateDue(
  s: UpdateStatus | undefined,
): s is UpdateStatus & { latest: NonNullable<UpdateStatus['latest']> } {
  return Boolean(s?.enabled && s.available && s.latest)
}
