import { createInstance } from 'i18next'
import { renderToStaticMarkup } from 'react-dom/server'
import { I18nextProvider } from 'react-i18next'
import { beforeAll, describe, expect, it } from 'vitest'

import en from '../locales/en.json'

import { ProfilesPage } from './Profiles'

const i18n = createInstance()
beforeAll(async () => {
  await i18n.init({
    lng: 'en',
    resources: { en: { translation: en } },
    interpolation: { escapeValue: false },
  })
})

const noop = () => {}
const nowUnix = () => Math.floor(Date.now() / 1000)

function render(profiles: any[]) {
  return renderToStaticMarkup(
    <I18nextProvider i18n={i18n}>
      <ProfilesPage
        profiles={profiles}
        activeProfileId=""
        refreshBusyId={null}
        error={null}
        onImport={noop}
        onActivate={noop}
        onRefresh={noop}
        onContextMenu={noop}
      />
    </I18nextProvider>,
  )
}

describe('ProfilesPage update status', () => {
  it('shows when the last attempt failed and why, apart from the last real update', () => {
    const html = render([
      {
        id: 'p1',
        name: 'Stale',
        type: 'subscription',
        url: 'https://sub.example.com/s/token',
        lastUpdated: nowUnix() - 3 * 3600,
        lastUpdateAttempt: nowUnix() - 5 * 60,
        lastUpdateError: 'subscription HTTP 403: forbidden',
      },
    ])
    expect(html).toContain(
      'The last subscription update failed (5 minutes ago)',
    )
    expect(html).toContain('subscription HTTP 403: forbidden')
    // "updated X ago" keeps showing the last real update, not the attempt.
    expect(html).toContain('3 hours ago')
    // Not a live region: a list of failing cards must not announce each one.
    expect(html).not.toMatch(/pfUpdateError[^>]*role=/)
  })

  it('falls back to a timeless title when no attempt time is known', () => {
    const html = render([
      {
        id: 'p1',
        name: 'Stale',
        type: 'subscription',
        url: 'https://sub.example.com/s/token',
        lastUpdateError: 'empty subscription body',
      },
    ])
    expect(html).toContain('The last subscription update failed<')
    expect(html).toContain('empty subscription body')
  })

  it('shows nothing without an update error', () => {
    const html = render([
      {
        id: 'p1',
        name: 'Healthy',
        type: 'subscription',
        url: 'https://sub.example.com/s/token',
        lastUpdated: nowUnix() - 60,
        lastUpdateAttempt: nowUnix() - 60,
        lastUpdateError: '   ',
      },
    ])
    expect(html).toContain('Healthy')
    expect(html).not.toContain('pfUpdateError')
  })

  it('escapes the provider-controlled error text', () => {
    const html = render([
      {
        id: 'p1',
        name: 'Hostile',
        type: 'subscription',
        url: 'https://sub.example.com/s/token',
        lastUpdateError: 'subscription HTTP 500: <img src=x onerror=alert(1)>',
      },
    ])
    expect(html).not.toContain('<img')
    expect(html).toContain('&lt;img')
  })
})

describe('ProfilesPage: a Desync-only profile', () => {
  const desyncOnly = {
    id: 'd1',
    name: 'Desync only',
    type: 'local',
    kind: 'desync-only',
    lastUpdated: nowUnix() - 3 * 3600,
  }
  const renderWith = (activeProfileId: string) =>
    renderToStaticMarkup(
      <I18nextProvider i18n={i18n}>
        <ProfilesPage
          profiles={[desyncOnly]}
          activeProfileId={activeProfileId}
          refreshBusyId={null}
          error={null}
          onImport={noop}
          onActivate={noop}
          onRefresh={noop}
          onContextMenu={noop}
          onOpenDesync={noop}
        />
      </I18nextProvider>,
    )

  it('says it has no VPN and, when active, leads to the Desync settings', () => {
    const html = renderWith('d1')
    expect(html).toContain('No VPN · Desync on')
    expect(html).toMatch(/aria-label="Desync settings"[^>]*>.*?Set up/)
    // Its lastUpdated is when it was made or renamed, not an update.
    expect(html).not.toContain('pfAgo')
  })

  it('offers no Desync settings while another profile is active', () => {
    const html = renderWith('other')
    expect(html).toContain('No VPN · Desync on')
    expect(html).not.toContain('Set up')
  })
})
