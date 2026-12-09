/**
 * UI preferences: theme (system | light | dark), locale, sidebar collapsed. Persisted (`gg-ui`).
 * Side effects (applying `data-theme`, `lang`) live in `src/lib/theme.ts` / `src/i18n`.
 */
import { create } from 'zustand'
import type { Locale } from '@/lib/api/types'
import { persistStore } from './storage'

export type ThemePreference = 'system' | 'light' | 'dark'
export const LOCALES: readonly Locale[] = ['zh-CN', 'en']
export const DEFAULT_LOCALE: Locale = 'zh-CN'
export const UI_STORAGE_KEY = 'gg-ui'

export interface UiState {
  theme: ThemePreference
  locale: Locale
  sidebarCollapsed: boolean
  setTheme: (theme: ThemePreference) => void
  /**
   * The header toggle: switches to the opposite of the scheme on screen. When that is what the system already shows,
   * it returns to `system` instead of pinning it, so a later change of the system setting is followed again.
   */
  toggleTheme: (systemDark: boolean) => void
  setLocale: (locale: Locale) => void
  toggleSidebar: () => void
  setSidebarCollapsed: (collapsed: boolean) => void
}

export function isLocale(value: unknown): value is Locale {
  return typeof value === 'string' && (LOCALES as readonly string[]).includes(value)
}

const THEMES: readonly string[] = ['system', 'light', 'dark'] satisfies ThemePreference[]

export const useUiStore = create<UiState>()((set) => ({
  theme: 'system',
  locale: DEFAULT_LOCALE,
  sidebarCollapsed: false,
  setTheme: (theme) => set({ theme }),
  toggleTheme: (systemDark) =>
    set((s) => {
      const system = systemDark ? 'dark' : 'light'
      const target = (s.theme === 'system' ? system : s.theme) === 'dark' ? 'light' : 'dark'
      return { theme: target === system ? 'system' : target }
    }),
  setLocale: (locale) => set({ locale: isLocale(locale) ? locale : DEFAULT_LOCALE }),
  toggleSidebar: () => set((s) => ({ sidebarCollapsed: !s.sidebarCollapsed })),
  setSidebarCollapsed: (sidebarCollapsed) => set({ sidebarCollapsed }),
}))

/** Re-reads the persisted preferences (another tab wrote them; tests). */
export const rehydrateUi = persistStore(useUiStore, {
  key: UI_STORAGE_KEY,
  pick: (s) => ({ theme: s.theme, locale: s.locale, sidebarCollapsed: s.sidebarCollapsed }),
  merge: (persisted) => {
    const p = (persisted ?? {}) as Partial<UiState>
    return {
      ...(typeof p.theme === 'string' && THEMES.includes(p.theme) ? { theme: p.theme } : {}),
      ...(isLocale(p.locale) ? { locale: p.locale } : {}),
      ...(typeof p.sidebarCollapsed === 'boolean' ? { sidebarCollapsed: p.sidebarCollapsed } : {}),
    }
  },
})
