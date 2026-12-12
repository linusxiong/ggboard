/** A notice: optional cover image, title, date, tags and Markdown content collapsed to a preview. */
import { Button, Chip } from '@heroui/react'
import { ChevronDown } from 'lucide-react'
import {
  type CSSProperties,
  type FocusEvent,
  type RefObject,
  useId,
  useLayoutEffect,
  useRef,
  useState,
} from 'react'
import { flushSync } from 'react-dom'
import { DateTime } from '@/components/Formatters'
import { Markdown } from '@/components/Markdown'
import { useT } from '@/i18n'
import type { Notice } from '@/lib/api/types'
import { cx } from '@/lib/cn'

/** Height of the collapsed preview in rem: keep in step with `.gg-clamp` in app.css. */
const PREVIEW_REM = 10
/** Content up to a quarter taller than the preview shows in full: "show more" for one or two lines is a chore. */
const COLLAPSE_ABOVE_REM = PREVIEW_REM * 1.25

/** The guess before the content is measured (and in jsdom, which has no layout). */
function looksLong(content: string): boolean {
  return content.length > 280 || content.split('\n').length > 6
}

/**
 * Where the preview of `el` should end: the bottom of the last line of text that fits in `limit` px, so the cut
 * never runs through a line. `limit` itself when that would hide more than a quarter of the preview (a tall image
 * right after a line or two).
 */
function wholeLinesEnd(el: HTMLElement, limit: number): number {
  const top = el.getBoundingClientRect().top
  const range = document.createRange()
  const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT)
  let end = 0
  scan: for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    range.selectNodeContents(node)
    for (const line of range.getClientRects()) {
      if (line.top - top >= limit) break scan
      if (line.bottom - top <= limit) end = Math.max(end, line.bottom - top)
    }
  }
  return end > limit * 0.75 ? Math.ceil(end) : limit
}

interface Preview {
  /** Tall enough to collapse. */
  long: boolean
  /** Height of the collapsed preview in px, once measured. */
  height?: number
}

/**
 * Measures the rendered content and keeps the result current as the width or the content changes. A character
 * count cannot tell: 300 Chinese characters are four lines on a desktop and fifteen on a phone, and a preview that
 * cut nothing still faded its last lines and offered a button that did nothing (MISTAKES #336). Not judged while
 * the Markdown shows its loading skeleton.
 */
function usePreview(ref: RefObject<HTMLElement | null>, guess: boolean): Preview {
  const [preview, setPreview] = useState<Preview>({ long: guess })
  useLayoutEffect(() => {
    const el = ref.current
    if (!el || typeof ResizeObserver === 'undefined') return
    const measure = (sync: boolean) => {
      if (el.firstElementChild?.getAttribute('aria-busy') === 'true') return
      const height = el.offsetHeight
      if (!height) return
      const rem = Number.parseFloat(getComputedStyle(document.documentElement).fontSize) || 16
      const next: Preview =
        height > COLLAPSE_ABOVE_REM * rem
          ? { long: true, height: wholeLinesEnd(el, PREVIEW_REM * rem) }
          : { long: false }
      const update = () => setPreview((p) => (p.long === next.long && p.height === next.height ? p : next))
      // From the observer, commit before this frame paints: the fade and the button change with the content.
      if (sync) flushSync(update)
      else update()
    }
    measure(false)
    const observer = new ResizeObserver(() => measure(true))
    observer.observe(el)
    return () => observer.disconnect()
  }, [ref])
  return preview
}

/**
 * `priority`: this card's cover is the first thing on the page (its largest paint), so it loads eagerly and
 * ahead of the others. Every other cover is lazy.
 */
export function NoticeCard({ notice, priority = false }: { notice: Notice; priority?: boolean }) {
  const t = useT('content')
  const [expanded, setExpanded] = useState(false)
  // The preview's height animates only once the reader has toggled it, never because a measurement cut it.
  const [toggled, setToggled] = useState(false)
  const bodyId = useId()
  const contentRef = useRef<HTMLDivElement>(null)
  const { long, height } = usePreview(contentRef, looksLong(notice.content))
  const collapsed = long && !expanded
  const cover = /^https?:\/\//i.test(notice.img_url) ? notice.img_url : ''

  const toggle = () => {
    setToggled(true)
    setExpanded((v) => !v)
  }
  // Tabbing to a link the preview cuts off would put the focus somewhere unseen: open the notice instead.
  const revealFocused = (e: FocusEvent<HTMLDivElement>) => {
    if (e.target.matches(':focus-visible')) {
      setToggled(true)
      setExpanded(true)
    }
  }

  return (
    <article className="surface-card overflow-hidden" aria-labelledby={`${bodyId}-title`}>
      {cover ? (
        <img
          src={cover}
          alt=""
          width={1200}
          height={500}
          {...(priority
            ? { fetchPriority: 'high' as const }
            : { loading: 'lazy' as const, decoding: 'async' as const })}
          className="aspect-[12/5] w-full bg-fill-quaternary object-cover"
        />
      ) : null}
      <div className="flex flex-col gap-3 p-5 sm:p-6">
        <header className="flex flex-col gap-1.5">
          <h2 id={`${bodyId}-title`} className="text-title3 text-label">
            {notice.title}
          </h2>
          <div className="flex flex-wrap items-center gap-2 text-footnote text-label-secondary">
            <DateTime value={notice.created_at} format="date" />
            {notice.tags.map((tag) => (
              <Chip key={tag} size="sm" variant="soft">
                {tag}
              </Chip>
            ))}
          </div>
        </header>
        <div
          id={bodyId}
          className={cx(long && 'gg-clamp')}
          style={long && height ? ({ '--gg-clamp-h': `${height}px` } as CSSProperties) : undefined}
          data-expanded={(long && expanded) || undefined}
          data-animate={(long && toggled) || undefined}
          onFocus={collapsed ? revealFocused : undefined}
        >
          <div ref={contentRef}>
            <Markdown source={notice.content} size="subhead" />
          </div>
        </div>
        {long ? (
          // -ms-3 cancels the button's inline padding, so its label lines up with the text above.
          <Button
            size="sm"
            variant="ghost"
            className="-ms-3 self-start"
            aria-expanded={expanded}
            aria-controls={bodyId}
            onPress={toggle}
          >
            {expanded ? t('notices.collapse') : t('notices.expand')}
            <ChevronDown
              className={cx('size-4 motion-safe:transition-transform', expanded && 'rotate-180')}
              aria-hidden="true"
            />
          </Button>
        ) : null}
      </div>
    </article>
  )
}
