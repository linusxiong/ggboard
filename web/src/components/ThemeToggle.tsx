import { Moon, Sun } from '@/components/icons/inline'
import { NativeButton } from '@/components/native/NativeButton'
import { useT } from '@/i18n'
import { useResolvedTheme } from '@/lib/theme'
import { useUiStore } from '@/stores/ui'

const DARK_QUERY = '(prefers-color-scheme: dark)'

/**
 * Light / dark switch for the header. It shows the scheme on screen and switches to the other one; switching back to
 * what the system shows returns to following the system (`toggleTheme`), so it has two states, not three: a cycle
 * through system → light → dark made the first press do nothing visible whenever the system matched the next step.
 * The explicit system / light / dark choice lives in Profile → Account.
 *
 * Native button + HeroUI button CSS: it sits on every page, including the public ones, so it must not pull React Aria
 * into the first load.
 */
export function ThemeToggle({ className }: { className?: string }) {
  const t = useT('core')
  const shown = useResolvedTheme()
  const toggleTheme = useUiStore((s) => s.toggleTheme)
  const Icon = shown === 'dark' ? Moon : Sun
  const label = t(shown === 'dark' ? 'theme.toLight' : 'theme.toDark')
  return (
    <NativeButton
      iconOnly
      variant="ghost"
      size="sm"
      aria-label={label}
      title={label}
      onClick={() => toggleTheme(window.matchMedia?.(DARK_QUERY).matches ?? false)}
      className={className}
    >
      <Icon className="size-4.5" aria-hidden="true" />
    </NativeButton>
  )
}
