import { memo, useId } from 'react'
import { useT } from '@/i18n'
import type { FooterLink } from '@/lib/api/types'
import { TextInput } from '../inputs/Controlled'
import { GroupLabel } from './GroupLabel'
import { ItemList } from './ItemList'
import { ITEM_LIMITS, MAX_LINKS, type NestedErrors } from './model'

interface FooterLinksEditorProps {
  name: string
  label: string
  description?: string
  value: readonly FooterLink[]
  onChange: (value: FooterLink[], path?: string) => void
  error?: string
  /** By path below the setting: `0.url`. */
  errors: NestedErrors
}

/** `footer_links`: up to eight `{label, url}` pairs in display order. */
export const FooterLinksEditor = memo(function FooterLinksEditor({
  name,
  label,
  description,
  value,
  onChange,
  error,
  errors,
}: FooterLinksEditorProps) {
  const t = useT('admin-settings')
  const id = useId()
  return (
    <div role="group" id={name} aria-labelledby={`${id}-label`} className="flex min-w-0 flex-col gap-2">
      <GroupLabel id={`${id}-label`} label={label} help={description} />
      <ItemList<FooterLink>
        label={label}
        items={value}
        max={MAX_LINKS}
        blank={{ label: '', url: '' }}
        onChange={onChange}
        itemTitle={(n) => t('appearance.links.item', { n })}
        addLabel={t('appearance.links.add')}
        error={error}
      >
        {(link, i, setPath) => (
          <div className="gg-item__pair" data-kind="link">
            <TextInput
              name={`${name}.${i}.label`}
              label={t('appearance.links.label')}
              value={link.label ?? ''}
              onChange={(v) => setPath(`${i}.label`, v)}
              maxLength={ITEM_LIMITS.label}
              error={errors[`${i}.label`] ?? errors[i]}
            />
            <TextInput
              name={`${name}.${i}.url`}
              label={t('appearance.links.url')}
              type="url"
              inputMode="url"
              value={link.url ?? ''}
              onChange={(v) => setPath(`${i}.url`, v)}
              placeholder="https://"
              monospace
              error={errors[`${i}.url`]}
            />
          </div>
        )}
      </ItemList>
    </div>
  )
})
