import type { ReactNode } from 'react'
import { isPrerendering } from '@/lib/snapshot'

/**
 * The variant for the current session. A snapshot cannot know the visitor, so it carries both and
 * `<html data-session>`, set by the boot script before the first paint, shows one (theme.css).
 */
export function BySession({
  signedIn,
  guest,
  member,
}: {
  signedIn: boolean
  guest: ReactNode
  member: ReactNode
}) {
  if (!isPrerendering()) return signedIn ? member : guest
  return (
    <>
      <span data-session-only="guest">{guest}</span>
      <span data-session-only="member">{member}</span>
    </>
  )
}
