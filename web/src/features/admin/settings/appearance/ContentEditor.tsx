/**
 * `landing_content`: the landing page's texts, one tab per language. An empty field shows the built-in text as its
 * placeholder and is left out of the saved value; cards replace the built-in ones as a whole. The questions are part of
 * the same value and have a page of their own (`features/admin/faq`).
 */
import { Button } from '@heroui/react'
import { ChevronDown } from 'lucide-react'
import { memo, type ReactNode, useState } from 'react'
import { useT } from '@/i18n'
import type { LandingContent, LandingFeature, Locale } from '@/lib/api/types'
import { SelectInput } from '../inputs/Controlled'
import { type BuiltInContent, useBuiltInContent } from './builtIn'
import { GroupError } from './GroupLabel'
import { LANDING_ICON } from './icons'
import { ItemList } from './ItemList'
import { LimitedText } from './LimitedText'
import { LocaleTabs } from './LocaleTabs'
import { useStableCallback } from './useStableCallback'
import {
  CONTENT_LOCALES,
  type ContentByLocale,
  errorsBelow,
  ITEM_LIMITS,
  LANDING_ICONS,
  MAX_FEATURES,
  type NestedErrors,
  TEXT_LIMITS,
  type TextField,
  withField,
} from './model'

interface ContentEditorProps {
  name: string
  label: string
  value: ContentByLocale
  /** `path` is what changed below the setting (`en.features.0.title`). */
  onChange: (value: ContentByLocale, path: string) => void
  error?: string
  errors: NestedErrors
  /** The language being edited; the preview shows the same one. */
  locale: Locale
  onLocaleChange: (locale: Locale) => void
  /** Link to the questions, in the place they have on the page. */
  faqLink?: ReactNode
}

const LONG: ReadonlySet<TextField> = new Set(['subtitle', 'plans_subtitle', 'cta_body'])
/** Paths with an input of their own; any other problem is listed above the tabs. */
const SHOWN = new RegExp(
  `^(${CONTENT_LOCALES.join('|')})\\.(${Object.keys(TEXT_LIMITS).join('|')}|features(\\.\\d+(\\.(icon|title|body))?)?)$`,
)

export const ContentEditor = memo(function ContentEditor({
  name,
  label,
  value,
  onChange,
  error,
  errors,
  locale,
  onLocaleChange,
  faqLink,
}: ContentEditorProps) {
  const elsewhere = Object.entries(errors).filter(([path]) => !SHOWN.test(path))
  return (
    <div id={name} className="flex flex-col gap-4">
      <GroupError>{error}</GroupError>
      {elsewhere.length > 0 ? (
        <ul role="alert" className="flex flex-col gap-1 text-footnote text-danger">
          {elsewhere.map(([path, message]) => (
            <li key={path}>
              {path}: {message}
            </li>
          ))}
        </ul>
      ) : null}
      <LocaleTabs label={label} value={locale} onChange={onLocaleChange} errors={errors}>
        {(l) => (
          <LocaleContent
            name={`${name}.${l}`}
            locale={l}
            value={value[l] ?? {}}
            errors={errorsBelow(errors, l)}
            onChange={(field, next, path = field) =>
              onChange(withField(value, l, field, next), `${l}.${path}`)
            }
            faqLink={faqLink}
          />
        )}
      </LocaleTabs>
    </div>
  )
})

const NO_ITEMS: readonly never[] = []

interface LocaleContentProps {
  name: string
  locale: Locale
  value: LandingContent
  errors: NestedErrors
  onChange: (field: keyof LandingContent, value: LandingContent[keyof LandingContent], path?: string) => void
  faqLink?: ReactNode
}

function LocaleContent({ name, locale, value, errors, onChange: onAnyChange, faqLink }: LocaleContentProps) {
  // Unchanging, so that a key typed into one text renders that text and not the cards too.
  const onChange = useStableCallback(onAnyChange)
  const onText = useStableCallback((field: string, v: string) => onAnyChange(field as TextField, v))
  const t = useT('admin-settings')
  const builtIn = useBuiltInContent(locale)
  const text = (field: TextField) => (
    <LimitedText
      key={field}
      name={`${name}.${field}`}
      label={t(`appearance.content.fields.${field}`)}
      value={value[field] ?? ''}
      path={field}
      onChange={onText}
      max={TEXT_LIMITS[field]}
      lang={locale}
      long={LONG.has(field)}
      placeholder={builtIn.texts[field]}
      error={errors[field]}
    />
  )
  const group = (id: string, prefixes: readonly string[], children: ReactNode, open = false) => (
    <Group
      title={t(`appearance.content.groups.${id}`)}
      // The built-in dictionaries have the same shape in every language, so the groups do too.
      problems={Object.keys(errors)
        .filter((path) => prefixes.some((p) => path === p || path.startsWith(`${p}.`)))
        .join()}
      defaultOpen={open}
    >
      {children}
    </Group>
  )
  return (
    <div className="flex flex-col gap-3">
      {group(
        'hero',
        ['eyebrow', 'title', 'highlight', 'subtitle', 'cta_primary', 'cta_secondary'],
        <>
          {text('eyebrow')}
          <div className="gg-item__pair">
            {text('title')}
            {text('highlight')}
          </div>
          {text('subtitle')}
          <div className="gg-item__pair">
            {text('cta_primary')}
            {text('cta_secondary')}
          </div>
        </>,
        true,
      )}
      {group(
        'features',
        ['features_title', 'features'],
        <>
          {text('features_title')}
          <Features
            name={name}
            locale={locale}
            value={value.features ?? NO_ITEMS}
            errors={errors}
            builtIn={builtIn}
            onChange={onChange}
          />
        </>,
      )}
      {group(
        'plans',
        ['plans_title', 'plans_subtitle'],
        <>
          {text('plans_title')}
          {text('plans_subtitle')}
        </>,
      )}
      {faqLink}
      {group(
        'cta',
        ['cta_title', 'cta_body'],
        <>
          {text('cta_title')}
          {text('cta_body')}
        </>,
      )}
    </div>
  )
}

/** One folding part of the page. It opens on its own when a new problem appears inside. */
function Group({
  title,
  problems,
  defaultOpen,
  children,
}: {
  title: string
  problems: string
  defaultOpen: boolean
  children: ReactNode
}) {
  const [open, setOpen] = useState(defaultOpen || problems !== '')
  const [seen, setSeen] = useState(problems)
  if (seen !== problems) {
    setSeen(problems)
    if (problems) setOpen(true)
  }
  return (
    <details
      className="group rounded-xl bg-fill-quaternary px-4 py-3"
      open={open}
      onToggle={(e) => setOpen(e.currentTarget.open)}
    >
      <summary className="flex cursor-pointer list-none items-center justify-between gap-2 text-subhead font-medium text-label [&::-webkit-details-marker]:hidden">
        <span className="flex items-center gap-2">
          {title}
          {problems ? (
            <span className="size-2 shrink-0 rounded-full bg-system-red" aria-hidden="true" />
          ) : null}
        </span>
        <ChevronDown
          className="size-4 shrink-0 group-open:rotate-180 motion-safe:transition-transform"
          aria-hidden="true"
        />
      </summary>
      <div className="mt-3 flex flex-col gap-4">{children}</div>
    </details>
  )
}

interface FeaturesProps {
  name: string
  locale: Locale
  value: readonly LandingFeature[]
  errors: NestedErrors
  builtIn: BuiltInContent
  onChange: LocaleContentProps['onChange']
}

const Features = memo(function Features({ name, locale, value, errors, builtIn, onChange }: FeaturesProps) {
  const t = useT('admin-settings')
  const iconOptions = LANDING_ICONS.map((icon) => {
    const Icon = LANDING_ICON[icon]
    const text = t(`enums.landing_icon.${icon}`)
    return {
      value: icon,
      textValue: text,
      label: (
        <span className="flex items-center gap-2">
          <Icon className="size-4 shrink-0" aria-hidden="true" />
          {text}
        </span>
      ),
    }
  })
  return (
    <ItemList<LandingFeature>
      label={t('appearance.content.groups.features')}
      items={value}
      max={MAX_FEATURES}
      blank={{
        icon: LANDING_ICONS.find((icon) => value.every((f) => f.icon !== icon)) ?? 'sparkles',
        title: '',
        body: '',
      }}
      onChange={(next, path) => onChange('features', next, path ? `features.${path}` : 'features')}
      itemTitle={(n) => t('appearance.content.card', { n })}
      addLabel={t('appearance.content.addCard')}
      empty={
        <BuiltInList count={builtIn.features.length} onCopy={() => onChange('features', builtIn.features)} />
      }
      error={errors.features}
    >
      {(card, i, setPath) => (
        <>
          <div className="gg-item__pair">
            <SelectInput
              name={`${name}.features.${i}.icon`}
              label={t('appearance.content.fields.icon')}
              value={card.icon}
              onChange={(v) => v && setPath(`${i}.icon`, v)}
              options={iconOptions}
              error={errors[`features.${i}.icon`]}
            />
            <LimitedText
              name={`${name}.features.${i}.title`}
              label={t('appearance.content.fields.item_title')}
              value={card.title ?? ''}
              path={`${i}.title`}
              onChange={setPath}
              max={ITEM_LIMITS.title}
              lang={locale}
              error={errors[`features.${i}.title`] ?? errors[`features.${i}`]}
            />
          </div>
          <LimitedText
            name={`${name}.features.${i}.body`}
            label={t('appearance.content.fields.item_body')}
            value={card.body ?? ''}
            path={`${i}.body`}
            onChange={setPath}
            max={ITEM_LIMITS.body}
            lang={locale}
            long
            error={errors[`features.${i}.body`]}
          />
        </>
      )}
    </ItemList>
  )
})

/** Stands for an empty list: the site shows the built-in entries, which can be taken over and edited. */
function BuiltInList({ count, onCopy }: { count: number; onCopy: () => void }) {
  const t = useT('admin-settings')
  return (
    <div className="flex flex-wrap items-center gap-2">
      <p className="text-footnote text-label-secondary">{t('appearance.content.builtIn')}</p>
      {count > 0 ? (
        <Button size="sm" variant="tertiary" onPress={onCopy}>
          {t('appearance.content.copyBuiltIn')}
        </Button>
      ) : null}
    </div>
  )
}
