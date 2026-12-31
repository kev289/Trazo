// Small pieces for the states of a screen: loading and error.
import { useTranslation } from 'react-i18next'
import { errorMessage } from '../lib/errors'

type WithScreen = { fullScreen?: boolean }

export function Loading({ text, fullScreen }: { text?: string } & WithScreen) {
  const { t } = useTranslation()
  return (
    <div className={fullScreen ? 'state state--fullscreen' : 'state'} role="status">
      <span className="spinner" aria-hidden="true" />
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
    <div className={fullScreen ? 'state state--fullscreen' : 'state'} role="alert">
      <p>{errorMessage(error)}</p>
      <button type="button" className="btn" onClick={onRetry}>
        {t('common.retry')}
      </button>
    </div>
  )
}
