import { createFileRoute, useBlocker } from '@tanstack/react-router'
import { confirm } from '@/components/feedback/confirm'
import { FaqPage } from '@/features/admin/faq/FaqPage'
import { loadNamespaces, t } from '@/i18n'
import { requireAdmin } from '@/lib/guards'

/** Not for staff: the questions are settings, which only administrators may save. */
export const Route = createFileRoute('/_admin/admin/faq')({
  beforeLoad: requireAdmin,
  loader: () => loadNamespaces(['admin-settings']),
  component: AdminFaqRoute,
})

/** Asks before leaving the page with unsaved questions. */
function LeaveGuard({ dirty }: { dirty: boolean }) {
  useBlocker({
    shouldBlockFn: async ({ current, next }) => {
      if (!dirty || current.pathname === next.pathname) return false
      const leave = await confirm({
        title: t('admin-settings', 'leave.title'),
        description: t('admin-settings', 'faq.leaveHint'),
        confirmLabel: t('admin-settings', 'leave.confirm'),
        tone: 'danger',
      })
      return !leave
    },
    enableBeforeUnload: dirty,
  })
  return null
}

function AdminFaqRoute() {
  return <FaqPage renderGuard={(dirty) => <LeaveGuard dirty={dirty} />} />
}
