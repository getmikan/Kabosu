import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Switch } from '../../ui/M3'
import type { DesyncServiceView } from '../../utils/desyncStatus'

import { DesyncStatusChip } from './DesyncStatusChip'
import { DesyncStrategyLine } from './DesyncStrategyLine'

/** Domains shown before "+N more". */
const SUMMARY_DOMAINS = 2

/**
 * The catalog part of "Popular services", rows under YouTube and Discord in
 * the same list: name, a one-line domain summary (the full list behind "+N
 * more"), live status in manage, and a switch. Notes under a row: a domain
 * shared with another service, and which own rules switching it on replaced.
 */
export function DesyncServiceRows({
  views,
  onboarding,
  busy,
  supported,
  ipHint,
  replaced,
  onToggle,
}: {
  views: DesyncServiceView[]
  onboarding: boolean
  busy: boolean
  supported: boolean
  /** Under a service Desync cannot unblock: where its traffic goes. */
  ipHint: string
  /** The last service switched on and the plain domains it replaced. */
  replaced: { id: string; domains: string[] } | null
  onToggle: (view: DesyncServiceView) => void
}) {
  return (
    <>
      {views.map((view) => (
        <DesyncServiceRow
          key={view.id}
          view={view}
          onboarding={onboarding}
          ipHint={ipHint}
          disabled={busy || (!supported && !view.checked)}
          replaced={replaced?.id === view.id ? replaced.domains : []}
          onToggle={() => onToggle(view)}
        />
      ))}
    </>
  )
}

function DesyncServiceRow({
  view,
  onboarding,
  ipHint,
  disabled,
  replaced,
  onToggle,
}: {
  view: DesyncServiceView
  onboarding: boolean
  ipHint: string
  disabled: boolean
  replaced: string[]
  onToggle: () => void
}) {
  const { t } = useTranslation()
  const baseId = useId()
  const allId = `${baseId}-all`
  const [expanded, setExpanded] = useState(false)
  const summary = view.domains.slice(0, SUMMARY_DOMAINS).join(', ')
  const more = view.domains.length - SUMMARY_DOMAINS
  const all = view.domains.join(', ')
  return (
    <li className="dsRow" data-popular={view.id} data-checked={view.checked}>
      <div className="dsRowMain">
        <span className="dsRowName">{view.name}</span>
        {view.domains.length > 0 ? (
          <span className="dsDomains">
            <span title={all}>{summary}</span>
            {more > 0 ? (
              <button
                type="button"
                className="dsMore"
                aria-expanded={expanded}
                aria-controls={allId}
                onClick={() => setExpanded((v) => !v)}
              >
                {expanded
                  ? t('desync.services.less')
                  : t('desync.services.more', { count: more })}
              </button>
            ) : null}
          </span>
        ) : null}
        {onboarding || !view.checked ? null : (
          <>
            <DesyncStatusChip view={view.status} />
            <DesyncStrategyLine view={view.status} />
            {view.status.phase === 'unavailable' ? (
              <span className="dsRowMeta">{ipHint}</span>
            ) : null}
          </>
        )}
      </div>
      <div className="dsRowControls">
        <Switch
          checked={view.checked}
          disabled={disabled}
          label={view.name}
          onChange={() => onToggle()}
        />
      </div>
      {more > 0 || view.shared || replaced.length > 0 ? (
        <div className="dsRowNotes">
          {more > 0 ? (
            <p id={allId} className="dsRowNote" hidden={!expanded}>
              {all}
            </p>
          ) : null}
          {view.shared ? (
            <p className="dsRowNote" data-note="shared">
              {t('desync.services.shared', {
                domains: view.shared.domains.join(', '),
                names: view.shared.names.join(', '),
              })}
            </p>
          ) : null}
          {replaced.length > 0 ? (
            <p className="dsRowNote" data-note="replaced" role="status">
              {t('desync.services.replaced', {
                domains: replaced.join(', '),
                name: view.name,
                count: replaced.length,
              })}
            </p>
          ) : null}
        </div>
      ) : null}
    </li>
  )
}
