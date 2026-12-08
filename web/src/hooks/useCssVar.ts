import { useMemo } from 'react'
import { useResolvedTheme } from '@/lib/theme'

/** Reads a CSS custom property from `<html>`; re-reads when the resolved theme changes. */
export function useCssVar(name: string, fallback = ''): string {
  const theme = useResolvedTheme()
  return useMemo(() => readCssVar(name, fallback, theme), [name, fallback, theme])
}

// `_theme` is only there to key the memo above: the value differs per scheme.
function readCssVar(name: string, fallback: string, _theme: string): string {
  if (typeof document === 'undefined') return fallback
  return getComputedStyle(document.documentElement).getPropertyValue(name).trim() || fallback
}
