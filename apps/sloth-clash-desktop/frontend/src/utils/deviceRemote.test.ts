import { createInstance } from 'i18next'
import { beforeAll, describe, expect, it } from 'vitest'

import en from '../locales/en.json'
import ru from '../locales/ru.json'
import zh from '../locales/zh.json'

import {
  mergeLogLines,
  REMOTE_TABS,
  remoteErrorText,
  remoteTabs,
  STREAM_LOG_CAP,
  trafficPolyline,
} from './deviceRemote'

const i18n = createInstance()
beforeAll(async () => {
  await i18n.init({
    lng: 'en',
    resources: { en: { translation: en } },
    interpolation: { escapeValue: false },
  })
})

const line = (time: number, level: string, msg = 'x') => ({ time, level, msg })

describe('remoteTabs', () => {
  it('shows only advertised capabilities, in display order', () => {
    expect(remoteTabs(['logs', 'select', 'proxies', 'events', 'mode'])).toEqual(
      ['proxies', 'mode', 'logs'],
    )
    expect(remoteTabs([])).toEqual([])
  })
})

describe('remoteErrorText', () => {
  it('localizes the agent error code and keeps its message', () => {
    expect(
      remoteErrorText(new Error('[not_found] no such group'), i18n.t),
    ).toBe('Not available on this device: no such group')
    expect(remoteErrorText('[forbidden]', i18n.t)).toBe('Not allowed')
  })
  it('falls back to the code or the raw text', () => {
    expect(remoteErrorText('[weird_code] x', i18n.t)).toBe('weird_code: x')
    expect(remoteErrorText('dial tcp: refused', i18n.t)).toBe(
      'dial tcp: refused',
    )
    expect(remoteErrorText(undefined, i18n.t)).toBe('unknown error')
  })
})

describe('mergeLogLines', () => {
  it('appends only newer streamed lines at or above the level', () => {
    const fetched = [line(1, 'info'), line(2, 'error')]
    const streamed = [
      line(2, 'info', 'dup'),
      line(3, 'debug'),
      line(4, 'warning', 'new'),
    ]
    expect(mergeLogLines(fetched, streamed, 'info').map((l) => l.msg)).toEqual([
      'x',
      'x',
      'new',
    ])
    expect(mergeLogLines(fetched, streamed, 'debug')).toHaveLength(4)
  })
  it('is capped', () => {
    const many = Array.from({ length: STREAM_LOG_CAP + 50 }, (_, i) =>
      line(i + 1, 'info'),
    )
    expect(mergeLogLines([], many, 'info')).toHaveLength(STREAM_LOG_CAP)
  })
})

describe('trafficPolyline', () => {
  it('scales to the larger direction inside the 100x40 box', () => {
    const pts = [
      { up: 0, down: 100, upTotal: 0, downTotal: 0 },
      { up: 50, down: 0, upTotal: 0, downTotal: 0 },
    ]
    expect(trafficPolyline(pts, (p) => p.down)).toBe('0,2 1.694915254237288,40')
    expect(trafficPolyline([], (p) => p.up)).toBe('')
  })
})

describe('device remote strings', () => {
  const keysOf = (o: object, prefix = ''): string[] =>
    Object.entries(o).flatMap(([k, v]) =>
      v && typeof v === 'object' ? keysOf(v, `${prefix}${k}.`) : [prefix + k],
    )
  it('exist in every locale with the same keys', () => {
    const base = keysOf(en.ui.devices.remote).sort()
    expect(keysOf(ru.ui.devices.remote).sort()).toEqual(base)
    expect(keysOf(zh.ui.devices.remote).sort()).toEqual(base)
    for (const tab of REMOTE_TABS) expect(base).toContain(`tab.${tab}`)
  })
  it('has no Toggle power button any more', () => {
    for (const l of [en, ru, zh])
      expect('powerToggle' in l.ui.devices).toBe(false)
  })
  it('keeps Russian copy free of em dashes', () => {
    expect(JSON.stringify(ru.ui.devices.remote)).not.toContain('—')
  })
})
