import { HelpTip } from '@/components/HelpTip'

/** Label of an editor made of several controls (`role="group"` + `aria-labelledby={id}`), with its ⓘ. */
export function GroupLabel({ id, label, help }: { id: string; label: string; help?: string }) {
  return (
    <span className="field-label-row">
      <span id={id} className="label">
        {label}
      </span>
      {help ? <HelpTip subject={label}>{help}</HelpTip> : null}
    </span>
  )
}

/** Message of a whole editor, below it. */
export function GroupError({ children }: { children?: string }) {
  return children ? (
    <p role="alert" className="field-error" data-visible="true">
      {children}
    </p>
  ) : null
}
