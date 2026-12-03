import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import type { mikanapi } from '../../api/models'
import '../../styles/account.css'
import '../../styles/operator.css'
import { Button, Progress } from '../../ui/M3'
import { formatBytesSmart } from '../../utils/format'
import {
  accountStateTone,
  daysLeft,
  formatBalance,
  formatDate,
  panelTime,
  renewIsUrgent,
  renewLabelKey,
  trafficPercent,
} from '../../utils/mikanAccount'

/** Days left from which the term's tile warns. */
const TERM_WARN_DAYS = 3

/**
 * The account of a mikan panel's subscription (GET app/state): its state,
 * term, traffic, plan, speed, balance, renewal access and where to renew. A
 * field the panel left out is not shown. Links open outside the app.
 */
export function AccountCard({
  state,
  onOpenUrl,
}: {
  state: mikanapi.State
  onOpenUrl: (url: string) => void
}) {
  const { t, i18n } = useTranslation()
  const lang = i18n.language
  const tone = accountStateTone(state.state)
  const access = state.payment_access
  const accessUntil = panelTime(access?.until)
  return (
    <section className="acCard" aria-labelledby="acAccountTitle">
      <header className="acCardHead">
        <h3 id="acAccountTitle">{t('mikanAccount.subscription')}</h3>
        {tone ? (
          <span className="acState" data-tone={tone}>
            {t(`mikanAccount.state.${state.state}`)}
          </span>
        ) : null}
      </header>
      <div className="opUsage">
        <TermTile expiresAt={state.expires_at} />
        {state.traffic ? (
          <TrafficTile traffic={state.traffic} resetsAt={state.resets_at} />
        ) : null}
        {state.plan?.name ? (
          <Tile label={t('mikanAccount.plan')} value={state.plan.name} />
        ) : null}
        {state.speed_limit ? (
          <Tile
            label={t('mikanAccount.speed')}
            value={t('mikanAccount.speedValue', { value: state.speed_limit })}
          />
        ) : null}
        {state.balance?.currency ? (
          <Tile
            label={t('mikanAccount.balance')}
            value={formatBalance(state.balance, lang)}
          />
        ) : null}
      </div>
      {access && accessUntil !== null ? (
        <p className="acNotice">
          {t('mikanAccount.paymentAccess', {
            date: formatDate(accessUntil, lang),
            left: formatBytesSmart(access.left),
          })}
        </p>
      ) : null}
      <AccountLinks state={state} onOpenUrl={onOpenUrl} />
    </section>
  )
}

/**
 * Renew, by the panel's via, filled while the subscription ends, ran out or
 * ended; and support, when it is not where renew leads already.
 */
function AccountLinks({
  state,
  onOpenUrl,
}: {
  state: mikanapi.State
  onOpenUrl: (url: string) => void
}) {
  const { t } = useTranslation()
  const renew = state.renew
  const support =
    state.support_url && state.support_url !== renew?.url
      ? state.support_url
      : ''
  if (!renew && !support) return null
  return (
    <div className="acActions">
      {renew ? (
        <Button
          variant={renewIsUrgent(state.state) ? 'filled' : 'tonal'}
          icon="payments"
          trailingIcon="openInNew"
          onClick={() => onOpenUrl(renew.url)}
        >
          {t(renewLabelKey(renew.via))}
        </Button>
      ) : null}
      {support ? (
        <Button variant="text" icon="help" onClick={() => onOpenUrl(support)}>
          {t('mikanAccount.support')}
        </Button>
      ) : null}
    </div>
  )
}

function Tile({
  label,
  value,
  warn,
  children,
}: {
  label: string
  value: ReactNode
  warn?: boolean
  children?: ReactNode
}) {
  return (
    <div className="opTile" data-warn={warn || undefined}>
      <span className="opTileLabel">{label}</span>
      <span className="opTileValue">{value}</span>
      {children}
    </div>
  )
}

/** The term: days left and the end date, or that it ended; none without an end. */
function TermTile({ expiresAt }: { expiresAt: unknown }) {
  const { t, i18n } = useTranslation()
  const ends = panelTime(expiresAt)
  if (ends === null) return null
  const days = daysLeft(ends)
  const date = formatDate(ends, i18n.language)
  return (
    <Tile
      label={t('mikanAccount.term')}
      value={
        days > 0
          ? t('mikanAccount.daysLeft', { count: days })
          : t('mikanAccount.expired')
      }
      warn={days <= TERM_WARN_DAYS}
    >
      <span className="acTileMeta">
        {days > 0
          ? t('mikanAccount.until', { date })
          : t('mikanAccount.endedOn', { date })}
      </span>
    </Tile>
  )
}

/** The main traffic: used of the limit, what is left, packages, next reset. */
function TrafficTile({
  traffic,
  resetsAt,
}: {
  traffic: mikanapi.Traffic
  resetsAt: unknown
}) {
  const { t, i18n } = useTranslation()
  const used = formatBytesSmart(traffic.up + traffic.down)
  const percent = trafficPercent(traffic)
  const resets = panelTime(resetsAt)
  const extra = traffic.extra ?? 0
  const meta = [
    traffic.left < 0 ? t('mikanAccount.trafficUnlimited') : '',
    traffic.left >= 0 && percent !== null
      ? t('mikanAccount.trafficLeft', { value: formatBytesSmart(traffic.left) })
      : '',
    extra > 0
      ? t('mikanAccount.trafficExtra', { value: formatBytesSmart(extra) })
      : '',
    resets !== null
      ? t('mikanAccount.trafficResets', {
          date: formatDate(resets, i18n.language),
        })
      : '',
  ].filter(Boolean)
  return (
    <Tile
      label={t('mikanAccount.traffic')}
      value={
        percent !== null
          ? t('mikanAccount.trafficOf', {
              used,
              limit: formatBytesSmart(traffic.limit ?? 0),
            })
          : t('mikanAccount.trafficUsed', { used })
      }
      warn={percent !== null && traffic.left === 0}
    >
      {percent !== null ? (
        <Progress
          className="opTileBar"
          value={percent}
          ariaLabel={t('mikanAccount.traffic')}
        />
      ) : null}
      {meta.length > 0 ? (
        <span className="acTileMeta">
          {meta.map((line) => (
            <span key={line}>{line}</span>
          ))}
        </span>
      ) : null}
    </Tile>
  )
}
