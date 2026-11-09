import { type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import type { main } from '../api/corp'
import '../styles/profile-dialogs.css'
import '../styles/corp.css'
import { Button, Dialog } from '../ui/M3'

type Status = main.CorpVpnStatus

function fmtDate(iso: string | undefined, lang: string): string {
  if (!iso) return '—'
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? iso : d.toLocaleString(lang)
}

// Shown when OpenConnect refuses the gateway certificate: first use (untrusted),
// or a previously trusted pin no longer matches (CERTIFICATE_CHANGED, a planned
// renewal or an interception). The user must choose explicitly: there is no
// timeout and no default, and Escape or the scrim only ever reject. TLS
// verification is never turned off; trusting pins exactly this certificate.
export function CorpCertTrustModal({
  gateway,
  pending,
  busy,
  onReject,
  onTrust,
}: {
  gateway: string
  pending: Status | null
  busy: boolean
  onReject: () => void
  onTrust: (pin: string) => void
}) {
  const { t, i18n } = useTranslation()
  if (!pending) return null
  const code = pending.certError || 'CERTIFICATE_UNTRUSTED'
  const changed = code === 'CERTIFICATE_CHANGED'
  const cert = pending.certificate
  const probed = !!cert && !cert.probeError
  const pin = pending.servercertSha256
  const row = (label: string, value: ReactNode) => (
    <div className="pdRow">
      <span className="pdLabel">{label}</span>
      {value}
    </div>
  )
  return (
    <Dialog
      open
      onClose={onReject}
      disableClose={busy}
      dismissible={!busy}
      title={t(changed ? 'corp.cert.changedTitle' : 'corp.certTitle')}
      actions={
        <>
          <Button variant="text" disabled={busy} onClick={onReject}>
            {t('corp.cert.reject')}
          </Button>
          <Button
            variant={changed ? 'tonal' : 'filled'}
            busy={busy}
            disabled={!pin}
            onClick={() => onTrust(pin)}
          >
            {t('corp.cert.trust')}
          </Button>
        </>
      }
    >
      <p className="pdBody">{t(`corp.err.${code}`)}</p>
      {changed ? (
        <p className="inlineWarning">{t('corp.cert.changedWarn')}</p>
      ) : (
        <p className="pdBody muted small">{t('corp.certBody')}</p>
      )}
      <div className="pdDetails">
        {row(t('corp.gateway'), <strong>{cert?.host || gateway}</strong>)}
        {probed ? (
          <>
            {row(t('corp.cert.subject'), <span>{cert.subject || '—'}</span>)}
            {row(t('corp.cert.issuer'), <span>{cert.issuer || '—'}</span>)}
            {row(
              t('corp.cert.validity'),
              <span>
                {fmtDate(cert.notBefore, i18n.language)} →{' '}
                {fmtDate(cert.notAfter, i18n.language)}
              </span>,
            )}
            {row(
              t('corp.cert.validation'),
              <span className="cpCertChecks">
                <span data-ok={cert.chainTrusted || undefined}>
                  {cert.chainTrusted
                    ? t('corp.cert.chainOk')
                    : t('corp.cert.chainBad')}
                </span>
                <span data-ok={cert.hostnameMatches || undefined}>
                  {cert.hostnameMatches
                    ? t('corp.cert.hostOk')
                    : t('corp.cert.hostBad')}
                </span>
                {cert.expired ? <span>{t('corp.cert.expired')}</span> : null}
              </span>,
            )}
            {row(
              t('corp.cert.fingerprint'),
              <code className="cpFingerprint allowSelect">
                {cert.sha256Fingerprint}
              </code>,
            )}
          </>
        ) : (
          row(t('corp.cert.details'), <span>{t('corp.cert.probeFailed')}</span>)
        )}
        {pending.certReason
          ? row(t('corp.cert.reason'), <span>{pending.certReason}</span>)
          : null}
        {row(
          t('corp.cert.newPin'),
          <code className="cpFingerprint allowSelect">{pin}</code>,
        )}
        {changed && pending.previousServercert
          ? row(
              t('corp.cert.oldPin'),
              <code className="cpFingerprint allowSelect">
                {pending.previousServercert}
              </code>,
            )
          : null}
      </div>
      {probed && !cert.matchesReported ? (
        <div className="inlineError" role="alert">
          <p>{t('corp.cert.mismatchWarn')}</p>
        </div>
      ) : null}
    </Dialog>
  )
}
