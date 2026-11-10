import { describe, expect, it } from 'vitest'

import { shouldRestoreFocus } from './dialogFocus'

// Minimal Element stand-ins: the function only uses isConnected and contains.
function el(children: object[] = [], connected = true): Element {
  return {
    isConnected: connected,
    contains: (x: unknown) => x === undefined || children.includes(x as object),
  } as unknown as Element
}

describe('shouldRestoreFocus', () => {
  const body = el()
  const inside = el()
  const dialog = el([inside])

  it('restores when focus is lost', () => {
    expect(shouldRestoreFocus(null, body, dialog)).toBe(true)
    expect(shouldRestoreFocus(body, body, dialog)).toBe(true)
    expect(shouldRestoreFocus(el([], false), body, null)).toBe(true)
  })

  it('restores when focus is still on the closing dialog', () => {
    expect(shouldRestoreFocus(dialog, body, dialog)).toBe(true)
    expect(shouldRestoreFocus(inside, body, dialog)).toBe(true)
  })

  it('leaves focus that already moved elsewhere', () => {
    const otherDialogButton = el()
    expect(shouldRestoreFocus(otherDialogButton, body, dialog)).toBe(false)
    expect(shouldRestoreFocus(otherDialogButton, body, null)).toBe(false)
  })
})
