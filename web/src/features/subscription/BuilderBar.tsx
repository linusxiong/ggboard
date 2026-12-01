import { Button } from '@heroui/react'
import type { ReactNode } from 'react'
import { FormError } from '@/components/FormError'

interface BuilderBarProps {
  /** Save error; replaces the status line while it is shown. */
  formError?: string | undefined
  /** One-line status ("Unsaved changes", "All changes saved", …). */
  status: ReactNode
  /** Secondary action that is not about this draft (restore template defaults, clear everything). */
  extra?: ReactNode
  discardLabel: ReactNode
  canDiscard: boolean
  onDiscard: () => void
  saveLabel: ReactNode
  canSave: boolean
  saving: boolean
  onSave: () => void
}

/**
 * Save bar pinned to the bottom of an editor card (rule builder, node operations).
 *
 * One wrapping row: status, the secondary action, then Discard and Save. Nothing is squeezed: the status keeps at
 * least 10 rem, so the secondary action moves under it when both do not fit, and the button pair moves to its own
 * line (right-aligned). On phones the pair always takes a full line, the two buttons share it and stack when their
 * labels do not fit side by side (long English labels at 320 px). The bar sits on the tab bar (50 px + home
 * indicator) below `md`, and on the bottom of the viewport from `md`, where there is no tab bar.
 */
export function BuilderBar({
  formError,
  status,
  extra,
  discardLabel,
  canDiscard,
  onDiscard,
  saveLabel,
  canSave,
  saving,
  onSave,
}: BuilderBarProps) {
  return (
    <div className="glass glass-border-t sticky bottom-[calc(3.125rem+env(safe-area-inset-bottom))] z-20 -mx-6 -mb-6 flex flex-wrap items-center gap-x-3 gap-y-2 rounded-b-card px-4 py-3 sm:px-6 sm:py-4 md:bottom-0">
      <div className="min-w-40 flex-1">
        {formError ? (
          <FormError message={formError} />
        ) : (
          <p className="truncate text-footnote text-label-secondary" aria-live="polite">
            {status}
          </p>
        )}
      </div>
      {extra ? <div className="ms-auto">{extra}</div> : null}
      <div className="ms-auto flex flex-wrap gap-2 max-sm:basis-full sm:flex-nowrap">
        <Button
          size="sm"
          variant="secondary"
          className="max-sm:flex-auto"
          isDisabled={!canDiscard}
          onPress={onDiscard}
        >
          {discardLabel}
        </Button>
        <Button
          size="sm"
          className="max-sm:flex-auto"
          isDisabled={!canSave}
          isPending={saving}
          onPress={onSave}
        >
          {saveLabel}
        </Button>
      </div>
    </div>
  )
}
