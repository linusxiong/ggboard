/**
 * Editor of an image setting (`logo`, `logo_dark`, `favicon`): drop a file, choose one, or paste a URL. An upload only
 * stores the file; its `/brand/…` path goes into the field and is saved with the rest of the form. The image is shown
 * on the light and the dark background, in the size the site uses.
 */
import { Button, Spinner } from '@heroui/react'
import { ImageUp, Trash2 } from 'lucide-react'
import { type DragEvent, memo, useEffect, useId, useRef, useState } from 'react'
import { useLocale, useT } from '@/i18n'
import { adminApi, isApiError } from '@/lib/api'
import { errorMessage } from '@/lib/errors'
import { formatBytes } from '@/lib/format'
import { cx } from '@/lib/cn'
import type { LogoDisplay } from '@/lib/api/types'
import { TextInput } from '../inputs/Controlled'
import { DraftLogo, DraftTab } from './BrandPieces'
import { GroupError, GroupLabel } from './GroupLabel'
import { IMAGE_ACCEPT, imageTypeOf, isImageInput, MAX_IMAGE_BYTES } from './model'

interface ImageFieldProps {
  /** The setting key. */
  name: string
  label: string
  description?: string
  value: string
  onChange: (value: string) => void
  error?: string
  /** The value is not saved yet. */
  unsaved: boolean
  /** The image the site uses while this one is not set (the logo), `''` = the built-in mark. */
  inherited: string
  siteName: string
  /** How the site shows it: beside the name, alone, or in a browser tab. */
  display: LogoDisplay | 'tab'
}

const isFileDrag = (e: DragEvent) => e.dataTransfer.types.includes('Files')

export const ImageField = memo(function ImageField({
  name,
  label,
  description,
  value,
  onChange,
  error,
  unsaved,
  inherited,
  siteName,
  display,
}: ImageFieldProps) {
  const t = useT('admin-settings')
  const locale = useLocale()
  const id = useId()
  const fileRef = useRef<HTMLInputElement>(null)
  const chooseRef = useRef<HTMLButtonElement>(null)
  const request = useRef<AbortController | null>(null)
  const [uploading, setUploading] = useState(false)
  const [problem, setProblem] = useState('')
  const [uploaded, setUploaded] = useState('')
  const [broken, setBroken] = useState('')
  const [over, setOver] = useState(false)
  const [left, setLeft] = useState(false)
  useEffect(() => () => request.current?.abort(), [])

  const src = isImageInput(value) ? value.trim() : ''
  // The image that failed, own or inherited, is not tried again; the message below is for the own one.
  const shown = [src, inherited].find((s) => s && s !== broken) ?? ''
  const failed = () => setBroken(shown)
  const change = (next: string) => {
    setProblem('')
    onChange(next)
  }

  const upload = async (file: File) => {
    const type = imageTypeOf(file)
    if (!type || file.size === 0) return setProblem(t('appearance.image.badType'))
    if (file.size > MAX_IMAGE_BYTES)
      return setProblem(
        t('appearance.image.tooLarge', {
          size: formatBytes(file.size, locale),
          max: formatBytes(MAX_IMAGE_BYTES, locale),
        }),
      )
    request.current?.abort()
    const controller = new AbortController()
    request.current = controller
    setProblem('')
    setUploading(true)
    try {
      const asset = await adminApi.uploadSiteAsset(file, type, controller.signal)
      setUploaded(asset.url)
      onChange(asset.url)
    } catch (e) {
      if (controller.signal.aborted) return
      setProblem((isApiError(e) && Object.values(e.errors)[0]?.[0]) || errorMessage(e))
    } finally {
      if (request.current === controller) setUploading(false)
    }
  }

  const status = uploading
    ? t('appearance.image.uploading')
    : value && value === uploaded && unsaved
      ? t('appearance.image.uploaded')
      : value
        ? ''
        : t(inherited ? 'appearance.image.sameAsLogo' : 'appearance.image.builtIn')
  const invalid = left && value.trim() !== '' && !src ? t('appearance.errors.image') : undefined

  return (
    <div role="group" aria-labelledby={`${id}-label`} className="flex min-w-0 flex-col gap-2">
      <GroupLabel id={`${id}-label`} label={label} help={description} />
      {/* Dropping is a shortcut for the button inside; the zone itself takes no focus. */}
      <div
        className="gg-dropzone"
        data-over={over || undefined}
        onDragOver={(e) => {
          if (!isFileDrag(e)) return
          e.preventDefault()
          e.dataTransfer.dropEffect = 'copy'
          setOver(true)
        }}
        onDragLeave={(e) => {
          if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setOver(false)
        }}
        onDrop={(e) => {
          setOver(false)
          const file = e.dataTransfer.files[0]
          if (!file) return
          e.preventDefault()
          void upload(file)
        }}
      >
        <div className="gg-swatches">
          {(['light', 'dark'] as const).map((scheme) => (
            <div
              key={scheme}
              role="img"
              aria-label={t(`appearance.image.on.${scheme}`)}
              className="gg-scheme gg-swatch"
              data-scheme={scheme}
            >
              {display === 'tab' ? (
                <DraftTab src={shown} name={siteName} onError={failed} />
              ) : (
                <DraftLogo src={shown} name={siteName} display={display} onError={failed} />
              )}
            </div>
          ))}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button
            ref={chooseRef}
            size="sm"
            variant="secondary"
            isDisabled={uploading}
            onPress={() => fileRef.current?.click()}
          >
            {uploading ? <Spinner size="sm" color="current" /> : <ImageUp className="size-4" aria-hidden />}
            {t(value ? 'appearance.image.replace' : 'appearance.image.choose')}
            <span className="sr-only">{label}</span>
          </Button>
          {value ? (
            <Button
              size="sm"
              variant="tertiary"
              isDisabled={uploading}
              onPress={() => {
                change('')
                // This button goes away with the image.
                chooseRef.current?.focus()
              }}
            >
              <Trash2 className="size-4" aria-hidden />
              {t('appearance.image.remove')}
              <span className="sr-only">{label}</span>
            </Button>
          ) : null}
          <span className="text-footnote text-label-secondary">{t('appearance.image.drop')}</span>
          <input
            ref={fileRef}
            type="file"
            accept={IMAGE_ACCEPT}
            hidden
            onChange={(e) => {
              const file = e.currentTarget.files?.[0]
              // Cleared, so choosing the same file again is a change.
              e.currentTarget.value = ''
              if (file) void upload(file)
            }}
          />
        </div>
        <div onBlur={() => setLeft(true)}>
          <TextInput
            name={name}
            label={t('appearance.image.url')}
            type="url"
            inputMode="url"
            value={value}
            onChange={change}
            error={error ?? invalid}
            placeholder="https://"
            monospace
          />
        </div>
        <p
          role="status"
          className={cx('text-footnote text-label-secondary', !status && !problem && 'sr-only')}
        >
          {problem ? '' : status}
        </p>
        <GroupError>{problem || (broken && src === broken ? t('appearance.image.broken') : '')}</GroupError>
      </div>
    </div>
  )
})
