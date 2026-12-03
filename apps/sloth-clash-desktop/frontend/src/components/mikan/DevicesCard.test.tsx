import { createInstance } from 'i18next'
import { renderToStaticMarkup } from 'react-dom/server'
import { I18nextProvider } from 'react-i18next'
import { beforeAll, describe, expect, it, vi } from 'vitest'

import type { main, mikanapi } from '../../api/models'
import ru from '../../locales/ru.json'

import { DevicesCard, UnbindConfirm } from './DevicesCard'

const i18n = createInstance()
beforeAll(async () => {
  await i18n.init({
    lng: 'ru',
    resources: { ru: { translation: ru } },
    interpolation: { escapeValue: false },
  })
})

const HOUR = 3_600_000

function device(over: Record<string, unknown>): mikanapi.Device {
  return {
    id: 41,
    name: '',
    os: 'Windows',
    os_version: '11',
    model: 'ThinkPad',
    app: 'kabosu://',
    shared: false,
    created_at: '2026-11-01T10:00:00Z',
    last_seen: new Date(Date.now() - 5 * 60_000).toISOString(),
    used: 2 * 1024 ** 3,
    ...over,
  } as unknown as mikanapi.Device
}

function devices(
  list: mikanapi.Device[],
  unbind: Record<string, unknown> = {},
  over: Record<string, unknown> = {},
): mikanapi.Devices {
  return {
    binding: true,
    limit: 3,
    mode: 'bound',
    list,
    unbind: { limit: 1, days: 1, left: 1, return_hours: 24, ...unbind },
    ...over,
  } as unknown as mikanapi.Devices
}

const onUnbind = vi.fn(async () => ({ ok: true }) as main.MikanActionResult)

const render = (d: mikanapi.Devices, hwidOff = false) =>
  renderToStaticMarkup(
    <I18nextProvider i18n={i18n}>
      <DevicesCard devices={d} hwidOff={hwidOff} onUnbind={onUnbind} />
    </I18nextProvider>,
  )

const disabledUnbinds = (html: string) =>
  (html.match(/<m3e-icon-button[^>]*disabled=""/g) ?? []).length

describe('DevicesCard', () => {
  it('lists the devices and marks this one', () => {
    const html = render(
      devices([
        device({ this: true }),
        device({ id: 42, name: 'Pixel', this: false, used: 0 }),
      ]),
    )
    expect(html).toContain('Устройства')
    expect(html).toContain('2 из 3')
    expect(html).toContain('ThinkPad · Windows 11')
    expect(html).toContain('Это устройство')
    expect((html.match(/Это устройство/g) ?? []).length).toBe(1)
    expect(html).toContain(
      'kabosu:// · в сети 5 минут назад · использовано 2.0 GB',
    )
    expect(html).toContain('Pixel')
    expect(html).toContain('Можно отвязать ещё 1 из 1 за 1 день.')
    expect(html).toContain(
      'Подключиться снова отвязанное устройство сможет через 1 день.',
    )
    expect(disabledUnbinds(html)).toBe(0)
  })

  it.each([
    ['unbinding is off', { off: true }],
    ['no unbinds are left', { left: 0 }],
    [
      'the next unbind is later',
      { after: new Date(Date.now() + HOUR).toISOString() },
    ],
  ])('disables unbinding when %s', (_why, unbind) => {
    const html = render(devices([device({}), device({ id: 42 })], unbind))
    expect(disabledUnbinds(html)).toBe(2)
  })

  it('says only the provider unbinds when unbinding is off', () => {
    const html = render(devices([device({})], { off: true }))
    expect(html).toContain('Отвязать устройство может только провайдер.')
    expect(html).not.toContain('Можно отвязать')
  })

  it('notes the shared place and the online limit', () => {
    const html = render(
      devices(
        [device({ shared: true, model: '', os: '', os_version: '' })],
        {},
        { mode: 'online' },
      ),
    )
    expect(html).toContain('до 3 одновременно')
    expect(html).toContain(
      'Это место делят приложения, которые не передают ID устройства.',
    )
    expect(html).toContain('Устройство 41')
  })

  it('counts devices without a limit and says when none is bound', () => {
    expect(
      render(devices([device({}), device({ id: 42 })], {}, { limit: 0 })),
    ).toContain('2 устройства')
    expect(render(devices([], {}, { limit: 0 }))).toContain(
      'Привязанных устройств пока нет.',
    )
  })

  it('says why this device is not marked while HWID sending is off', () => {
    expect(render(devices([device({})]), true)).toContain(
      'Расширенное → Идентификация устройства',
    )
    expect(render(devices([device({})]), false)).not.toContain(
      'Идентификация устройства',
    )
  })

  it('renders the panel strings as text', () => {
    const html = render(
      devices([
        device({ name: '<img src=x onerror=alert(1)>', app: '<b>app</b>' }),
      ]),
    )
    expect(html).toContain('&lt;img src=x onerror=alert(1)&gt;')
    expect(html).toContain('&lt;b&gt;app&lt;/b&gt;')
    expect(html).not.toContain('<img')
  })
})

describe('UnbindConfirm', () => {
  const confirm = (d: mikanapi.Device, returnHours: number) =>
    renderToStaticMarkup(
      <I18nextProvider i18n={i18n}>
        <UnbindConfirm
          device={d}
          returnHours={returnHours}
          busy={false}
          onConfirm={vi.fn()}
          onClose={vi.fn()}
        />
      </I18nextProvider>,
    )

  it('warns harder before unbinding this computer', () => {
    const html = confirm(device({ this: true }), 24)
    expect(html).toContain('Отвязать ThinkPad · Windows 11?')
    expect(html).toContain(
      'Это этот компьютер. Он сразу отключится и потеряет подписку, пока снова не сможет привязаться.',
    )
    expect(html).toContain('Подключиться снова оно сможет только через 1 день.')
  })

  it('tells another device it frees its place, and when it may come back', () => {
    const other = confirm(device({}), -1)
    expect(other).toContain(
      'Устройство сразу отключится, и его место освободится.',
    )
    expect(other).toContain(
      'Подключиться снова оно сможет, только если разрешит провайдер.',
    )
    const shared = confirm(device({ shared: true }), 24)
    expect(shared).toContain('Приложения без ID устройства сразу отключатся')
    expect(shared).not.toContain('Подключиться снова оно сможет')
  })
})
