import { lazy, Suspense } from 'react'
import { useConfirmStore } from './confirm'
import { OverlayPresence } from './OverlayPresence'

const ConfirmDialog = lazy(() => import('./ConfirmDialog'))

/** Renders pending `confirm()` requests. Mount once per layout. The answered one stays while its dialog closes. */
export function ConfirmHost() {
  const current = useConfirmStore((s) => s.current)
  const settle = useConfirmStore((s) => s.settle)
  return (
    <OverlayPresence value={current}>
      {(request, isOpen) => (
        <Suspense fallback={null}>
          <ConfirmDialog
            key={request.id}
            isOpen={isOpen}
            onOpenChange={(open) => {
              if (!open) settle(request.id, false)
            }}
            title={request.title}
            description={request.description}
            confirmLabel={request.confirmLabel}
            cancelLabel={request.cancelLabel}
            tone={request.tone ?? 'primary'}
            onConfirm={() => settle(request.id, true)}
          />
        </Suspense>
      )}
    </OverlayPresence>
  )
}
