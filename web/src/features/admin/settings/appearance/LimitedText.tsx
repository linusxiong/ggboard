import { memo } from 'react'
import { useT } from '@/i18n'
import { announce } from '@/lib/announce'
import type { Locale } from '@/lib/api/types'
import { TextAreaInput, TextInput } from '../inputs/Controlled'

interface LimitedTextProps {
  name: string
  label: string
  value: string
  /** What `onChange` calls this text. */
  path: string
  onChange: (path: string, value: string) => void
  max: number
  /** Language of the text, for spelling and screen readers. */
  lang: Locale
  long?: boolean
  placeholder?: string
  error?: string
}

/** A text field with its character limit; the count shows once four fifths are used. */
export const LimitedText = memo(function LimitedText({
  path,
  value,
  onChange,
  max,
  long,
  ...common
}: LimitedTextProps) {
  const t = useT('admin-settings')
  const field = {
    ...common,
    value,
    maxLength: max,
    onChange: (next: string) => {
      if (next.length >= max && value.length < max) announce(t('appearance.content.limit', { max }))
      onChange(path, next)
    },
  }
  return (
    <div className="gg-limited">
      {long ? <TextAreaInput {...field} rows={3} /> : <TextInput {...field} />}
      {value.length >= max * 0.8 ? (
        <span className="gg-limited__count" aria-hidden="true">
          {value.length}/{max}
        </span>
      ) : null}
    </div>
  )
})
