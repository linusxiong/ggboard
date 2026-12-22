/**
 * A short list whose rows are reordered by dragging a grip (mouse, pen, touch) or with ↑ / ↓ buttons (keyboard,
 * screen reader). The buttons move one step, keep the focus on the row and announce its new place; the grip is a
 * pointer shortcut for the same thing, so assistive technology does not see it.
 *
 *   <SortableList label="Sections" count={n} itemKey={(i) => ids[i]} itemName={(i) => names[i]} onMove={move}>
 *     {(i, controls) => <Row grip={controls.grip} arrows={controls.arrows} />}
 *   </SortableList>
 *
 * While dragging, the row follows the pointer 1:1 (direct style writes, no render per move) and the others make room
 * with a transition. On release the new order is rendered at once and the row settles from where it was let go. A
 * pressed ↑ / ↓ button lets the two rows change places in the same way; with the keyboard they are there at once.
 */
import { Button } from '@heroui/react'
import { ChevronDown, ChevronUp, GripVertical } from 'lucide-react'
import { type PointerEvent as ReactPointerEvent, type ReactNode, useEffect, useRef } from 'react'
import { flushSync } from 'react-dom'
import { useT } from '@/i18n'
import { announce } from '@/lib/announce'
import { cx } from '@/lib/cn'
import { capturePointer } from '@/lib/pointer'

interface SortableControls {
  /** The drag handle (hidden from assistive technology). */
  grip: ReactNode
  /** The ↑ / ↓ buttons. */
  arrows: ReactNode
}

interface SortableListProps {
  /** Accessible name of the list. */
  label: string
  count: number
  itemKey: (index: number) => string | number
  /** What the buttons and the announcement call a row. */
  itemName: (index: number) => string
  onMove: (from: number, to: number) => void
  children: (index: number, controls: SortableControls) => ReactNode
  className?: string
}

/** Distance from the window edge at which a drag starts to scroll the page. */
const EDGE = 72
const reducedMotion = () => window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ?? false

/** Where a row is seen on the page, a running animation included. */
const seenAt = (row: Element) => row.getBoundingClientRect().top + window.scrollY

/** Moves a row to its place from where it was last seen; the row in hand (`zIndex` 1) passes over the others. */
function settle(row: HTMLElement | undefined, from: number, zIndex: 0 | 1) {
  if (!row || reducedMotion()) return
  for (const running of row.getAnimations?.() ?? []) running.cancel()
  const offset = from - seenAt(row)
  row.animate?.(
    [
      { transform: `translateY(${offset}px)`, zIndex },
      { transform: 'none', zIndex },
    ],
    { duration: 220, easing: 'cubic-bezier(0.32, 0.72, 0, 1)' },
  )
}

export function SortableList({
  label,
  count,
  itemKey,
  itemName,
  onMove,
  children,
  className,
}: SortableListProps) {
  const t = useT('admin-settings')
  const listRef = useRef<HTMLOListElement>(null)
  const stopRef = useRef<(() => void) | null>(null)
  // Leaving the page mid-drag drops the listeners.
  useEffect(() => () => stopRef.current?.(), [])

  const rows = () => [...(listRef.current?.children ?? [])] as HTMLElement[]
  const announceMove = (name: string, to: number) =>
    announce(t('appearance.list.moved', { name, position: to + 1, count }))

  const step = (from: number, by: -1 | 1, moves: boolean) => {
    const name = itemName(from)
    const to = from + by
    const places = rows().map(seenAt)
    // Rendered at once: the row's own button is focused again (it may have moved in the DOM), or its
    // neighbour when the row reached the end of the list.
    flushSync(() => onMove(from, to))
    const arrows = rows()[to]?.querySelectorAll<HTMLButtonElement>('[data-move]')
    const again = [...(arrows ?? [])].find((b) => b.dataset.move === String(by) && !b.disabled)
    ;(again ?? [...(arrows ?? [])].find((b) => !b.disabled))?.focus()
    announceMove(name, to)
    if (!moves) return
    settle(rows()[to], places[from]!, 1)
    settle(rows()[from], places[to]!, 0)
  }

  const startDrag = (from: number) => (down: ReactPointerEvent<HTMLElement>) => {
    if (down.button !== 0 || !down.isPrimary || count < 2) return
    down.preventDefault()
    const grip = down.currentTarget
    const all = rows()
    const row = all[from]
    if (!row || !capturePointer(grip, down.pointerId)) return
    listRef.current?.setAttribute('data-sorting', '')
    row.setAttribute('data-dragging', '')

    // Positions on the page, so scrolling during the drag does not matter.
    const boxes = all.map((el) => {
      const box = el.getBoundingClientRect()
      return { top: box.top + window.scrollY, height: box.height }
    })
    const own = boxes[from]!
    const gap = boxes.length > 1 ? boxes[1]!.top - boxes[0]!.top - boxes[0]!.height : 0
    const startY = down.clientY + window.scrollY
    let clientY = down.clientY
    let to = from
    let frame = 0

    const place = () => {
      const dy = clientY + window.scrollY - startY
      row.style.transform = `translateY(${dy}px)`
      const center = own.top + own.height / 2 + dy
      to = boxes.filter((b, i) => i !== from && b.top + b.height / 2 < center).length
      all.forEach((el, i) => {
        if (i === from) return
        const shift = i > from && i <= to ? -1 : i < from && i >= to ? 1 : 0
        el.style.transform = shift ? `translateY(${shift * (own.height + gap)}px)` : ''
      })
    }
    const scrollAtEdge = () => {
      const over = clientY < EDGE ? clientY - EDGE : Math.max(0, clientY - (window.innerHeight - EDGE))
      if (over !== 0) {
        window.scrollBy({ top: over / 6, behavior: 'instant' })
        place()
      }
      frame = requestAnimationFrame(scrollAtEdge)
    }
    const move = (e: PointerEvent) => {
      if (e.pointerId !== down.pointerId) return
      clientY = e.clientY
      place()
    }
    const stop = () => {
      cancelAnimationFrame(frame)
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', drop)
      window.removeEventListener('pointercancel', cancel)
      window.removeEventListener('keydown', escape, true)
      listRef.current?.removeAttribute('data-sorting')
      row.removeAttribute('data-dragging')
      for (const el of all) el.style.transform = ''
      stopRef.current = null
    }
    const finish = (target: number) => {
      const released = seenAt(row)
      const name = itemName(from)
      stop()
      if (target !== from) {
        flushSync(() => onMove(from, target))
        announceMove(name, target)
      }
      settle(rows()[target], released, 1)
    }
    const drop = (e: PointerEvent) => {
      if (e.pointerId === down.pointerId) finish(to)
    }
    const cancel = (e: PointerEvent) => {
      if (e.pointerId === down.pointerId) finish(from)
    }
    const escape = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return
      e.preventDefault()
      e.stopPropagation()
      finish(from)
    }
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', drop)
    window.addEventListener('pointercancel', cancel)
    window.addEventListener('keydown', escape, true)
    stopRef.current = stop
    frame = requestAnimationFrame(scrollAtEdge)
  }

  return (
    <ol ref={listRef} aria-label={label} className={cx('gg-sortable', className)}>
      {Array.from({ length: count }, (_, i) => (
        <li key={itemKey(i)}>
          {children(i, {
            grip: (
              <span className="gg-sortable__grip" aria-hidden="true" onPointerDown={startDrag(i)}>
                <GripVertical className="size-4" />
              </span>
            ),
            arrows: (
              <span className="flex shrink-0">
                {([-1, 1] as const).map((by) => (
                  <Button
                    key={by}
                    size="sm"
                    variant="ghost"
                    isIconOnly
                    data-move={by}
                    isDisabled={by < 0 ? i === 0 : i === count - 1}
                    aria-label={t(by < 0 ? 'appearance.list.up' : 'appearance.list.down', {
                      name: itemName(i),
                    })}
                    onPress={(e) => step(i, by, ['mouse', 'touch', 'pen'].includes(e.pointerType))}
                  >
                    {by < 0 ? (
                      <ChevronUp className="size-4" aria-hidden />
                    ) : (
                      <ChevronDown className="size-4" aria-hidden />
                    )}
                  </Button>
                ))}
              </span>
            ),
          })}
        </li>
      ))}
    </ol>
  )
}
