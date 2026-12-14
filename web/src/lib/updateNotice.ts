/**
 * The notice that a newer frontend has been deployed (lib/build.ts `onStale`, wired in router.tsx): a toast that
 * stays until dismissed, with a button that reloads the page. The `core` dictionary is loaded at boot on every page,
 * so the text is there even when the tab's other chunks are already gone from the server.
 */
import { loadNamespaces, t } from '@/i18n'
import { documentNav } from '@/lib/build'
import { toast } from '@/lib/toast'

export const UPDATE_TOAST_ID = 'gg-update'

export function showUpdateNotice(): Promise<void> {
  return loadNamespaces(['core']).then(
    () => {
      toast.info(t('core', 'update.title'), {
        id: UPDATE_TOAST_ID,
        description: t('core', 'update.body'),
        timeout: 0,
        action: { label: t('core', 'update.reload'), onPress: () => documentNav.reload() },
      })
    },
    () => undefined,
  )
}
