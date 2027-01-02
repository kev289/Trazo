import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { ui } from '@/lib/ui'

// LinkReveal shows a secret link that is given only once (an invitation),
// with a button to copy it.
export function LinkReveal({ message, link }: { message: string; link: string }) {
  const { t } = useTranslation()
  const [copied, setCopied] = useState(false)

  async function copy() {
    try {
      await navigator.clipboard.writeText(link)
      setCopied(true)
    } catch {
      setCopied(false)
    }
  }

  return (
    <div className={ui.notice('ok')} role="status">
      <p className="mt-0">{message}</p>
      <p className="break-all font-mono text-sm">{link}</p>
      <button type="button" className={ui.button('default', 'small')} onClick={copy}>
        {copied ? t('common.copied') : t('common.copyLink')}
      </button>
    </div>
  )
}
