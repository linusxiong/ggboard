import { act, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import ToastHost from '@/components/feedback/ToastHost'
import { loadNamespaces } from '@/i18n'
import { useUiStore } from '@/stores/ui'
import { documentNav } from './build'
import { toastStore } from './toast'
import { showUpdateNotice, UPDATE_TOAST_ID } from './updateNotice'

describe('new version notice', () => {
  // The toast renderer suspends until `core` is there; on a real page it is loaded at boot (main.tsx).
  beforeAll(() => Promise.all([loadNamespaces(['core'], 'zh-CN'), loadNamespaces(['core'], 'en')]))
  afterEach(() => {
    vi.useRealTimers()
    act(() => toastStore.clear())
  })

  it.each([
    ['zh-CN', '已有新版本', '刷新页面即可使用最新版本。', '刷新', '关闭通知'],
    ['en', 'A new version is available', 'Reload to use it.', 'Reload', 'Dismiss notification'],
  ] as const)(
    '%s: stays up, reloads on request, can be dismissed',
    async (locale, title, body, reload, dismiss) => {
      useUiStore.setState({ locale })
      const user = userEvent.setup({ advanceTimers: (ms) => vi.advanceTimersByTime(ms) })
      const reloadPage = vi.spyOn(documentNav, 'reload').mockImplementation(() => undefined)
      render(<ToastHost />)
      await act(() => showUpdateNotice())
      expect(await screen.findByText(title)).toBeInTheDocument()
      expect(screen.getByText(body)).toBeInTheDocument()
      expect(toastStore.getSnapshot()).toMatchObject([{ id: UPDATE_TOAST_ID, tone: 'info', timeout: 0 }])

      // Not auto-dismissed.
      vi.useFakeTimers({ shouldAdvanceTime: true })
      act(() => {
        vi.advanceTimersByTime(60_000)
      })
      expect(screen.getByText(title)).toBeInTheDocument()

      await user.click(screen.getByRole('button', { name: reload }))
      expect(reloadPage).toHaveBeenCalledOnce()

      // A second new build replaces the notice instead of stacking another one.
      await act(() => showUpdateNotice())
      expect(toastStore.getSnapshot()).toHaveLength(1)

      await user.click(screen.getByRole('button', { name: dismiss }))
      act(() => {
        vi.advanceTimersByTime(250)
      })
      expect(screen.queryByText(title)).not.toBeInTheDocument()
    },
  )
})
