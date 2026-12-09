import { afterEach, describe, expect, it, vi } from 'vitest'
import { announce, LIVE_REGION_ID } from './announce'

describe('announce()', () => {
  afterEach(() => {
    document.getElementById(LIVE_REGION_ID)?.remove()
    vi.useRealTimers()
  })

  it('makes a repeat differ from the last message, so VoiceOver reads it again', () => {
    vi.useFakeTimers()
    const region = document.createElement('div')
    region.id = LIVE_REGION_ID
    document.body.append(region)
    announce('Copied')
    announce('Copied')
    announce('Copied')
    const texts = [...region.children].map((node) => node.textContent)
    // Alternates: each one differs from the one before it; the no-break space is not read aloud.
    expect(texts).toEqual(['Copied', 'Copied\u00A0', 'Copied'])
  })
})
