import { type ReactNode, useEffect } from 'react'
import { TitleWithHelp } from '@/components/HelpTip'
import { cx } from '@/lib/cn'
import { useAppName } from '@/stores/site'

interface PageShellProps {
  title: string
  /** Short subtitle the user reads (counts, last update). Explanations go in `help`. */
  description?: ReactNode
  /** What the page is for / how it works, behind an ⓘ next to the title. */
  help?: ReactNode
  /** Right-aligned header actions (buttons, filters). */
  actions?: ReactNode
  children?: ReactNode
  className?: string
  /** Set `document.title` to "<title> · <site name>". Default true. */
  setDocumentTitle?: boolean
}

/**
 * Standard page frame for user/admin pages: Large Title (34/700) header, 15 px secondary subtitle,
 * optional actions, then content — 1120 px max width, 32 px between sections. Renders the page's
 * single `<h1>`. Group content inside with `<Section>` (`@/components/Section`).
 */
export function PageShell({
  title,
  description,
  help,
  actions,
  children,
  className,
  setDocumentTitle = true,
}: PageShellProps) {
  const appName = useAppName()
  useEffect(() => {
    if (setDocumentTitle) document.title = `${title} · ${appName}`
  }, [title, appName, setDocumentTitle])

  return (
    <div className={cx('mx-auto flex w-full max-w-page flex-col gap-8', className)}>
      <header className="flex flex-wrap items-end justify-between gap-x-6 gap-y-4">
        <div className="min-w-0 flex-1 basis-72">
          <TitleWithHelp help={help} subject={title}>
            <h1 className="text-large-title text-label">{title}</h1>
          </TitleWithHelp>
          {description ? (
            <p className="mt-1.5 max-w-3xl text-subhead text-label-secondary">{description}</p>
          ) : null}
        </div>
        {actions ? <div className="flex flex-wrap items-center gap-2">{actions}</div> : null}
      </header>
      {children}
    </div>
  )
}
