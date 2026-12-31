// Small pieces for the states of a screen: loading and error.
import { useTranslation } from 'react-i18next'
import { errorMessage } from '../lib/errors'
import { ui } from '../lib/ui'

type WithScreen = { fullScreen?: boolean }

export function Loading({ text, fullScreen }: { text?: string } & WithScreen) {
  const { t } = useTranslation()
  return (
    <div className={fullScreen ? ui.stateFullscreen : ui.state} role="status">
      <span className={ui.spinner} aria-hidden="true" />
      {text ?? t('common.loading')}
    </div>
  )
}

export function ErrorWithRetry({
  error,
  onRetry,
  fullScreen,
}: { error: Error; onRetry: () => void } & WithScreen) {
  const { t } = useTranslation()
  return (
    <div className={fullScreen ? ui.stateFullscreen : ui.state} role="alert">
      <p>{errorMessage(error)}</p>
      <button type="button" className={ui.button()} onClick={onRetry}>
        {t('common.retry')}
      </button>
    </div>
  )
}
