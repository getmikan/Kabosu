import { createInstance } from 'i18next'
import { renderToStaticMarkup } from 'react-dom/server'
import { I18nextProvider } from 'react-i18next'
import { beforeAll, describe, expect, it } from 'vitest'

import en from '../locales/en.json'
import ru from '../locales/ru.json'
import type { ConnectionsOverview } from '../types/app'

import { ConnectionsPage } from './Connections'

const i18n = createInstance()
beforeAll(async () => {
  await i18n.init({
    lng: 'en',
    resources: { en: { translation: en }, ru: { translation: ru } },
    interpolation: { escapeValue: false },
  })
})

type Row = NonNullable<ConnectionsOverview['connections']>[number]

function connection(id: string, process: string, host: string): Row {
  return {
    id,
    upload: 10,
    download: 20,
    chains: ['DIRECT'],
    rule: 'Match',
    metadata: { host, process, network: 'tcp', destinationPort: '443' },
  } as Row
}

const rows = [
  connection('c1', 'discord.exe', 'discord.com'),
  connection('c2', 'discord.exe', 'gateway.discord.gg'),
  connection('c3', 'chrome.exe', 'example.com'),
]

function render(search: string, filtered: Row[], lng = 'en') {
  void i18n.changeLanguage(lng)
  return renderToStaticMarkup(
    <I18nextProvider i18n={i18n}>
      <ConnectionsPage
        overview={{ connections: rows } as ConnectionsOverview}
        filtered={filtered}
        busy={false}
        search={search}
        onSearchChange={() => {}}
        onRefresh={() => {}}
        onCloseAll={() => {}}
        onClose={() => {}}
        proxyGroups={[]}
      />
    </I18nextProvider>,
  )
}

const count = (html: string, needle: string) => html.split(needle).length - 1

describe('ConnectionsPage close actions', () => {
  it('gives every connection its own close button', () => {
    const html = render('', rows)
    expect(count(html, 'aria-label="Close connection"')).toBe(rows.length)
  })

  it('offers "close shown" only while a search narrows the list', () => {
    // No search: it would duplicate "Close all".
    expect(render('', rows)).not.toContain('Close shown')
    // A search that matches everything: same thing.
    expect(render('e', rows)).not.toContain('Close shown')
    const narrowed = rows.slice(0, 2)
    expect(render('discord', narrowed)).toContain('Close shown (2)')
    // Nothing matches: nothing to close.
    expect(render('nothing', [])).not.toContain('Close shown')
  })

  it('keeps "Close all" usable while the search shows nothing', () => {
    const html = render('nothing', [])
    const closeAll =
      html.match(/<m3e-button[^>]*>(?:(?!<\/m3e-button>).)*Close all/s)?.[0] ??
      ''
    expect(closeAll).not.toBe('')
    expect(closeAll).not.toContain('disabled')
  })

  it('has Russian strings for both actions', () => {
    const html = render('discord', rows.slice(0, 2), 'ru')
    expect(html).toContain('Закрыть найденные (2)')
    expect(html).toContain('aria-label="Закрыть соединение"')
  })
})
