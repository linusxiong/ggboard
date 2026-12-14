import { Component, type ErrorInfo, type ReactNode } from 'react'
import { isChunkLoadError, isReloading, reloadOnce } from '@/lib/chunkReload'

interface Props {
  children: ReactNode
  /** Rendered when a descendant throws. */
  fallback?: (error: Error, reset: () => void) => ReactNode
}
interface State {
  error: Error | null
  /** A chunk failed to load and the page is reloading (lib/chunkReload.ts): render nothing meanwhile. */
  recovering: boolean
}

/**
 * Last-resort boundary around the whole app (route errors are handled by the router's
 * `errorComponent`). Plain text on purpose: dictionaries may be what failed.
 */
export class ErrorBoundary extends Component<Props, State> {
  override state: State = { error: null, recovering: false }

  static getDerivedStateFromError(error: Error): Partial<State> {
    return { error, recovering: isChunkLoadError(error) || isReloading() }
  }

  override componentDidCatch(error: Error, info: ErrorInfo) {
    if (import.meta.env.DEV) console.error(error, info.componentStack)
    if ((isChunkLoadError(error) || isReloading()) && !reloadOnce()) this.setState({ recovering: false })
  }

  reset = () => this.setState({ error: null, recovering: false })

  override render() {
    const { error, recovering } = this.state
    if (!error) return this.props.children
    if (recovering) return null
    if (this.props.fallback) return this.props.fallback(error, this.reset)
    return (
      <main className="flex min-h-dvh flex-col items-center justify-center gap-3 px-6 text-center">
        <h1 className="text-title2 text-label">出错了 · Something went wrong</h1>
        <p className="max-w-md text-subhead text-label-secondary">{error.message}</p>
        <button
          type="button"
          className="button button--primary button--md"
          onClick={() => window.location.reload()}
        >
          重新加载 · Reload
        </button>
      </main>
    )
  }
}
