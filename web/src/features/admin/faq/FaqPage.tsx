/**
 * `/admin/faq`: the questions on the home page, per language, and whether the page shows them. The rows are what
 * visitors see now: without questions of its own a language has the built-in ones, and as long as they are not
 * changed nothing is stored for it, so that later versions can improve them.
 */
import { Alert, Button, Skeleton } from '@heroui/react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { ExternalLink, RotateCcw } from 'lucide-react'
import { type ReactNode, useMemo, useRef, useState } from 'react'
import { confirm } from '@/components/feedback/confirm'
import { focusFirstInvalid } from '@/components/form/focus'
import { SaveBar } from '@/components/form/SaveBar'
import { PageShell } from '@/components/PageShell'
import { useLocale, useT } from '@/i18n'
import { adminApi, isApiError } from '@/lib/api'
import type { LandingFaq, Locale } from '@/lib/api/types'
import { buttonClass } from '@/lib/button'
import { errorMessage } from '@/lib/errors'
import { toast } from '@/lib/toast'
import '../settings/appearance/appearance.css'
import { useBuiltInContent } from '../settings/appearance/builtIn'
import { GroupError } from '../settings/appearance/GroupLabel'
import { LocaleTabs } from '../settings/appearance/LocaleTabs'
import { CONTENT_LOCALES, errorsBelow, validateAppearance } from '../settings/appearance/model'
import { SwitchInput } from '../settings/inputs/Controlled'
import { sameValue } from '../settings/settingsMeta'
import { refreshSettings, settingsQuery } from '../settings/settingsQuery'
import { FaqList } from './FaqList'
import { faqPatch, readFaqSettings, toStored, withoutBlank } from './model'

/** Edited lists by language; a language that was not touched is missing. */
type Drafts = Partial<Record<Locale, LandingFaq[]>>

const CONTENT = 'landing_content'
const SECTIONS = 'landing_sections'
/** Problems with a place of their own on this page; any other is listed above the questions. */
const SHOWN = new RegExp(
  `^(${SECTIONS}.*|${CONTENT}(\\.(${CONTENT_LOCALES.join('|')})\\.faq(\\.\\d+(\\.[qa])?)?)?)$`,
)

interface FaqPageProps {
  /** Rendered with the dirty state (the route mounts a leave-page guard there). */
  renderGuard?: (dirty: boolean) => ReactNode
}

export function FaqPage({ renderGuard }: FaqPageProps) {
  const t = useT(['admin-settings', 'common'])
  const uiLocale = useLocale()
  const qc = useQueryClient()
  const formRef = useRef<HTMLFormElement>(null)
  const statusRef = useRef<HTMLParagraphElement>(null)
  const settings = useQuery(settingsQuery())
  const stored = useMemo(() => (settings.data ? readFaqSettings(settings.data) : null), [settings.data])
  const zh = useBuiltInContent('zh-CN')
  const en = useBuiltInContent('en')
  const builtIn = { 'zh-CN': zh, en }

  const [locale, setLocale] = useState<Locale>(uiLocale)
  const [drafts, setDrafts] = useState<Drafts>({})
  const [shownDraft, setShown] = useState<boolean>()
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [saving, setSaving] = useState(false)

  const storedList = (l: Locale) => stored?.content[l]?.faq ?? []
  /** What a language would have stored if it was saved now; `[]` = the built-in questions. */
  const ownList = (l: Locale) => {
    const draft = drafts[l]
    return draft ? toStored(draft, builtIn[l].faq) : storedList(l)
  }
  const listOf = (l: Locale) => drafts[l] ?? (storedList(l).length > 0 ? storedList(l) : builtIn[l].faq)
  const shownNow = stored?.sections.includes('faq') ?? true
  const shown = shownDraft ?? shownNow
  const dirty = shown !== shownNow || CONTENT_LOCALES.some((l) => !sameValue(ownList(l), storedList(l)))

  const setList = (l: Locale, next: LandingFaq[], path?: string) => {
    setDrafts((d) => ({ ...d, [l]: next }))
    const list = `${CONTENT}.${l}.faq`
    const changed = path ? `${list}.${path}` : list
    // A problem of the row as a whole is shown at the question, but filling in the answer may solve it too.
    const row = path && `${list}.${path.split('.', 1)[0]}`
    setErrors((e) =>
      Object.fromEntries(
        Object.entries(e).filter(
          ([p]) => p !== CONTENT && p !== list && p !== row && p !== changed && !p.startsWith(`${changed}.`),
        ),
      ),
    )
  }

  const restore = async (l: Locale) => {
    // The pressed button is gone afterwards, and the dialog gives the focus back to where it was when it opened.
    statusRef.current?.focus()
    if (
      ownList(l).length > 0 &&
      !sameValue(ownList(l), builtIn[l].faq) &&
      !(await confirm({
        title: t('faq.restoreConfirm.title'),
        description: t('faq.restoreConfirm.hint', { language: t(`enums.default_locale.${l}`) }),
        confirmLabel: t('faq.restoreConfirm.confirm'),
        tone: 'danger',
      }))
    )
      return
    setList(l, builtIn[l].faq)
  }

  const discard = () => {
    setDrafts({})
    setShown(undefined)
    setErrors({})
  }

  /** Shows problems at their inputs: the first language with one comes to the front. */
  const showErrors = (problems: Record<string, string>) => {
    const texts = errorsBelow(problems, CONTENT)
    const broken = CONTENT_LOCALES.filter((l) => Object.keys(errorsBelow(texts, l)).length > 0)
    if (broken[0] && !broken.includes(locale)) setLocale(broken[0])
    setErrors(problems)
    focusFirstInvalid(formRef.current)
  }

  const save = async () => {
    const sent: Drafts = {}
    const lists: Drafts = {}
    for (const l of CONTENT_LOCALES) {
      const draft = drafts[l]
      if (!draft) continue
      sent[l] = withoutBlank(draft)
      lists[l] = toStored(draft, builtIn[l].faq)
    }
    setDrafts(sent)
    const problems = validateAppearance(
      CONTENT,
      Object.fromEntries(Object.entries(lists).map(([l, faq]) => [l, { faq }])),
      { required: t('appearance.errors.required'), link: '', image: '' },
    )
    if (Object.keys(problems).length > 0) {
      toast.error(t('validation.fix'))
      showErrors(problems)
      return
    }
    setErrors({})
    setSaving(true)
    try {
      // The texts are saved as one value: the ones of this moment go back unchanged, whoever saved them last.
      const now = await adminApi.settingsWithMeta()
      const patch = faqPatch(readFaqSettings(now), lists, shownDraft)
      if (Object.keys(patch).length > 0) await adminApi.patchSettings(patch)
      qc.setQueryData(settingsQuery().queryKey, {
        ...now,
        appearance: { ...(now.appearance as Record<string, unknown> | undefined), ...patch },
      })
      // What was sent is saved. An edit made since then stays unsaved.
      setDrafts(
        (d) =>
          Object.fromEntries(
            Object.entries(d).filter(([l, list]) => !sameValue(list, sent[l as Locale])),
          ) as Drafts,
      )
      setShown((s) => (s === shownDraft ? undefined : s))
      toast.success(t('save.saved', { group: t('faq.title') }))
      await refreshSettings(qc)
    } catch (e) {
      if (isApiError(e) && Object.keys(e.errors).length > 0) {
        toast.error(t('validation.fix'))
        showErrors(
          Object.fromEntries(Object.entries(e.errors).flatMap(([p, [msg]]) => (msg ? [[p, msg]] : []))),
        )
      } else {
        toast.error(errorMessage(e))
      }
    } finally {
      setSaving(false)
    }
  }
  const submit = () => {
    if (dirty && !saving) void save()
  }

  const loadError = settings.error ?? zh.error ?? en.error
  const elsewhere = Object.entries(errors).filter(([path]) => !SHOWN.test(path))
  const textErrors = errorsBelow(errors, CONTENT)

  return (
    <PageShell
      title={t('faq.title')}
      help={t('faq.help')}
      actions={
        shownNow ? (
          <a
            href="/#faq"
            target="_blank"
            rel="noreferrer"
            className={buttonClass({ variant: 'secondary', size: 'sm' })}
          >
            <ExternalLink className="size-4" aria-hidden="true" />
            {t('faq.open')}
          </a>
        ) : null
      }
    >
      {renderGuard?.(dirty)}
      {stored && zh.ready && en.ready ? (
        <form
          ref={formRef}
          noValidate
          aria-label={t('faq.title')}
          className="flex min-w-0 flex-col gap-6"
          onSubmit={(e) => {
            e.preventDefault()
            submit()
          }}
          onKeyDown={(e) => {
            if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 's') {
              e.preventDefault()
              submit()
            }
          }}
        >
          <div className="surface-card px-5 py-4 sm:px-6">
            <SwitchInput
              name={SECTIONS}
              label={t('faq.show')}
              description={t('faq.showHelp')}
              value={shown}
              onChange={(next) => {
                setShown(next)
                setErrors((e) =>
                  Object.fromEntries(Object.entries(e).filter(([p]) => !p.startsWith(SECTIONS))),
                )
              }}
              error={Object.entries(errors).find(([p]) => p.startsWith(SECTIONS))?.[1]}
            />
          </div>
          <div className="surface-card flex min-w-0 flex-col gap-4 px-5 py-4 sm:px-6">
            <GroupError>{errors[CONTENT]}</GroupError>
            {elsewhere.length > 0 ? (
              <ul role="alert" className="flex flex-col gap-1 text-footnote text-danger">
                {elsewhere.map(([path, message]) => (
                  <li key={path}>
                    {path}: {message}
                  </li>
                ))}
              </ul>
            ) : null}
            <LocaleTabs label={t('faq.languages')} value={locale} onChange={setLocale} errors={textErrors}>
              {(l) => {
                const list = listOf(l)
                const own = ownList(l).length > 0
                return (
                  <div className="flex flex-col gap-3">
                    {/* As high with the button as without: the rows below must not move at the first key typed. */}
                    <div className="flex min-h-9 items-center justify-between gap-2">
                      <p
                        ref={statusRef}
                        role="status"
                        tabIndex={-1}
                        className="text-footnote text-label-secondary"
                      >
                        {own ? t('faq.own') : list.length > 0 ? t('faq.builtIn') : null}
                      </p>
                      {own || list.length === 0 ? (
                        <Button size="sm" variant="tertiary" onPress={() => void restore(l)}>
                          <RotateCcw className="size-4" aria-hidden />
                          {t('faq.restore')}
                        </Button>
                      ) : null}
                    </div>
                    <FaqList
                      name={`${CONTENT}.${l}.faq`}
                      locale={l}
                      items={list}
                      errors={errorsBelow(textErrors, `${l}.faq`)}
                      onChange={(next, path) => setList(l, next, path)}
                    />
                    <GroupError>{textErrors[`${l}.faq`]}</GroupError>
                  </div>
                )
              }}
            </LocaleTabs>
          </div>
          <SaveBar
            dirty={dirty}
            saving={saving}
            dirtyLabel={t('save.dirty')}
            cleanLabel={t('save.clean')}
            hint={t('save.shortcut')}
            saveLabel={t('save.save')}
            discardLabel={t('save.discard')}
            onDiscard={discard}
          />
        </form>
      ) : loadError ? (
        <Alert status="danger">
          <Alert.Indicator />
          <Alert.Content>
            <Alert.Title>{t('faq.loadFailed')}</Alert.Title>
            <Alert.Description>{errorMessage(loadError)}</Alert.Description>
          </Alert.Content>
        </Alert>
      ) : (
        <div className="flex flex-col gap-6" aria-busy="true">
          <Skeleton className="h-14 w-full rounded-card" />
          <Skeleton className="h-96 w-full rounded-card" />
        </div>
      )}
    </PageShell>
  )
}
