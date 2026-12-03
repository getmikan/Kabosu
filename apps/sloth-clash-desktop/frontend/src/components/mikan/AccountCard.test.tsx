import { createInstance } from 'i18next'
import { renderToStaticMarkup } from 'react-dom/server'
import { I18nextProvider } from 'react-i18next'
import { beforeAll, describe, expect, it, vi } from 'vitest'

import type { mikanapi } from '../../api/models'
import ru from '../../locales/ru.json'

import { AccountCard } from './AccountCard'

const i18n = createInstance()
beforeAll(async () => {
  await i18n.init({
    lng: 'ru',
    resources: { ru: { translation: ru } },
    interpolation: { escapeValue: false },
  })
})

const DAY = 86_400_000
const GB = 1024 ** 3

function state(over: Record<string, unknown>): mikanapi.State {
  return {
    name: 'Ivan',
    brand: 'Mikan VPN',
    state: 'active',
    traffic: { up: 0, down: 0, left: -1 },
    devices: { binding: false, limit: 0, mode: 'bound', list: [], unbind: {} },
    reports: false,
    ...over,
  } as unknown as mikanapi.State
}

const render = (s: mikanapi.State) =>
  renderToStaticMarkup(
    <I18nextProvider i18n={i18n}>
      <AccountCard state={s} onOpenUrl={vi.fn()} />
    </I18nextProvider>,
  )

describe('AccountCard', () => {
  it('shows everything the panel sent', () => {
    const html = render(
      state({
        expires_at: new Date(Date.now() + 10 * DAY - 1000).toISOString(),
        resets_at: new Date(Date.now() + 5 * DAY).toISOString(),
        traffic: {
          up: 1 * GB,
          down: 9 * GB,
          limit: 40 * GB,
          extra: 2 * GB,
          left: 32 * GB,
        },
        plan: { id: 2, name: 'Месяц' },
        speed_limit: 50,
        balance: { amount: 15000, currency: 'RUB' },
        renew: { via: 'web', url: 'https://vpn.example.test/s/AbCd#shop' },
        support_url: 'https://t.me/mikan_support',
      }),
    )
    expect(html).toContain('Активна')
    expect(html).toContain('Осталось 10 дней')
    expect(html).toContain('10 GB из 40 GB')
    expect(html).toContain('value="25"')
    expect(html).toContain('Осталось 32 GB')
    expect(html).toContain('Пакеты: 2.0 GB')
    expect(html).toContain('Сброс ')
    expect(html).toContain('Месяц')
    expect(html).toContain('50 Мбит/с')
    expect(html).toMatch(/150,00\s₽/)
    expect(html).toContain('Продлить')
    expect(html).toContain('variant="tonal"')
    expect(html).toContain('Поддержка')
  })

  it('hides what the panel left out', () => {
    const html = render(state({ state: 'not-a-state' }))
    expect(html).toContain('Без ограничений')
    expect(html).toContain('Использовано 0 B')
    for (const absent of [
      'Срок',
      'Тариф',
      'Ограничение скорости',
      'Баланс',
      'Продлить',
      'Поддержка',
      'acState',
      'm3e-linear-progress-indicator',
    ])
      expect(html).not.toContain(absent)
  })

  it('urges renewal of an expired subscription with its renewal access', () => {
    const html = render(
      state({
        state: 'expired',
        expires_at: new Date(Date.now() - 2 * DAY).toISOString(),
        payment_access: {
          until: new Date(Date.now() + 3 * DAY).toISOString(),
          left: 100 * 1024 * 1024,
        },
        renew: { via: 'telegram', url: 'tg://resolve?domain=mikan_bot' },
        support_url: 'tg://resolve?domain=mikan_bot',
      }),
    )
    expect(html).toContain('Закончилась')
    expect(html).toContain('Доступ для продления открыт до ')
    expect(html).toContain('на страницы оплаты осталось 100 MB')
    expect(html).toContain('Продлить в Telegram')
    expect(html).toContain('variant="filled"')
    // The support link is where renew leads already.
    expect(html).not.toContain('Поддержка')
  })

  it.each([
    ['web', 'Продлить'],
    ['telegram', 'Продлить в Telegram'],
    ['support', 'Написать в поддержку'],
    ['barter', 'Продлить'],
  ])('labels renew via %s "%s"', (via, label) => {
    const html = render(
      state({ renew: { via, url: 'https://vpn.example.test/renew' } }),
    )
    expect(html).toContain(`>${label}<`)
  })

  it('writes a balance in hundredths of its currency, USDT too', () => {
    expect(
      render(state({ balance: { amount: 150000, currency: 'USDT' } })),
    ).toMatch(/1\s500,00 USDT/)
  })

  it('renders the panel strings as text', () => {
    const html = render(
      state({ plan: { id: 1, name: '<script>alert(1)</script>' } }),
    )
    expect(html).toContain('&lt;script&gt;')
    expect(html).not.toContain('<script>')
  })
})
