import { createInstance } from 'i18next'
import type { ReactElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { I18nextProvider } from 'react-i18next'
import { beforeAll, describe, expect, it } from 'vitest'

import en from '../locales/en.json'
import homeCss from '../styles/home.css?raw'

import { SubscriptionAnnouncement } from './Home'

const i18n = createInstance()
beforeAll(async () => {
  await i18n.init({
    lng: 'en',
    resources: { en: { translation: en } },
    interpolation: { escapeValue: false },
  })
})

const noop = () => {}

// An announcement as a mikan panel sends it to Kabosu: up to five lines, a
// blank line between paragraphs and the spaces a line starts with.
const lines =
  '  тариф: 💻 Премиум\n\nосталось дней: 28\n    до 01.01.2027\nпродлить: /start'

const render = (node: ReactElement) =>
  renderToStaticMarkup(<I18nextProvider i18n={i18n}>{node}</I18nextProvider>)

const shownText = (html: string) =>
  /<p class="homeAnnouncementText[^"]*">([^<]*)<\/p>/.exec(html)?.[1]

describe('subscription announcement on Home', () => {
  it('shows the lines, the blank line and the indents as the panel sent them', () => {
    const html = render(<SubscriptionAnnouncement text={lines} onOpen={noop} />)
    expect(shownText(html)).toBe(lines)
  })

  it('keeps a one-line announcement and its link', () => {
    const html = render(
      <SubscriptionAnnouncement
        text="Скидка 20% до пятницы"
        url="https://t.me/support"
        onOpen={noop}
      />,
    )
    expect(shownText(html)).toBe('Скидка 20% до пятницы')
    expect(html).toContain('>Help<')
  })

  it('shows nothing for a blank announcement', () => {
    expect(
      render(<SubscriptionAnnouncement text={' \n '} onOpen={noop} />),
    ).toBe('')
  })

  it('fits five lines before it scrolls, breaks and indents kept', () => {
    const rule = /\.homeAnnouncementText\s*\{([^}]*)\}/.exec(homeCss)?.[1] ?? ''
    const px = (prop: string) =>
      Number(new RegExp(`${prop}:\\s*(\\d+)px`).exec(rule)?.[1])
    expect(rule).toMatch(/white-space:\s*pre-wrap/)
    expect(px('max-height')).toBeGreaterThanOrEqual(5 * px('line-height'))
  })
})
