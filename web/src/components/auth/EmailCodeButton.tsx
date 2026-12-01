import { useState } from 'react'
import { NativeButton } from '@/components/native/NativeButton'
import { useCooldown } from '@/hooks/useCooldown'
import { useT } from '@/i18n'
import { announce } from '@/lib/announce'
import { EMAIL_CODE_COOLDOWN, sendEmailCode } from '@/lib/api/passport'
import { errorMessage } from '@/lib/errors'
import { toast } from '@/lib/toast'

export type EmailCodeResult = { ok: true; email: string } | { ok: false; message: string }

interface EmailCodeButtonProps {
  /** Purpose namespace for the cooldown (register / forgot). */
  purpose: string
  /** Returns the email to send to, or `undefined` if invalid (the caller shows the field error). */
  getEmail: () => string | undefined
  /** Captcha token when captcha is enabled (single use). */
  captcha?: string | null
  /** Called after a send attempt so the caller can reset the captcha. */
  onSent?: () => void
  /** Outcome, for an inline success / error line under the code field. */
  onResult?: (result: EmailCodeResult) => void
}

/** "Send code" with a 60s cooldown (matches the backend's per-email limit). */
export function EmailCodeButton({ purpose, getEmail, captcha, onSent, onResult }: EmailCodeButtonProps) {
  const t = useT('auth')
  const { remaining, start } = useCooldown(`${purpose}-code`, EMAIL_CODE_COOLDOWN)
  const [pending, setPending] = useState(false)

  const send = async () => {
    const email = getEmail()
    if (!email) return
    setPending(true)
    try {
      await sendEmailCode({ email, ...(captcha ? { captcha } : {}) })
      start()
      if (onResult) {
        onResult({ ok: true, email })
        // The caller shows the result as a line under the field, which is not read out by itself.
        announce(t('code.sent'))
      } else toast.success(t('code.sent'))
    } catch (error) {
      const message = errorMessage(error)
      if (onResult) onResult({ ok: false, message })
      else toast.error(message)
    } finally {
      setPending(false)
      onSent?.()
    }
  }

  return (
    <NativeButton
      variant="secondary"
      className="h-auto min-w-30 shrink-0"
      // Not `disabled`: the button has focus when the cooldown starts and must keep it.
      aria-disabled={remaining > 0}
      pending={pending}
      onClick={() => void send()}
    >
      <span className="whitespace-nowrap tabular-nums">
        {remaining > 0 ? t('code.resend', { seconds: remaining }) : t('code.send')}
      </span>
    </NativeButton>
  )
}
