/** A list of small forms (feature cards, questions, footer links): add, remove, reorder, edit. */
import { Button } from '@heroui/react'
import { Plus, Trash2 } from 'lucide-react'
import { type ReactNode, useRef } from 'react'
import { flushSync } from 'react-dom'
import { useT } from '@/i18n'
import { announce } from '@/lib/announce'
import { GroupError } from './GroupLabel'
import { moveItem } from './model'
import { SortableList } from './SortableList'
import { useItemKeys } from './useItemKeys'
import { useStableCallback } from './useStableCallback'

interface ItemListProps<T> {
  /** Accessible name of the list. */
  label: string
  items: readonly T[]
  max: number
  /** A new, empty item. */
  blank: T
  /** `path` names the edited field (`2.title`); without it the list changed shape. */
  onChange: (items: T[], path?: string) => void
  /** Heading of row `n` (1-based). */
  itemTitle: (n: number) => string
  addLabel: string
  /** Shown while the list is empty. */
  empty?: ReactNode
  /** Problem of the list as a whole. */
  error?: string
  /** `setPath('2.title', value)` replaces one field; the function never changes. */
  children: (item: T, index: number, setPath: (path: string, value: string) => void) => ReactNode
}

export function ItemList<T extends object>({
  label,
  items,
  max,
  blank,
  onChange,
  itemTitle,
  addLabel,
  empty,
  error,
  children,
}: ItemListProps<T>) {
  const t = useT('admin-settings')
  const rootRef = useRef<HTMLDivElement>(null)
  const addRef = useRef<HTMLButtonElement>(null)
  const { keys, move, remove } = useItemKeys(items.length)
  const row = (i: number) => rootRef.current?.querySelectorAll<HTMLElement>('.gg-item')[i]

  const setPath = useStableCallback((path: string, value: string) => {
    const [index, field] = path.split('.') as [string, string]
    onChange(
      items.map((item, j) => (j === Number(index) ? { ...item, [field]: value } : item)),
      path,
    )
  })
  const add = () => {
    flushSync(() => onChange([...items, { ...blank }]))
    row(items.length)?.querySelector<HTMLElement>('input:not([type="hidden"]), textarea')?.focus()
  }
  const drop = (i: number) => {
    flushSync(() => {
      remove(i)
      onChange(items.filter((_, j) => j !== i))
    })
    announce(t('appearance.list.removed', { name: itemTitle(i + 1) }))
    // The focus was on the removed row: on to the row that took its place, else the one before, else 添加.
    const next = row(Math.min(i, items.length - 2))?.querySelector<HTMLElement>('[data-remove]')
    ;(next ?? addRef.current)?.focus()
  }

  return (
    <div ref={rootRef} className="flex flex-col gap-3" data-invalid={error ? true : undefined}>
      {items.length === 0 ? (
        empty
      ) : (
        <SortableList
          label={label}
          count={items.length}
          itemKey={(i) => keys[i]!}
          itemName={(i) => itemTitle(i + 1)}
          onMove={(from, to) => {
            move(from, to)
            onChange(moveItem(items, from, to))
          }}
        >
          {(i, { grip, arrows }) => (
            <div className="gg-item">
              <div className="flex items-center gap-1">
                {grip}
                <span className="min-w-0 flex-1 truncate text-footnote font-semibold text-label-secondary">
                  {itemTitle(i + 1)}
                </span>
                {arrows}
                <Button
                  size="sm"
                  variant="ghost"
                  isIconOnly
                  data-remove=""
                  aria-label={t('appearance.list.remove', { name: itemTitle(i + 1) })}
                  onPress={() => drop(i)}
                >
                  <Trash2 className="size-4" aria-hidden />
                </Button>
              </div>
              {children(items[i]!, i, setPath)}
            </div>
          )}
        </SortableList>
      )}
      <GroupError>{error}</GroupError>
      <div className="flex flex-wrap items-center gap-2">
        <Button ref={addRef} size="sm" variant="secondary" isDisabled={items.length >= max} onPress={add}>
          <Plus className="size-4" aria-hidden />
          {addLabel}
        </Button>
        <span className="text-footnote text-label-secondary tabular-nums">
          {t('appearance.list.count', { used: items.length, max })}
        </span>
      </div>
    </div>
  )
}
