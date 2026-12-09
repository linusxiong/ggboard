/**
 * Native `<input>` field with HeroUI v3's TextField markup and CSS (`.textfield`, `.label`,
 * `.input`, `.description`, `.field-error`) but no React Aria JS.
 *
 * Used on the public pages (landing / login / register / forgot) to keep their first-load JS
 * under the 120 KB budget (AGENTS.md §6). Authenticated pages use the full HeroUI components
 * through `@/components/form` instead.
 */
import 'heroui-css:textfield'
import 'heroui-css:label'
import 'heroui-css:input'
import 'heroui-css:description'
import 'heroui-css:field-error'
import { type InputHTMLAttributes, type ReactNode, useId } from 'react'
import { cx } from '@/lib/cn'

export interface NativeFieldProps extends Omit<InputHTMLAttributes<HTMLInputElement>, 'children'> {
  name: string
  label: ReactNode
  description?: ReactNode
  /** Error message; marks the field invalid (`aria-invalid`) and announces it. */
  error?: string | undefined
  /** Rendered to the right of the input (e.g. "send code" button). */
  end?: ReactNode
  /** `code`: centred monospace (backup codes); `otp`: the same, large and spaced out (6-digit codes). */
  variant?: 'text' | 'code' | 'otp'
  className?: string
}

const INPUT_VARIANT = {
  text: '',
  code: 'text-center font-mono',
  otp: 'text-center font-mono text-title3 tracking-[0.4em]',
} as const

export function NativeField({
  name,
  label,
  description,
  error,
  end,
  required,
  variant = 'text',
  className,
  id,
  'aria-describedby': describedByProp,
  ...input
}: NativeFieldProps) {
  const auto = useId()
  const inputId = id ?? `${name}-${auto}`
  const descId = `${inputId}-desc`
  const errId = `${inputId}-err`
  const invalid = Boolean(error)
  // The caller's description (page context for an autofocused field) comes first, then the field's own hint or error.
  const describedBy =
    cx(describedByProp, description && !invalid ? descId : undefined, invalid ? errId : undefined) ||
    undefined

  const control = (
    <input
      {...input}
      id={inputId}
      name={name}
      required={required}
      // Always present: Firefox and Safari report an empty `required` field as invalid until it says otherwise.
      aria-invalid={invalid}
      aria-describedby={describedBy}
      data-slot="input"
      data-invalid={invalid || undefined}
      className={cx('input input--full-width min-w-0', INPUT_VARIANT[variant], end ? 'flex-1' : undefined)}
    />
  )

  return (
    <div
      className={cx('textfield textfield--full-width', className)}
      data-invalid={invalid || undefined}
      data-required={required || undefined}
    >
      <label htmlFor={inputId} className="label">
        {label}
      </label>
      {end ? (
        <div className="flex items-stretch gap-2">
          {control}
          {end}
        </div>
      ) : (
        control
      )}
      {description && !invalid ? (
        <p id={descId} data-slot="description" className="description px-1">
          {description}
        </p>
      ) : null}
      <p id={errId} className="field-error" data-visible={invalid || undefined} aria-live="polite">
        {error}
      </p>
    </div>
  )
}
