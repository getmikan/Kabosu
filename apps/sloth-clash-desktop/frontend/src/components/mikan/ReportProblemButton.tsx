import { useCallback, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { PreviewMikanReport, SendMikanReport } from '../../api/mikan'
import type { main } from '../../api/models'
import { useMikanAccount } from '../../hooks/queries/useMikanAccount'
import { Button } from '../../ui/M3'
import { reportWaitUntil } from '../../utils/mikanAccount'

import { ReportProblemDialog } from './ReportProblemDialog'

/**
 * "Report a problem" (mikan #303): a button that opens the problem report
 * dialog, shown only while the active subscription's mikan panel takes reports
 * (its account says reports: true). The Logs screen and the Account screen put
 * it in their headers. A wait the panel named (429 report_later) carries over
 * to the dialog opened next, which says it at once.
 */
export function ReportProblemButton({
  profileId,
  revision,
}: {
  profileId: string | undefined
  revision: string
}) {
  const { t } = useTranslation()
  const { account, refresh } = useMikanAccount(profileId, revision)
  const [open, setOpen] = useState(false)
  // Until when (ms) the panel takes no report of a profile's subscription, as
  // its last answer said; another profile's subscription does not wait for it.
  const [wait, setWait] = useState<{ profileId?: string; until: number }>()
  // The panel stopped taking reports since the account was read: read it again
  // once the dialog closes, so the button goes and the answer stays readable.
  const reportsOffRef = useRef(false)

  const send = useCallback(
    async (text: string, withLogs: boolean) => {
      const res = (await SendMikanReport(
        text,
        withLogs,
      )) as main.MikanActionResult
      if (res.code === 'reports_off') reportsOffRef.current = true
      const until = reportWaitUntil(res)
      if (until !== null) setWait({ profileId, until })
      return res
    },
    [profileId],
  )
  const preview = useCallback(
    async () => (await PreviewMikanReport()) as main.MikanReportPreview,
    [],
  )
  const close = useCallback(() => {
    setOpen(false)
    if (!reportsOffRef.current) return
    reportsOffRef.current = false
    void refresh()
  }, [refresh])

  if (!account?.mikan || !account.available || !account.state?.reports)
    return null
  return (
    <>
      <Button variant="text" icon="bugReport" onClick={() => setOpen(true)}>
        {t('mikanAccount.report.button')}
      </Button>
      {open ? (
        <ReportProblemDialog
          onClose={close}
          onPreview={preview}
          onSend={send}
          reportAfter={wait && wait.profileId === profileId ? wait.until : null}
        />
      ) : null}
    </>
  )
}
