import { useTranslation } from 'react-i18next'

import { useDesyncCapabilities } from '../../hooks/queries/useDesyncCapabilities'
import { Expansion } from '../../ui/M3'
import { desyncMethodName } from '../../utils/desyncStrategy'

/**
 * "What this computer can do": the methods this build implements on this OS
 * and how many catalog strategies calibration tries here. Collapsed. It is
 * read from the build, not measured: it says nothing about what works on the
 * current network, and the note says so.
 */
export function DesyncCapabilities() {
  const { t } = useTranslation()
  const report = useDesyncCapabilities()
  if (!report || report.methods.length === 0) return null
  const supported = report.methods.filter((m) => m.supported).length
  const tried = report.strategies.filter((s) => s.tried).length
  return (
    <Expansion
      className="dsCapsPanel"
      icon="info"
      header={`${t('desync.caps.title')} · ${t('desync.caps.count', {
        supported,
        total: report.methods.length,
      })}`}
    >
      <div className="dsCaps">
        <p className="dsMuted">{t('desync.caps.note')}</p>
        <ul className="dsCapsList">
          {report.methods.map((m) => (
            <li
              key={m.method}
              className="dsCapsRow"
              data-method={m.method}
              data-supported={m.supported}
            >
              <span className="dsCapsName">
                {desyncMethodName(t, m.method)}
              </span>
              <span
                className="dsChip"
                data-tone={m.supported ? 'ok' : 'off'}
                title={m.inferred ? t('desync.caps.inferredHint') : undefined}
              >
                <span className="dsChipDot" aria-hidden />
                <span className="dsChipText">
                  {m.supported
                    ? m.inferred
                      ? t('desync.caps.supportedInferred')
                      : t('desync.caps.supported')
                    : t('desync.caps.unsupported')}
                </span>
              </span>
              {!m.supported && m.reason ? (
                <span className="dsCapsReason" lang="en">
                  {m.reason}
                </span>
              ) : null}
            </li>
          ))}
        </ul>
        {report.strategies.length > 0 ? (
          <p className="dsMuted">
            {t('desync.caps.strategies', {
              tried,
              total: report.strategies.length,
            })}
          </p>
        ) : null}
      </div>
    </Expansion>
  )
}
