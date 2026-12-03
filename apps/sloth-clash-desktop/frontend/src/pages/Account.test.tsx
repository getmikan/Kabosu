import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { createInstance } from 'i18next'
import type { ReactNode } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { I18nextProvider } from 'react-i18next'
import { beforeAll, describe, expect, it, vi } from 'vitest'

import type { main } from '../api/models'
import { mikanAccountKey } from '../hooks/queries/useMikanAccount'
import ru from '../locales/ru.json'

import { AccountPage, AccountView } from './Account'

const i18n = createInstance()
beforeAll(async () => {
  await i18n.init({
    lng: 'ru',
    resources: { ru: { translation: ru } },
    interpolation: { escapeValue: false },
  })
})

function account(over: Record<string, unknown> = {}): main.MikanAccount {
  return {
    profileId: 'p1',
    mikan: true,
    available: true,
    fetchedAt: Math.floor(Date.now() / 1000) - 120,
    state: {
      name: '<b>Ivan</b>',
      brand: 'Mikan VPN',
      state: 'active',
      traffic: { up: 0, down: 0, left: -1 },
      devices: {
        binding: true,
        limit: 2,
        mode: 'bound',
        list: [],
        unbind: { limit: 0, days: 1, left: -1, return_hours: 0 },
      },
      reports: true,
    },
    ...over,
  } as unknown as main.MikanAccount
}

const withI18n = (node: ReactNode) =>
  renderToStaticMarkup(<I18nextProvider i18n={i18n}>{node}</I18nextProvider>)

const view = (acc: main.MikanAccount | null) =>
  withI18n(
    <AccountView
      account={acc}
      busy={false}
      onRefresh={vi.fn()}
      onOpenUrl={vi.fn()}
      onUnbind={vi.fn()}
    />,
  )

describe('AccountView', () => {
  it('heads the screen with the brand and the subscriber, then the account and devices', () => {
    const html = view(account())
    expect(html).toContain('Mikan VPN')
    expect(html).toContain('&lt;b&gt;Ivan&lt;/b&gt;')
    expect(html).toContain('Обновлено 2 минуты назад')
    expect(html).toContain('Обновить')
    expect(html).toContain('Подписка')
    expect(html).toContain('Устройства')
    expect(html).not.toContain('role="status"')
  })

  it('leaves the devices out while the panel binds none', () => {
    const acc = account()
    acc.state!.devices.binding = false
    expect(view(acc)).not.toContain('Устройства')
  })

  it('says plainly why the last read failed and keeps the last account', () => {
    const html = view(account({ error: 'too_many_requests', retryAfter: 45 }))
    expect(html).toContain('role="status"')
    expect(html).toContain(
      'Слишком много запросов. Попробуйте через 45 секунд.',
    )
    expect(html).toContain('Mikan VPN')
  })

  it('shows a skeleton until the first answer', () => {
    const html = view(null)
    expect(html).toContain('Аккаунт')
    expect(html).toContain('aria-busy="true"')
    expect(html).toContain('m3e-skeleton')
  })
})

describe('AccountPage', () => {
  it('reads the shared account query and offers a problem report', () => {
    const qc = new QueryClient()
    qc.setQueryData(mikanAccountKey('p1', '7:1'), account())
    const html = renderToStaticMarkup(
      <QueryClientProvider client={qc}>
        <I18nextProvider i18n={i18n}>
          <AccountPage profileId="p1" revision="7:1" onOpenUrl={vi.fn()} />
        </I18nextProvider>
      </QueryClientProvider>,
    )
    expect(html).toContain('Mikan VPN')
    expect(html).toContain('Сообщить о проблеме')
  })

  it('offers no problem report while the panel takes none', () => {
    const qc = new QueryClient()
    const acc = account()
    acc.state!.reports = false
    qc.setQueryData(mikanAccountKey('p1', '7:1'), acc)
    const html = renderToStaticMarkup(
      <QueryClientProvider client={qc}>
        <I18nextProvider i18n={i18n}>
          <AccountPage profileId="p1" revision="7:1" onOpenUrl={vi.fn()} />
        </I18nextProvider>
      </QueryClientProvider>,
    )
    expect(html).not.toContain('Сообщить о проблеме')
  })
})
