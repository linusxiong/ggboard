import { act, render, screen } from '@testing-library/react'
import { useState } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { OVERLAY_EXIT_MS, OverlayPresence } from './OverlayPresence'
import { useOverlayOpen } from './overlayOpen'

function Shown({ value }: { value: string | null }) {
  return (
    <OverlayPresence value={value}>
      {(shown, isOpen) => (
        <p>
          {shown} {isOpen ? 'open' : 'closing'} <Inner />
        </p>
      )}
    </OverlayPresence>
  )
}

function Inner() {
  return <span>{useOverlayOpen() ? 'inner-open' : 'inner-closing'}</span>
}

describe('<OverlayPresence/>', () => {
  afterEach(() => vi.useRealTimers())

  it('keeps the last value on screen, closing, until the exit has had time to play', () => {
    vi.useFakeTimers()
    const { rerender, container } = render(<Shown value="alpha" />)
    expect(container).toHaveTextContent('alpha open inner-open')

    rerender(<Shown value={null} />)
    expect(container).toHaveTextContent('alpha closing inner-closing')
    act(() => {
      vi.advanceTimersByTime(OVERLAY_EXIT_MS - 1)
    })
    expect(container).toHaveTextContent('alpha closing')
    act(() => {
      vi.advanceTimersByTime(1)
    })
    expect(container).toBeEmptyDOMElement()
  })

  it('opens again with the new value when one arrives while it is closing', () => {
    vi.useFakeTimers()
    const { rerender, container } = render(<Shown value="alpha" />)
    rerender(<Shown value={null} />)
    rerender(<Shown value="bravo" />)
    act(() => {
      vi.advanceTimersByTime(OVERLAY_EXIT_MS * 2)
    })
    expect(container).toHaveTextContent('bravo open inner-open')
  })

  it('mounts a fresh child when it opens again while closing, so no state carries over', () => {
    // A dialog that sets up its state from the value it opened with (ProfileTabs: rename, then duplicate).
    function Stateful({ value }: { value: string }) {
      const [first] = useState(value)
      return <p>{first}</p>
    }
    function Host({ value }: { value: string | null }) {
      return <OverlayPresence value={value}>{(shown) => <Stateful value={shown} />}</OverlayPresence>
    }
    vi.useFakeTimers()
    const { rerender, container } = render(<Host value="rename" />)
    rerender(<Host value={null} />)
    rerender(<Host value="duplicate" />)
    expect(container).toHaveTextContent('duplicate')

    // While it stays open, a new value updates the same child (the next row, the next queued confirmation).
    rerender(<Host value="another" />)
    expect(container).toHaveTextContent('duplicate')
  })

  it('renders nothing before a value, and useOverlayOpen is true outside it', () => {
    const { container } = render(<Shown value={null} />)
    expect(container).toBeEmptyDOMElement()
    render(<Inner />)
    expect(screen.getByText('inner-open')).toBeInTheDocument()
  })
})
