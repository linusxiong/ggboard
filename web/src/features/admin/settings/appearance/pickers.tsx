/** Visual choices of the appearance group: accent colour, logo display, hero background. */
import { FieldError, Radio, RadioGroup } from '@heroui/react'
import { Check } from 'lucide-react'
import type { ReactNode } from 'react'
import { FieldHint, FieldLabel } from '@/components/form/parts'
import type { HeroEffect, LogoDisplay } from '@/lib/api/types'
import { cx } from '@/lib/cn'
import { DraftLogo, EffectArt } from './BrandPieces'

interface PickerProps {
  name: string
  label: ReactNode
  description?: ReactNode
  error?: string
  value: string
  onChange: (value: string) => void
  options: ReadonlyArray<{ value: string; label: string }>
}

const TILE = cx(
  'gg-tile flex w-full min-w-0 flex-col items-center ring-1 ring-transparent',
  'transition-[box-shadow,background-color] duration-200 ease-apple-out hover:bg-fill-quaternary',
  'group-data-selected:bg-selection group-data-selected:ring-2 group-data-selected:ring-tint',
  'data-focus-visible:ring-2 data-focus-visible:ring-tint',
)

function Tiles({
  name,
  label,
  description,
  error,
  value,
  onChange,
  options,
  kind,
  renderArt,
}: PickerProps & { kind: 'accent' | 'display' | 'effect'; renderArt: (value: string) => ReactNode }) {
  return (
    <RadioGroup
      name={name}
      id={name}
      value={value}
      onChange={onChange}
      orientation="horizontal"
      isInvalid={Boolean(error)}
      validationBehavior="aria"
      className="gg-tiles-box flex-col flex-nowrap gap-2"
    >
      <FieldLabel label={label} help={description} />
      <div className="gg-tiles" data-kind={kind}>
        {options.map((o) => (
          <Radio key={o.value} value={o.value} className="group min-w-0">
            <Radio.Content className={TILE}>
              {renderArt(o.value)}
              <span className="flex max-w-full items-center gap-1 text-caption text-label-secondary group-data-selected:font-semibold group-data-selected:text-label-blue-soft">
                {/* The check, not only the colour, marks the choice; accents carry theirs on the swatch. */}
                {kind !== 'accent' && o.value === value ? (
                  <Check className="size-3 shrink-0" aria-hidden="true" />
                ) : null}
                <span className="truncate">{o.label}</span>
              </span>
            </Radio.Content>
          </Radio>
        ))}
      </div>
      {error ? null : <FieldHint>{description}</FieldHint>}
      <FieldError>{error}</FieldError>
    </RadioGroup>
  )
}

export function AccentPicker(props: PickerProps) {
  return (
    <Tiles
      {...props}
      kind="accent"
      renderArt={(accent) => (
        <span className="gg-accent-dot" data-accent={accent} aria-hidden="true">
          {accent === props.value ? <Check className="size-4" /> : null}
        </span>
      )}
    />
  )
}

export function LogoDisplayPicker({
  src,
  siteName,
  ...props
}: PickerProps & { src: string; siteName: string }) {
  return (
    <Tiles
      {...props}
      kind="display"
      renderArt={(display) => (
        <span className="gg-tile__art" aria-hidden="true">
          <DraftLogo src={src} name={siteName} display={display as LogoDisplay} />
        </span>
      )}
    />
  )
}

export function HeroEffectPicker(props: PickerProps) {
  return (
    <Tiles
      {...props}
      kind="effect"
      renderArt={(effect) => (
        <span className="gg-tile__art text-tint" aria-hidden="true">
          <EffectArt effect={effect as HeroEffect} />
        </span>
      )}
    />
  )
}
