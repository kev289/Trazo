import { createContext, useCallback, useContext, useMemo, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { MovementForm } from './MovementForm'
import type { MovementType } from '@/features/movements/api'
import { CloseIcon } from '@/components/ui/Icons'
import { useDialog } from '@/hooks/useDialog'
import { useToast } from '@/hooks/useToast'
import { ui } from '@/lib/ui'

// The movement side panel.
//
// Any screen calls useMovementPanel().open() to record a movement without
// leaving the page: the panel slides in from the right with the same form as
// always (same POST, same idempotency key), and when the movement is saved
// it closes and a short notice confirms it.
//
//   const panel = useMovementPanel()
//   <button onClick={() => panel.open({ productId, type: 'in' })}>…</button>

export type MovementRequest = { productId?: string; type?: MovementType }

type PanelApi = {
  open: (request?: MovementRequest) => void
  close: () => void
  isOpen: boolean
}

// The panel slides in from the right; on a phone it takes the whole width.
const panelClass =
  'fixed inset-y-0 right-0 z-41 flex w-[min(520px,100vw)] animate-panel-in flex-col overflow-y-auto overscroll-contain bg-bg px-8 pb-8 pt-7 shadow-panel max-md:px-5 max-md:pt-5'
// The "saved" notice floats at the bottom center; on a phone, above the dock and
// the live sign.
const toastClass =
  'fixed bottom-6 left-1/2 z-50 flex w-[min(560px,calc(100vw-2rem))] -translate-x-1/2 animate-fade-in items-center justify-between gap-3 rounded-lg border border-line bg-surface px-4 py-3 shadow-float max-md:bottom-[calc(128px+env(safe-area-inset-bottom,0px))]'

const PanelContext = createContext<PanelApi | null>(null)

export function useMovementPanel() {
  const panel = useContext(PanelContext)
  if (!panel) throw new Error('useMovementPanel needs a <MovementPanelProvider> above it')
  return panel
}

export function MovementPanelProvider({ children }: { children: ReactNode }) {
  const [request, setRequest] = useState<MovementRequest | null>(null)
  // Goes up on every open, so the form always starts clean.
  const [round, setRound] = useState(0)
  const toast = useToast()
  const { t } = useTranslation()

  const open = useCallback((next: MovementRequest = {}) => {
    setRequest(next)
    setRound((r) => r + 1)
  }, [])
  const close = useCallback(() => setRequest(null), [])

  const api = useMemo(() => ({ open, close, isOpen: request !== null }), [open, close, request])

  return (
    <PanelContext.Provider value={api}>
      {children}
      {request && (
        <MovementPanel
          key={round}
          request={request}
          onClose={close}
          onSaved={(text) => {
            close()
            toast.show(text)
          }}
        />
      )}
      {toast.text && (
        <div className={toastClass} role="status">
          <span>{toast.text}</span>
          <button type="button" className={ui.iconButtonSmall} aria-label={t('common.close')} onClick={toast.hide}>
            <CloseIcon />
          </button>
        </div>
      )}
    </PanelContext.Provider>
  )
}

function MovementPanel({
  request,
  onClose,
  onSaved,
}: {
  request: MovementRequest
  onClose: () => void
  onSaved: (text: string) => void
}) {
  const { t } = useTranslation()
  const panel = useDialog<HTMLElement>(onClose)

  return (
    <>
      <div className="fixed inset-0 z-40 animate-fade-in bg-scrim" onClick={onClose} aria-hidden="true" />
      <aside ref={panel} className={panelClass} role="dialog" aria-modal="true" aria-labelledby="movement-panel-title">
        <div className="mb-6 flex items-start justify-between gap-3 [&>h2]:m-0 [&>h2]:text-xl">
          <h2 id="movement-panel-title">{t('movements.form.title')}</h2>
          <button type="button" className={ui.iconButton} aria-label={t('common.close')} onClick={onClose}>
            <CloseIcon />
          </button>
        </div>
        <MovementForm
          variant="panel"
          initialProductId={request.productId}
          initialType={request.type}
          onSaved={onSaved}
        />
      </aside>
    </>
  )
}
