import { describe, expect, it, vi } from 'vitest'
import { capturePointer } from './pointer'

describe('capturePointer', () => {
  it('captures a pressed pointer', () => {
    const el = document.createElement('div')
    const capture = vi.fn()
    el.setPointerCapture = capture
    expect(capturePointer(el, 7)).toBe(true)
    expect(capture).toHaveBeenCalledWith(7)
  })

  it('reports a pointer that is already gone instead of throwing', () => {
    const el = document.createElement('div')
    el.setPointerCapture = () => {
      throw new DOMException('No active pointer with the given id is found.', 'NotFoundError')
    }
    expect(capturePointer(el, 7)).toBe(false)
  })
})
