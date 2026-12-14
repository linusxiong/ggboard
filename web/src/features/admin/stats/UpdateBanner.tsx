/**
 * A security release is out (docs/API.md "Panel updates": `available && latest.security`): a banner
 * on the admin dashboard linking to /admin/system. Dismissed per version (localStorage), so the next
 * security release shows it again. Ordinary releases only get the sidebar dot.
 */
import { Alert, Button } from '@heroui/react'
import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { X } from 'lucide-react'
import { useState } from 'react'
import { bannerDismissed, dismissBanner } from '@/features/admin/system/updates'
import { useT } from '@/i18n'
import { updateStatusQuery } from '@/lib/api/queries'
import { updateDue } from '@/lib/api/update'
import { buttonClass } from '@/lib/button'

export function UpdateBanner() {
  const t = useT('admin-stats')
  // The dashboard is admin-only (requireAdmin), like the endpoint.
  const status = useQuery(updateStatusQuery())
  const [dismissed, setDismissed] = useState<string | null>(null)
  const s = status.data
  if (!updateDue(s) || !s.latest.security) return null
  const version = s.latest.version
  if (dismissed === version || bannerDismissed(version)) return null

  return (
    <Alert status="danger" role="status" aria-labelledby="update-banner-title">
      <Alert.Indicator />
      <Alert.Content className="flex min-w-0 flex-1 flex-col gap-2">
        <Alert.Title id="update-banner-title">{t('update.title', { version })}</Alert.Title>
        <Alert.Description>{t('update.body', { current: s.current })}</Alert.Description>
        <Link
          to="/admin/system"
          className={buttonClass({ variant: 'secondary', size: 'sm', className: 'self-start' })}
        >
          {t('update.view')}
        </Link>
      </Alert.Content>
      <Button
        isIconOnly
        size="sm"
        variant="ghost"
        aria-label={t('update.dismiss', { version })}
        className="-me-1 -mt-1 shrink-0 text-label-secondary"
        onPress={() => {
          dismissBanner(version)
          setDismissed(version)
        }}
      >
        <X className="size-4" aria-hidden />
      </Button>
    </Alert>
  )
}
