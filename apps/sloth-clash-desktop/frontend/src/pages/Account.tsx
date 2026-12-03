import { type ReactNode, useCallback } from 'react'
import { useTranslation } from 'react-i18next'

import { UnbindMikanDevice } from '../api/mikan'
import type { main } from '../api/models'
import { AccountCard } from '../components/mikan/AccountCard'
import { DevicesCard } from '../components/mikan/DevicesCard'
import { ReportProblemButton } from '../components/mikan/ReportProblemButton'
import { useMikanAccount } from '../hooks/queries/useMikanAccount'
import '../styles/account.css'
import '../styles/operator.css'
import { Button, Skeleton } from '../ui/M3'
import { formatProfileAgo } from '../utils/format'
import { mikanCodeText } from '../utils/mikanAccount'

/**
 * The Account screen of a mikan panel's subscription (mikan #303): the account
 * (term, traffic, plan, balance, renew), the devices and problem reports.
 * App.tsx shows it only while useMikanAccount says the panel answers; links
 * (renew, support) open outside the app through onOpenUrl.
 */
export function AccountPage({
  profileId,
  revision,
  onOpenUrl,
}: {
  profileId: string
  revision: string
  onOpenUrl: (url: string) => void
}) {
  const { account, busy, refresh, setAccount } = useMikanAccount(
    profileId,
    revision,
  )
  const unbind = useCallback(
    async (id: number) => {
      const res = (await UnbindMikanDevice(id)) as main.MikanActionResult
      // Read again after the unbind, and after a 404 (the device was gone).
      if (res.account) setAccount(res.account)
      return res
    },
    [setAccount],
  )
  return (
    <AccountView
      account={account}
      busy={busy}
      onRefresh={() => void refresh()}
      onOpenUrl={onOpenUrl}
      onUnbind={unbind}
      reportAction={
        <ReportProblemButton profileId={profileId} revision={revision} />
      }
    />
  )
}

/** The Account screen as the account stands: no calls of its own. */
export function AccountView({
  account,
  busy,
  onRefresh,
  onOpenUrl,
  onUnbind,
  reportAction,
}: {
  account: main.MikanAccount | null
  busy: boolean
  onRefresh: () => void
  onOpenUrl: (url: string) => void
  onUnbind: (id: number) => Promise<main.MikanActionResult>
  reportAction?: ReactNode
}) {
  const { t, i18n } = useTranslation()
  const lang = i18n.language
  const state = account?.state
  const notice = account?.error
    ? mikanCodeText(t, account.error, lang, { retryAfter: account.retryAfter })
    : ''
  const updated = account?.fetchedAt
    ? formatProfileAgo(account.fetchedAt, lang)
    : ''
  return (
    <div className="page acPage">
      <header className="acHead">
        <div className="acHeadText">
          <h2 className="acTitle">{state?.brand || t('mikanAccount.title')}</h2>
          {state?.name ? <p className="acName">{state.name}</p> : null}
          {updated ? (
            <p className="acMuted">
              {t('mikanAccount.updated', { ago: updated })}
            </p>
          ) : null}
        </div>
        <div className="acHeadActions">
          {reportAction}
          <Button
            variant="tonal"
            icon="refresh"
            busy={busy}
            onClick={onRefresh}
          >
            {t('mikanAccount.refresh')}
          </Button>
        </div>
      </header>
      {notice ? (
        <p className="inlineWarning" role="status">
          {notice}
        </p>
      ) : null}
      {state ? (
        <>
          <AccountCard state={state} onOpenUrl={onOpenUrl} />
          {state.devices?.binding ? (
            <DevicesCard
              devices={state.devices}
              hwidOff={account?.hwidOff}
              onUnbind={onUnbind}
            />
          ) : null}
        </>
      ) : (
        <div className="acCard" aria-busy="true">
          <Skeleton className="acSkeletonLine" />
          <div className="opUsage">
            <Skeleton className="acSkeletonTile" />
            <Skeleton className="acSkeletonTile" />
            <Skeleton className="acSkeletonTile" />
          </div>
        </div>
      )}
    </div>
  )
}
