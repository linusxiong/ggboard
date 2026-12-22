import type { ReactNode } from 'react'
import { SegmentedTabs } from '@/components/SegmentedControl'
import { useT } from '@/i18n'
import type { Locale } from '@/lib/api/types'
import { CONTENT_LOCALES, errorsBelow, type NestedErrors } from './model'

interface LocaleTabsProps {
  /** Accessible name of the tab list. */
  label: string
  value: Locale
  onChange: (locale: Locale) => void
  /** Problems by path (`en.title`): a language with any has a red dot. */
  errors: NestedErrors
  children: (locale: Locale) => ReactNode
}

/** One tab per language of the home page's texts. */
export function LocaleTabs({ label, value, onChange, errors, children }: LocaleTabsProps) {
  const t = useT('admin-settings')
  return (
    <SegmentedTabs value={value} onChange={onChange} className="flex flex-col gap-4">
      <SegmentedTabs.List
        aria-label={label}
        size="sm"
        items={CONTENT_LOCALES.map((l) => {
          const text = t(`enums.default_locale.${l}`)
          const broken = Object.keys(errorsBelow(errors, l)).length > 0
          return {
            id: l,
            label: text,
            textValue: broken ? t('appearance.content.tabWithErrors', { name: text }) : text,
            adornment: broken ? (
              <span className="size-2 rounded-full bg-system-red" aria-hidden="true" />
            ) : undefined,
          }
        })}
      />
      {CONTENT_LOCALES.map((l) => (
        <SegmentedTabs.Panel key={l} id={l}>
          {children(l)}
        </SegmentedTabs.Panel>
      ))}
    </SegmentedTabs>
  )
}
