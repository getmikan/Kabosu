import i18next, { type TFunction } from 'i18next'
import { beforeAll, describe, expect, it } from 'vitest'

import en from '../locales/en.json'
import {
  DESYNC_SERVICES,
  desyncAuto,
  desyncService,
  desyncSnapshot,
  desyncStatus,
} from '../test/desyncFixtures'

import { homeDesyncSummary } from './desyncHomeSummary'

let t: TFunction
beforeAll(async () => {
  const i18n = i18next.createInstance()
  await i18n.init({
    lng: 'en',
    resources: { en: { translation: en } },
    interpolation: { escapeValue: false },
  })
  t = i18n.getFixedT('en')
})

const CONNECTED = { connected: true, mode: 'rule', traffic: 'tun' }

describe('Desync on Home', () => {
  it('shows nothing while Desync is off, covers nothing or has not loaded', () => {
    expect(homeDesyncSummary(t, null, DESYNC_SERVICES, CONNECTED)).toBeNull()
    const off = desyncSnapshot(desyncStatus({ settings: { enabled: false } }))
    expect(homeDesyncSummary(t, off, DESYNC_SERVICES, CONNECTED)).toBeNull()
    const empty = desyncSnapshot(
      desyncStatus({
        settings: { youtube: false, discord: false, discordUDP: false },
      }),
    )
    expect(homeDesyncSummary(t, empty, DESYNC_SERVICES, CONNECTED)).toBeNull()
  })

  it('names each switched-on service, the rules as one item, with every status in the tooltip', () => {
    const snapshot = desyncSnapshot(
      desyncStatus({
        settings: {
          custom: [
            { id: 'svc1', domain: '', service: 'instagram', enabled: true },
            {
              id: 'r1',
              domain: 'example.com',
              kind: 'suffix',
              route: 'desync',
              enabled: true,
            },
            {
              id: 'r2',
              domain: 'example.org',
              kind: 'suffix',
              route: 'direct',
              enabled: true,
            },
            {
              id: 'r3',
              domain: 'off.example',
              kind: 'suffix',
              route: 'desync',
              enabled: false,
            },
          ],
        },
      }),
      desyncAuto({
        youtube: desyncService('testing', { attempt: 2, total: 9 }),
      }),
    )
    const summary = homeDesyncSummary(t, snapshot, DESYNC_SERVICES, CONNECTED)
    expect(summary?.services.map((s) => s.name)).toEqual([
      'YouTube',
      'Discord',
      'Instagram',
      'My rules 2',
    ])
    const lines = summary?.tooltip.split('\n') ?? []
    expect(lines).toContain('YouTube: Finding a strategy · 2/9')
    expect(lines).toContain('Discord: HTTPS available · automatic')
    expect(lines).toContain('Discord voice: UDP exchange detected')
    expect(lines.some((l) => l.startsWith('example.com: '))).toBe(true)
    expect(lines.some((l) => l.startsWith('off.example'))).toBe(false)
  })
})
