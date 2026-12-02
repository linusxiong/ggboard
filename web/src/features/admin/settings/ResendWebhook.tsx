import { Button } from '@heroui/react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Webhook } from 'lucide-react'
import { CopyButton } from '@/components/CopyButton'
import { HelpTip } from '@/components/HelpTip'
import { useT } from '@/i18n'
import { api, isApiError } from '@/lib/api/client'
import { qk } from '@/lib/api/queries'
import { errorMessage } from '@/lib/errors'
import { toast } from '@/lib/toast'

/** `POST /guest/mail/resend/webhook` (docs/API.md "Guest"), relative to `app_url`. */
export const RESEND_WEBHOOK_PATH = '/api/v1/guest/mail/resend/webhook'

/** `POST /admin/settings/resend/webhook` */
interface Registration {
  url?: string
  webhook_id?: string
  created?: boolean
}

/**
 * The webhook URL to enter in Resend, under the 「邮件工单」 settings section while it is on, with a button that
 * registers it in Resend (`POST /admin/settings/resend/webhook`: creates or reuses the webhook and saves its signing
 * secret). The endpoint reads the saved settings, so it waits while they have unsaved changes. 400 field errors
 * (missing key, refused key or URL) go to the fields via `onFieldErrors`.
 */
export function ResendWebhook({
  appUrl,
  dirty,
  hasSecret,
  onFieldErrors,
}: {
  appUrl: string
  dirty: boolean
  /** A webhook signing secret is saved (tickets by e-mail work only with one). */
  hasSecret: boolean
  onFieldErrors?: (errors: Record<string, string>) => void
}) {
  const t = useT('admin-settings')
  const qc = useQueryClient()
  const base = appUrl.trim().replace(/\/+$/, '')
  const url = base ? base + RESEND_WEBHOOK_PATH : ''
  const register = useMutation({
    mutationFn: () => api.post<Registration>('/admin/settings/resend/webhook'),
    onSuccess: async (r) => {
      toast.success(t(r?.created ? 'email.webhookCreated' : 'email.webhookReused'))
      await qc.invalidateQueries({ queryKey: qk.admin.settings() })
    },
    onError: (e) => {
      if (isApiError(e) && Object.keys(e.errors).length) {
        const fields: Record<string, string> = {}
        for (const [k, msgs] of Object.entries(e.errors)) if (msgs[0]) fields[k] = msgs[0]
        onFieldErrors?.(fields)
      }
      toast.error(errorMessage(e))
    },
  })
  return (
    <div
      role="group"
      aria-labelledby="resend-webhook"
      className="surface-card flex flex-col gap-2 px-5 py-4 sm:px-6"
    >
      <div className="flex items-center gap-1">
        <span id="resend-webhook" className="text-subhead text-label-secondary">
          {t('email.webhookTitle')}
        </span>
        <HelpTip subject={t('email.webhookTitle')}>{t('email.webhookHint')}</HelpTip>
      </div>
      {url ? (
        <>
          <div className="flex items-center gap-2">
            <code className="min-w-0 flex-1 truncate font-mono text-subhead text-label" title={url}>
              {url}
            </code>
            <CopyButton value={url} variant="ghost" label={t('email.webhookTitle')} />
          </div>
          <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
            <Button
              variant="secondary"
              isDisabled={dirty || register.isPending}
              isPending={register.isPending}
              onPress={() => register.mutate()}
            >
              <Webhook className="size-4" aria-hidden />
              {t('email.webhookRegister')}
            </Button>
            {dirty ? (
              <p className="text-footnote text-label-secondary">{t('email.webhookUnsaved')}</p>
            ) : hasSecret ? null : (
              <p className="text-footnote text-label-orange">{t('email.webhookNoSecret')}</p>
            )}
          </div>
        </>
      ) : (
        <p className="text-footnote text-label-secondary">{t('email.webhookNoUrl')}</p>
      )}
    </div>
  )
}
