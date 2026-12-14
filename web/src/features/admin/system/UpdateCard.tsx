/**
 * The panel version card at the top of /admin/system (docs/API.md "Panel updates"): the running and
 * the latest release, the result of the last check, 「立即检查」 (`POST /admin/system/update/check`),
 * the release notes and a collapsed "how to upgrade".
 */
import { Button, Chip, Disclosure, Skeleton } from '@heroui/react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { ArrowUpCircle, CheckCircle2, CircleAlert, ExternalLink, RefreshCw, Settings } from 'lucide-react'
import type { ReactNode } from 'react'
import { CopyButton } from '@/components/CopyButton'
import { DateTime } from '@/components/Formatters'
import { TitleWithHelp } from '@/components/HelpTip'
import { useLocale, useT } from '@/i18n'
import { adminApi } from '@/lib/api'
import { qk, updateStatusQuery } from '@/lib/api/queries'
import { buttonClass } from '@/lib/button'
import { cx } from '@/lib/cn'
import { errorMessage } from '@/lib/errors'
import { toast } from '@/lib/toast'
import { COMPOSE_UPGRADE, type UpdateView, updateView, upgradeDocsUrl } from './updates'

const ICON: Record<UpdateView, { icon: typeof CheckCircle2; tone: string }> = {
  available: { icon: ArrowUpCircle, tone: 'text-label-blue' },
  current: { icon: CheckCircle2, tone: 'text-label-green' },
  failed: { icon: CircleAlert, tone: 'text-label-red' },
  dev: { icon: CircleAlert, tone: 'text-label-secondary' },
  disabled: { icon: CircleAlert, tone: 'text-label-secondary' },
  never: { icon: CircleAlert, tone: 'text-label-secondary' },
}

function Row({ label, children }: { label: string; children: ReactNode }) {
  return (
    <>
      <dt className="text-label-secondary">{label}</dt>
      <dd className="min-w-0 text-end text-label tabular break-all">{children}</dd>
    </>
  )
}

export function UpdateCard() {
  const t = useT(['admin-system', 'common'])
  const locale = useLocale()
  const qc = useQueryClient()
  // The page always reads the stored result afresh (the sidebar keeps it for an hour).
  const status = useQuery({ ...updateStatusQuery(), staleTime: 0 })
  const check = useMutation({
    mutationFn: () => adminApi.checkForUpdate(),
    onSuccess: (data) => {
      qc.setQueryData(qk.admin.update(), data)
      if (data.available && data.latest) toast.success(t('update.found', { version: data.latest.version }))
      else if (data.current_base === null && data.latest)
        toast.success(t('update.latestIs', { version: data.latest.version }))
      else toast.success(t('update.status.current'))
    },
    onError: (e) => {
      toast.error(errorMessage(e))
      // A failed check stores its error; a 409 means the setting changed meanwhile.
      void qc.invalidateQueries({ queryKey: qk.admin.update() })
    },
  })

  const s = status.data
  if (status.isError && !s)
    return (
      <p role="alert" className="surface-card p-5 text-subhead text-label-red">
        {t('update.loadFailed', { error: errorMessage(status.error) })}
      </p>
    )
  if (!s) return <Skeleton className="h-44 w-full rounded-card" />

  const view = updateView(s)
  const { icon: Icon, tone } = ICON[view]
  const latest = s.latest
  const headline =
    view === 'available' && latest
      ? t('update.status.available', { version: latest.version })
      : t(`update.status.${view}`)

  return (
    <section aria-labelledby="update-title" className="surface-card flex flex-col gap-4 p-5">
      <div className="flex flex-wrap items-start justify-between gap-x-4 gap-y-3">
        <div className="flex min-w-0 items-start gap-3">
          <Icon className={cx('mt-0.5 size-6 shrink-0', tone)} aria-hidden />
          <div className="flex min-w-0 flex-col gap-1">
            <TitleWithHelp help={t('update.help')} subject={t('update.title')}>
              <h2 id="update-title" className="text-headline text-label">
                {headline}
              </h2>
            </TitleWithHelp>
            {view === 'available' && latest?.security ? (
              <Chip size="sm" variant="soft" color="danger" className="self-start">
                {t('update.security')}
              </Chip>
            ) : null}
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {latest ? (
            <a
              href={latest.url}
              target="_blank"
              rel="noopener noreferrer"
              className={buttonClass({ variant: 'secondary', size: 'sm' })}
            >
              {t('update.notes')}
              <ExternalLink className="size-4" aria-hidden />
              <span className="sr-only">{t('update.newTab')}</span>
            </a>
          ) : null}
          {s.enabled ? (
            <Button
              size="sm"
              variant={view === 'available' ? 'secondary' : 'primary'}
              isPending={check.isPending}
              onPress={() => check.mutate()}
            >
              <RefreshCw className="size-4" aria-hidden />
              {t('update.check')}
            </Button>
          ) : (
            <Link
              to="/admin/settings"
              search={{ group: 'site' }}
              className={buttonClass({ variant: 'primary', size: 'sm' })}
            >
              <Settings className="size-4" aria-hidden />
              {t('update.enable')}
            </Link>
          )}
        </div>
      </div>

      <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1.5 text-subhead">
        <Row label={t('update.running')}>
          {s.current || '—'}
          {s.current_base === null && view !== 'dev' ? (
            <span className="text-label-secondary"> · {t('update.devBuild')}</span>
          ) : null}
        </Row>
        <Row label={t('update.latest')}>
          {latest ? (
            <>
              {latest.version}
              {latest.published_at ? (
                <span className="text-label-secondary">
                  {' · '}
                  <DateTime value={latest.published_at} format="date" />
                </span>
              ) : null}
            </>
          ) : (
            '—'
          )}
        </Row>
        <Row label={t('update.checkedAt')}>
          <DateTime value={s.checked_at} format="relative" fallback={t('update.never')} />
        </Row>
      </dl>

      {s.error ? (
        <p className="text-footnote break-words text-label-red">
          {t('update.lastError', { error: s.error })}
        </p>
      ) : null}

      <Disclosure className="rounded-xl bg-fill-quaternary">
        <Disclosure.Heading>
          <Disclosure.Trigger className="flex w-full items-center justify-between gap-2 px-3 py-2.5 text-start text-subhead text-label">
            {t('update.howTo.title')}
            <Disclosure.Indicator />
          </Disclosure.Trigger>
        </Disclosure.Heading>
        <Disclosure.Content>
          {/* The list carries its text styles: given to Disclosure.Body they did not apply (17 px text). */}
          <Disclosure.Body>
            <ol className="flex list-decimal flex-col gap-3 ps-6 pe-1 pb-1 text-footnote text-label-secondary">
              <li>{t('update.howTo.backup')}</li>
              <li>
                <p>{t('update.howTo.docker', { version: latest?.version ?? 'x.y.z' })}</p>
                <div className="mt-2 flex flex-col items-start gap-2 sm:flex-row">
                  <pre className="w-full min-w-0 overflow-x-auto rounded-input bg-elevated p-3 font-mono text-footnote text-label sm:flex-1">
                    <code>{COMPOSE_UPGRADE}</code>
                  </pre>
                  <CopyButton value={COMPOSE_UPGRADE} subject={t('update.howTo.commands')} />
                </div>
              </li>
              <li>
                {t('update.howTo.binary')}{' '}
                <a
                  href={upgradeDocsUrl(locale)}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="text-label-blue underline underline-offset-2"
                >
                  {t('update.howTo.docs')}
                  <span className="sr-only">{t('update.newTab')}</span>
                </a>
              </li>
            </ol>
          </Disclosure.Body>
        </Disclosure.Content>
      </Disclosure>
    </section>
  )
}
