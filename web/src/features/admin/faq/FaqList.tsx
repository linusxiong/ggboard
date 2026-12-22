import { useT } from '@/i18n'
import type { LandingFaq, Locale } from '@/lib/api/types'
import { ItemList } from '../settings/appearance/ItemList'
import { LimitedText } from '../settings/appearance/LimitedText'
import { ITEM_LIMITS, MAX_FAQ, type NestedErrors } from '../settings/appearance/model'

interface FaqListProps {
  name: string
  locale: Locale
  items: readonly LandingFaq[]
  /** Problems by path below the list (`0.q`). */
  errors: NestedErrors
  /** `path` is the edited text (`0.q`); without it the list changed shape. */
  onChange: (items: LandingFaq[], path?: string) => void
}

/** The questions of one language as editable rows. */
export function FaqList({ name, locale, items, errors, onChange }: FaqListProps) {
  const t = useT('admin-settings')
  return (
    <ItemList<LandingFaq>
      label={t('faq.title')}
      items={items}
      max={MAX_FAQ}
      blank={{ q: '', a: '' }}
      onChange={onChange}
      itemTitle={(n) => t('faq.item', { n })}
      addLabel={t('faq.add')}
      empty={<p className="text-footnote text-label-secondary">{t('faq.empty')}</p>}
    >
      {(item, i, setPath) => (
        <div className="gg-item__pair" data-kind="qa">
          <LimitedText
            name={`${name}.${i}.q`}
            label={t('faq.q')}
            value={item.q ?? ''}
            path={`${i}.q`}
            onChange={setPath}
            max={ITEM_LIMITS.q}
            lang={locale}
            error={errors[`${i}.q`] ?? errors[i]}
          />
          <LimitedText
            name={`${name}.${i}.a`}
            label={t('faq.a')}
            value={item.a ?? ''}
            path={`${i}.a`}
            onChange={setPath}
            max={ITEM_LIMITS.a}
            lang={locale}
            long
            error={errors[`${i}.a`]}
          />
        </div>
      )}
    </ItemList>
  )
}
