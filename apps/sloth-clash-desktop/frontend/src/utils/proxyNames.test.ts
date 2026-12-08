import { describe, expect, it } from 'vitest'

import { decodeSubscriptionAnnouncementDisplay } from './proxyNames'

// An announcement as a mikan panel sends it to Kabosu: its lines, a blank line
// between paragraphs and the spaces a line starts with, the first line's too.
const lines = '  тариф: 💻 Премиум\n\nосталось дней: 28\n    до 01.01.2027'

const base64 = (text: string) =>
  `base64:${btoa(String.fromCharCode(...new TextEncoder().encode(text)))}`

describe('decodeSubscriptionAnnouncementDisplay', () => {
  it('keeps the lines, the blank line and the indents', () => {
    expect(decodeSubscriptionAnnouncementDisplay(lines)).toBe(lines)
  })

  it('decodes a stored base64 announcement with its lines', () => {
    expect(decodeSubscriptionAnnouncementDisplay(base64(lines))).toBe(lines)
  })

  it('drops the blank lines around it and the spaces it ends with', () => {
    expect(decodeSubscriptionAnnouncementDisplay(`\n \n${lines}  \n\n`)).toBe(
      lines,
    )
  })

  it('keeps a one-line announcement as it was', () => {
    expect(decodeSubscriptionAnnouncementDisplay('Скидка 20% до пятницы')).toBe(
      'Скидка 20% до пятницы',
    )
    expect(decodeSubscriptionAnnouncementDisplay(base64('Скидка 20%'))).toBe(
      'Скидка 20%',
    )
  })

  it('shows nothing for an empty or blank announcement', () => {
    expect(decodeSubscriptionAnnouncementDisplay('')).toBe('')
    expect(decodeSubscriptionAnnouncementDisplay(' \n\t ')).toBe('')
  })
})
