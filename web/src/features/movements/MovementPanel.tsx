import { createContext, useCallback, useContext, useMemo, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { MovementForm } from './MovementForm'
import type { MovementType } from './api'
import { CloseIcon } from '../../components/Icons'
import { useDialog } from '../../lib/useDialog'
import { useToast } from '../../lib/useToast'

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
        <div className="toast" role="status">
          <span>{toast.text}</span>
          <button type="button" className="icon-btn icon-btn--small" aria-label={t('common.close')} onClick={toast.hide}>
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
      <div className="scrim" onClick={onClose} aria-hidden="true" />
      <aside ref={panel} className="panel" role="dialog" aria-modal="true" aria-labelledby="movement-panel-title">
        <div className="panel__head">
          <h2 id="movement-panel-title">{t('movements.form.title')}</h2>
          <button type="button" className="icon-btn" aria-label={t('common.close')} onClick={onClose}>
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
