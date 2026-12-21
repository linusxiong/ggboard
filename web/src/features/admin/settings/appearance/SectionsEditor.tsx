import { memo, useId, useState } from 'react'
import { useT } from '@/i18n'
import type { LandingSection } from '@/lib/api/types'
import { SwitchInput } from '../inputs/Controlled'
import { GroupError, GroupLabel } from './GroupLabel'
import { moveItem, orderSections } from './model'
import { SortableList } from './SortableList'

interface SectionsEditorProps {
  name: string
  label: string
  description?: string
  value: readonly LandingSection[]
  onChange: (value: LandingSection[]) => void
  error?: string
}

/**
 * `landing_sections`: every section of the landing page in display order, each with a switch. A hidden section keeps
 * its place in the list while the page is open (the setting itself only holds the shown ones).
 */
export const SectionsEditor = memo(function SectionsEditor({
  name,
  label,
  description,
  value,
  onChange,
  error,
}: SectionsEditorProps) {
  const t = useT('admin-settings')
  const id = useId()
  const [order, setOrder] = useState(() => orderSections(value))
  const rows = orderSections(value, order)
  const nameOf = (s: LandingSection) => t(`enums.landing_sections.${s}`)
  const apply = (next: LandingSection[], shown: ReadonlySet<LandingSection>) => {
    setOrder(next)
    onChange(next.filter((s) => shown.has(s)))
  }
  return (
    <div
      role="group"
      id={name}
      aria-labelledby={`${id}-label`}
      className="flex min-w-0 flex-col gap-2"
      data-invalid={error ? true : undefined}
    >
      <GroupLabel id={`${id}-label`} label={label} help={description} />
      <SortableList
        label={label}
        count={rows.length}
        itemKey={(i) => rows[i]!}
        itemName={(i) => nameOf(rows[i]!)}
        onMove={(from, to) => apply(moveItem(rows, from, to), new Set(value))}
      >
        {(i, { grip, arrows }) => {
          const section = rows[i]!
          return (
            <div className="gg-sortable__row">
              {grip}
              <SwitchInput
                layout="inline"
                className="min-w-0 flex-1"
                label={nameOf(section)}
                value={value.includes(section)}
                onChange={(on) => {
                  const shown = new Set(value)
                  if (on) shown.add(section)
                  else shown.delete(section)
                  apply(rows, shown)
                }}
              />
              {arrows}
            </div>
          )
        }}
      </SortableList>
      <GroupError>{error}</GroupError>
    </div>
  )
})
