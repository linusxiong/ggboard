import { useCallback, useLayoutEffect, useRef } from 'react'

/**
 * `callback` behind a function that never changes, for event handlers of memoized children: they always reach the
 * latest closure and do not render only because it is a new one. Not for calls during render.
 */
export function useStableCallback<A extends unknown[]>(callback: (...args: A) => void): (...args: A) => void {
  const latest = useRef(callback)
  useLayoutEffect(() => {
    latest.current = callback
  })
  return useCallback((...args: A) => latest.current(...args), [])
}
