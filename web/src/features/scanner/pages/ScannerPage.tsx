import { useRef, useState, type KeyboardEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useCameraScanner, type CameraStatus } from '@/features/scanner/hooks/useCameraScanner'
import { useScanResolver, type ResolveState } from '@/features/scanner/hooks/useScanResolver'
import { useScanTarget, type ScanTarget } from '@/features/scanner/scanTarget'
import { errorMessage } from '@/lib/errors'
import { cx, ui } from '@/lib/ui'

// /scan: find a product by scanning it and go to it.
//
// Two ways in, which end in the same place (useScanResolver):
//   - The code field, focused when the page opens. A USB scanner types the
//     code and presses Enter, like a keyboard; a person can type it too.
//   - The camera, turned on with a button (the browser asks for permission
//     only then, not when the page opens).
// The logic lives in the hooks; this component only draws.
export function ScannerPage() {
  const { t } = useTranslation()
  const [target, setTarget] = useScanTarget()
  const { resolve, state } = useScanResolver(target)
  const [cameraOn, setCameraOn] = useState(false)
  const camera = useCameraScanner({ enabled: cameraOn, onCode: resolve })
  const [code, setCode] = useState('')
  const input = useRef<HTMLInputElement>(null)

  function onKeyDown(e: KeyboardEvent<HTMLInputElement>) {
    if (e.key !== 'Enter') return
    e.preventDefault()
    void resolve(code)
    setCode('')
  }

  const targets: ScanTarget[] = ['movement', 'product']

  return (
    <>
      <header className={ui.pageHeader}>
        <h1>{t('scanner.title')}</h1>
      </header>

      <div className={ui.stack}>
        <section className={cx(ui.card, 'grid gap-4')} aria-label={t('scanner.title')}>
          <div className={ui.field}>
            <label htmlFor="scan-code">{t('scanner.code')}</label>
            <input
              id="scan-code"
              ref={input}
              autoFocus
              autoComplete="off"
              autoCapitalize="off"
              spellCheck={false}
              value={code}
              onChange={(e) => setCode(e.target.value)}
              onKeyDown={onKeyDown}
              aria-describedby="scan-code-hint"
            />
            <p id="scan-code-hint" className={ui.fieldHint}>
              {t('scanner.codeHint')}
            </p>
          </div>

          <fieldset className={ui.segmented}>
            <legend className="mb-1 text-sm text-muted">{t('scanner.target')}</legend>
            {targets.map((option) => (
              <label key={option} className={ui.segmentedOption}>
                <input
                  type="radio"
                  name="scan-target"
                  value={option}
                  checked={target === option}
                  onChange={() => setTarget(option)}
                />
                <span>{t(`scanner.targets.${option}`)}</span>
              </label>
            ))}
          </fieldset>

          <ResolveMessage state={state} />
        </section>

        <section className={cx(ui.card, 'grid gap-3')} aria-label={t('scanner.camera')}>
          <div className="flex items-center justify-between gap-4 [&>h2]:m-0">
            <h2>{t('scanner.camera')}</h2>
            <button
              type="button"
              className={ui.button()}
              aria-pressed={cameraOn}
              onClick={() => {
                setCameraOn((on) => !on)
                input.current?.focus()
              }}
            >
              {cameraOn ? t('scanner.cameraOff') : t('scanner.cameraOn')}
            </button>
          </div>
          {/* The video is always in the DOM so the hook has where to put the
              stream; it is hidden while the camera is not showing. */}
          <video
            ref={camera.videoRef}
            className="max-h-[60vh] w-full rounded-md bg-media object-cover"
            hidden={camera.status !== 'scanning'}
            muted
            playsInline
            aria-label={t('scanner.preview')}
          />
          <CameraMessage status={camera.status} />
        </section>
      </div>
    </>
  )
}

function ResolveMessage({ state }: { state: ResolveState }) {
  const { t } = useTranslation()
  let text = ''
  let kind: '' | 'error' | 'warning' = ''
  switch (state.status) {
    case 'looking':
      text = t('scanner.looking', { code: state.text })
      break
    case 'not_found':
      text = t('scanner.notFound', { code: state.text })
      kind = 'error'
      break
    case 'foreign':
      text = t('scanner.foreign')
      kind = 'warning'
      break
    case 'error':
      text = errorMessage(state.error)
      kind = 'error'
      break
  }
  // aria-live: a screen reader announces the message when it changes.
  return (
    <p className={kind ? ui.notice(kind) : 'empty:hidden'} role="status" aria-live="polite">
      {text}
    </p>
  )
}

function CameraMessage({ status }: { status: CameraStatus }) {
  const { t } = useTranslation()
  if (status === 'scanning') return <p className={ui.fieldHint}>{t('scanner.cameraHint')}</p>
  const kind = status === 'off' || status === 'starting' ? ui.fieldHint : ui.notice('warning')
  return (
    <p className={kind} role="status">
      {t(`scanner.cameraStatus.${status}`)}
    </p>
  )
}
