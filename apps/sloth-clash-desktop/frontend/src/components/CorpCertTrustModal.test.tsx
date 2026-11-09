import { createInstance } from 'i18next'
import { renderToStaticMarkup } from 'react-dom/server'
import { I18nextProvider } from 'react-i18next'
import { beforeAll, describe, expect, it } from 'vitest'

import { splitCorpError, type main } from '../api/corp'
import en from '../locales/en.json'
import ru from '../locales/ru.json'

import { CorpCertTrustModal } from './CorpCertTrustModal'

const i18n = createInstance()
beforeAll(async () => {
  await i18n.init({
    lng: 'en',
    resources: { en: { translation: en }, ru: { translation: ru } },
    interpolation: { escapeValue: false },
  })
})

const NEW_PIN = 'pin-sha256:' + 'A'.repeat(43) + '='
const OLD_PIN = 'pin-sha256:' + 'B'.repeat(43) + '='

function status(over: Partial<main.CorpVpnStatus>): main.CorpVpnStatus {
  return {
    connected: false,
    needsCertTrust: true,
    servercertSha256: NEW_PIN,
    supported: true,
    ...over,
  } as main.CorpVpnStatus
}

function render(pending: main.CorpVpnStatus | null, busy = false, lng = 'en') {
  void i18n.changeLanguage(lng)
  return renderToStaticMarkup(
    <I18nextProvider i18n={i18n}>
      <CorpCertTrustModal
        gateway="vpn.example.com"
        pending={pending}
        busy={busy}
        onReject={() => {}}
        onTrust={() => {}}
      />
    </I18nextProvider>,
  )
}

const certificate = {
  host: 'vpn.example.com',
  subject: 'CN=vpn.example.com',
  issuer: 'CN=Example CA',
  notBefore: '2026-01-01T00:00:00Z',
  notAfter: '2027-01-01T00:00:00Z',
  sha256Fingerprint: 'AA:BB',
  spkiPin: NEW_PIN,
  chainTrusted: true,
  hostnameMatches: true,
  expired: false,
  matchesReported: true,
}

describe('CorpCertTrustModal', () => {
  it('renders nothing without a pending decision', () => {
    expect(render(null)).toBe('')
  })

  it('shows a rotated certificate with both pins and the interception warning', () => {
    const html = render(
      status({
        certError: 'CERTIFICATE_CHANGED',
        previousServercert: OLD_PIN,
        certificate: certificate as main.CorpVpnCertInfo,
      }),
    )
    expect(html).toContain('Server certificate has changed')
    expect(html).toContain('intercepting your connection')
    expect(html).toContain(NEW_PIN)
    expect(html).toContain(OLD_PIN)
    expect(html).toContain('CN=Example CA')
    expect(html).toContain('Reject')
    expect(html).toContain('Trust certificate')
    // Rejecting comes first; trusting is never the default action.
    expect(html.indexOf('Reject')).toBeLessThan(
      html.indexOf('Trust certificate'),
    )
  })

  it('warns loudly when the second probe saw another certificate', () => {
    const html = render(
      status({
        certError: 'CERTIFICATE_UNTRUSTED',
        certificate: {
          ...certificate,
          matchesReported: false,
        } as main.CorpVpnCertInfo,
      }),
    )
    expect(html).toContain('role="alert"')
    expect(html).toContain('a second check saw a different certificate')
  })

  it('falls back to the pin alone when the probe failed', () => {
    const html = render(
      status({
        certificate: {
          host: 'vpn.example.com',
          probeError: 'dial tcp: timeout',
        } as main.CorpVpnCertInfo,
      }),
    )
    expect(html).toContain('Could not fetch certificate details')
    expect(html).toContain(NEW_PIN)
    expect(html).not.toContain('CN=')
  })

  it('cannot be dismissed while a connect runs', () => {
    const html = render(status({}), true)
    expect(html).toContain('disable-close')
    expect(html).not.toContain('dismissible')
  })

  it('has Russian copy without em dashes', () => {
    const html = render(
      status({ certError: 'CERTIFICATE_CHANGED' }),
      false,
      'ru',
    )
    expect(html).toContain('Сертификат сервера изменился')
    expect(JSON.stringify(ru.corp.cert)).not.toContain('—')
    expect(JSON.stringify(ru.corp.err)).not.toContain('—')
  })
})

describe('splitCorpError', () => {
  it('splits known codes and keeps the detail', () => {
    expect(splitCorpError('VPN_AUTH_FAILED: login failed')).toEqual({
      code: 'VPN_AUTH_FAILED',
      detail: 'login failed',
    })
  })
  it('leaves unknown prefixes and plain text alone', () => {
    expect(splitCorpError('HTTP: 503')).toEqual({
      code: '',
      detail: 'HTTP: 503',
    })
    expect(splitCorpError('boom')).toEqual({ code: '', detail: 'boom' })
  })
})
