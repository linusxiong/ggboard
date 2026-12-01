import { Languages } from '@/components/icons/inline'
import { NativeButton } from '@/components/native/NativeButton'
import { useT } from '@/i18n'
import { useUiStore } from '@/stores/ui'

/** Icon button that switches between the two bundled locales; its name says the target language. */
export function LocaleToggle({ className }: { className?: string }) {
  const t = useT('core')
  const locale = useUiStore((s) => s.locale)
  const setLocale = useUiStore((s) => s.setLocale)
  const next = locale === 'zh-CN' ? 'en' : 'zh-CN'
  return (
    <NativeButton
      variant="ghost"
      size="sm"
      iconOnly
      aria-label={`${t('locale.toggle')}: ${t(`locale.${next}`)}`}
      title={t('locale.toggle')}
      onClick={() => setLocale(next)}
      className={className}
    >
      <Languages className="size-4.5" aria-hidden="true" />
    </NativeButton>
  )
}
