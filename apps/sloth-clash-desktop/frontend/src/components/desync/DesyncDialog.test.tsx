import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { createInstance } from 'i18next'
import type { ComponentProps } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { I18nextProvider } from 'react-i18next'
import { beforeAll, describe, expect, it } from 'vitest'

import type { DesyncSettings, DesyncStatus } from '../../api/desync'
import { DESYNC_CAPABILITIES_KEY } from '../../hooks/queries/useDesyncCapabilities'
import { DESYNC_SERVICES_KEY } from '../../hooks/queries/useDesyncServices'
import { DESYNC_STATUS_KEY } from '../../hooks/queries/useDesyncStatus'
import en from '../../locales/en.json'
import {
  DESYNC_SERVICES,
  desyncCapabilities,
  desyncSettings,
  desyncSnapshot,
  desyncStatus,
} from '../../test/desyncFixtures'

import { DesyncDialog } from './DesyncDialog'
import { DesyncSummaryCard } from './DesyncSummaryCard'

const i18n = createInstance()
beforeAll(async () => {
  await i18n.init({
    lng: 'en',
    resources: { en: { translation: en } },
    interpolation: { escapeValue: false },
  })
})

const noop = () => {}

type Status = Partial<Omit<DesyncStatus, 'settings'>> & {
  settings?: Partial<DesyncSettings>
}

/**
 * The dialog as App opens it, its queries already answered: the active
 * profile's status (null: still loading) and, for the onboarding, the new
 * profile's draft.
 */
function render(
  status: Status | null,
  props: Partial<ComponentProps<typeof DesyncDialog>> = {},
  draft: DesyncSettings | null = null,
) {
  const qc = new QueryClient()
  if (status)
    qc.setQueryData(DESYNC_STATUS_KEY, desyncSnapshot(desyncStatus(status)))
  qc.setQueryData(DESYNC_SERVICES_KEY, DESYNC_SERVICES)
  qc.setQueryData(DESYNC_CAPABILITIES_KEY, desyncCapabilities())
  if (draft) qc.setQueryData(['desync-draft-defaults'], draft)
  return renderToStaticMarkup(
    <QueryClientProvider client={qc}>
      <I18nextProvider i18n={i18n}>
        <DesyncDialog
          view="manage"
          connected
          mode="rule"
          traffic="tun"
          profiles={[]}
          refresh={async () => {}}
          onClose={noop}
          onCreated={noop}
          onEnableTun={async () => ''}
          {...props}
        />
      </I18nextProvider>
    </QueryClientProvider>,
  )
}

/** The master switch row: its markup, or undefined when there is none. */
const masterSwitch = (html: string) =>
  /<div class="m3SwitchRow"[^>]*>(?:(?!<\/div>).)*Enable Desync.*?<\/m3e-switch>/.exec(
    html,
  )?.[0]

/** The values the rule form's Route select offers. */
const routeOptions = (html: string) => {
  const select =
    html.split('>Route</label>')[1]?.split('</m3e-select>')[0] ?? ''
  return [...select.matchAll(/<m3e-option value="([^"]+)"/g)].map((m) => m[1])
}

describe('Desync dialog: provider policy (X-Desync)', () => {
  it('deny: says the provider forbids it and locks the master switch', () => {
    const html = render({ providerMode: 'deny', settings: { enabled: false } })
    expect(html).toContain(
      'Disabled by your provider: Desync is not allowed for this subscription.',
    )
    expect(html).toMatch(/class="dsNote" data-kind="warning" role="note"/)
    expect(masterSwitch(html)).toMatch(/<m3e-switch[^>]* disabled=""/)
  })

  it('on: says the provider recommends it; the user can still turn it off', () => {
    const html = render({ providerMode: 'on' })
    expect(html).toContain(
      'Your provider recommends Desync for this subscription.',
    )
    const master = masterSwitch(html) ?? ''
    expect(master).toMatch(/<m3e-switch[^>]* checked=""/)
    expect(master).not.toMatch(/disabled=""/)
  })

  it('off (older header): noted only while Desync stays off', () => {
    expect(
      render({ providerMode: 'off', settings: { enabled: false } }),
    ).toContain('Your provider turned Desync off for this subscription.')
    expect(render({ providerMode: 'off' })).not.toContain(
      'Your provider turned Desync off',
    )
  })

  it('allow or no header: no note', () => {
    for (const providerMode of ['allow', '']) {
      const html = render({ providerMode })
      expect(html).not.toMatch(/class="dsNote"/)
    }
  })
})

describe('Desync dialog: manage', () => {
  it('shows the services, My rules with VPN as a route, and what the computer can do', () => {
    const html = render({})
    expect(masterSwitch(html)).toBeDefined()
    for (const name of ['YouTube', 'Discord', 'Instagram', 'X (Twitter)'])
      expect(html).toContain(`<span class="dsRowName">${name}</span>`)
    expect(routeOptions(html)).toEqual(['desync', 'vpn', 'direct'])
    expect(html).toContain('What this computer can do')
    expect(html).toContain('>Check network<')
    expect(html).toContain('>Copy diagnostics<')
  })

  it('a Desync-only profile: always on (no master switch), no VPN route', () => {
    const html = render({ desyncOnly: true })
    expect(masterSwitch(html)).toBeUndefined()
    expect(html).toContain(
      'Unblocks YouTube, Discord and the sites you add without a VPN.',
    )
    expect(routeOptions(html)).toEqual(['desync', 'direct'])
  })

  it('a core without Desync: says so and does not offer to turn it on', () => {
    const html = render({ coreSupported: false, settings: { enabled: false } })
    expect(html).toContain('This build does not include a compatible core.')
    expect(masterSwitch(html)).toMatch(/disabled=""/)
  })

  it('Discord voice outside TUN: offers Turn on TUN', () => {
    const html = render({ traffic: 'proxy' }, { traffic: 'proxy' })
    expect(html).toContain('Enable TUN for voice')
    expect(html).toContain('>Turn on TUN<')
  })

  it('shows a loading line until the status arrives', () => {
    const html = render(null)
    expect(html).toContain('Loading settings…')
    expect(masterSwitch(html)).toBeUndefined()
  })
})

describe('Desync dialog: Desync-only onboarding', () => {
  const draft = desyncSettings({ discordUDP: false })

  it('asks what to unblock and a name; no master switch, no provider note', () => {
    const html = render(
      { providerMode: 'deny', settings: { enabled: false } },
      { view: 'onboarding' },
      draft,
    )
    expect(html).toContain('Unblock without VPN')
    expect(html).toContain('Profile name')
    expect(html).toContain('>Create profile<')
    expect(masterSwitch(html)).toBeUndefined()
    // The note is about the active subscription, not the new profile.
    expect(html).not.toMatch(/class="dsNote"/)
    expect(routeOptions(html)).toEqual(['desync', 'direct'])
  })

  it('Create profile waits for a selection', () => {
    const none = desyncSettings({
      youtube: false,
      discord: false,
      discordUDP: false,
    })
    const html = render({}, { view: 'onboarding' }, none)
    expect(html).toContain('Turn on a service or add a site.')
    expect(html).toMatch(
      /<m3e-button[^>]*disabled=""[^>]*>(?:(?!<\/m3e-button>).)*Create profile/,
    )
  })
})

describe('Desync card in Settings', () => {
  const card = (status: Status) => {
    const qc = new QueryClient()
    qc.setQueryData(DESYNC_STATUS_KEY, desyncSnapshot(desyncStatus(status)))
    qc.setQueryData(DESYNC_SERVICES_KEY, DESYNC_SERVICES)
    return renderToStaticMarkup(
      <QueryClientProvider client={qc}>
        <I18nextProvider i18n={i18n}>
          <DesyncSummaryCard
            connected
            mode="rule"
            traffic="tun"
            profileId="p1"
            onOpen={noop}
          />
        </I18nextProvider>
      </QueryClientProvider>,
    )
  }

  it('says whether it is on and what it covers', () => {
    const html = card({
      settings: {
        custom: [{ id: 's', domain: '', service: 'instagram', enabled: true }],
      },
    })
    expect(html).toMatch(/<dd data-on="true">On<\/dd>/)
    expect(html).toContain('YouTube')
    expect(html).toContain('Instagram')
    expect(html).toContain('>Open<')
  })

  it('off', () => {
    expect(card({ settings: { enabled: false } })).toMatch(
      /<dd data-on="false">Off<\/dd>/,
    )
  })
})
