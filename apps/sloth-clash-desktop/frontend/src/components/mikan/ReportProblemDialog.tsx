import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { main } from '../../api/models'
import '../../styles/account.css'
import { Button, Checkbox, Dialog, Expansion, TextField } from '../../ui/M3'
import { formatBytesSmart } from '../../utils/format'
import {
  limitReportText,
  mikanCodeText,
  REPORT_TEXT_MAX,
  reportLogsOnce,
  reportTextLength,
  reportWaitLeft,
  reportWaitUntil,
} from '../../utils/mikanAccount'

/** How long "Sent" stays before the dialog closes itself. */
const SENT_CLOSE_MS = 1800

/** How often the wait the form says is counted down. */
const WAIT_TICK_MS = 1000

/** The logs' preview: not asked yet, being collected, collected or failed. */
type Preview = main.MikanReportPreview | 'loading' | 'failed' | null

/**
 * The problem report of a mikan panel's subscription (POST app/report): the
 * user's words and, ticked by default, the app's and the core's recent logs,
 * cleaned on this device first. "What will be sent" shows those very logs.
 * reportAfter (ms) is until when the panel takes no report, as the parent
 * keeps it from the answers of onSend: Send is off meanwhile, and the form
 * says how long is left.
 */
export function ReportProblemDialog({
  onClose,
  onPreview,
  onSend,
  reportAfter,
}: {
  onClose: () => void
  onPreview: () => Promise<main.MikanReportPreview>
  onSend: (text: string, withLogs: boolean) => Promise<main.MikanActionResult>
  reportAfter: number | null
}) {
  const { t } = useTranslation()
  const [text, setText] = useState('')
  const [withLogs, setWithLogs] = useState(true)
  const [previewOpen, setPreviewOpen] = useState(false)
  const [preview, setPreview] = useState<Preview>(null)
  const [sending, setSending] = useState(false)
  const [result, setResult] = useState<main.MikanActionResult | null>(null)
  const [collectLogs] = useState(() => reportLogsOnce(onPreview))
  useRenderWhenPassed(reportAfter)
  const waiting = reportWaitLeft(reportAfter) > 0

  // A sent report needs nothing more: the dialog goes after a moment.
  useEffect(() => {
    if (!result?.ok) return
    const timer = window.setTimeout(onClose, SENT_CLOSE_MS)
    return () => window.clearTimeout(timer)
  }, [result, onClose])

  // The logs of this dialog, collected once; a failed collection is asked
  // again when the section opens again or a send needs them.
  const loadLogs = () => {
    setPreview((cur) => (cur === null || cur === 'failed' ? 'loading' : cur))
    const asked = collectLogs()
    asked.then(setPreview, () => setPreview('failed'))
    return asked
  }

  const togglePreview = (open: boolean) => {
    setPreviewOpen(open)
    if (open) void loadLogs()
  }

  const send = async () => {
    setSending(true)
    setResult(null)
    try {
      // The app attaches the logs its last preview collected: collect them
      // here when the section was not opened, so no other dialog's go.
      if (withLogs) await loadLogs()
      setResult(await onSend(text, withLogs))
    } catch {
      // The call itself failed (the app is going away): nothing was sent.
      setResult({ ok: false, code: 'failed' } as main.MikanActionResult)
    } finally {
      setSending(false)
    }
  }

  const sent = Boolean(result?.ok)
  // A wait the panel named is said while it lasts (ReportWait), then not at all.
  const shown = result && reportWaitUntil(result) !== null ? null : result
  return (
    <Dialog
      open
      wide
      onClose={onClose}
      disableClose={sending}
      title={t('mikanAccount.report.title')}
      actions={
        <>
          <Button variant="text" disabled={sending} onClick={onClose}>
            {t(
              sent ? 'mikanAccount.report.close' : 'mikanAccount.report.cancel',
            )}
          </Button>
          <Button
            variant="filled"
            icon="bugReport"
            busy={sending}
            disabled={sent || text.trim() === '' || waiting}
            onClick={() => void send()}
          >
            {t('mikanAccount.report.send')}
          </Button>
        </>
      }
    >
      <ReportProblemForm
        text={text}
        onText={setText}
        withLogs={withLogs}
        onWithLogs={setWithLogs}
        previewOpen={previewOpen}
        onPreviewToggle={togglePreview}
        preview={preview}
        result={shown}
        waitUntil={waiting ? reportAfter : null}
      />
    </Dialog>
  )
}

/** Renders the component again once until (ms) has passed. */
function useRenderWhenPassed(until: number | null) {
  const [renders, setRenders] = useState(0)
  useEffect(() => {
    if (until === null) return
    const left = until - Date.now()
    if (left <= 0) return
    const timer = window.setTimeout(() => setRenders((n) => n + 1), left)
    return () => window.clearTimeout(timer)
  }, [until, renders])
}

/** The report's form as it stands: the text, the logs switch and preview, the outcome. */
export function ReportProblemForm({
  text,
  onText,
  withLogs,
  onWithLogs,
  previewOpen,
  onPreviewToggle,
  preview,
  result,
  waitUntil,
}: {
  text: string
  onText: (next: string) => void
  withLogs: boolean
  onWithLogs: (next: boolean) => void
  previewOpen: boolean
  onPreviewToggle: (open: boolean) => void
  preview: Preview
  result: main.MikanActionResult | null
  /** Until when (ms) the panel takes no report; null: it takes one now. */
  waitUntil: number | null
}) {
  const { t, i18n } = useTranslation()
  return (
    <div className="acReport">
      <p className="acDialogText">{t('mikanAccount.report.lead')}</p>
      <TextField
        multiline
        rows={6}
        label={t('mikanAccount.report.text')}
        placeholder={t('mikanAccount.report.placeholder')}
        value={text}
        onChange={(next) => onText(limitReportText(next))}
        hint={t('mikanAccount.report.counter', {
          length: reportTextLength(text),
          max: REPORT_TEXT_MAX,
        })}
      />
      <label className="acCheckRow">
        <Checkbox
          checked={withLogs}
          onChange={onWithLogs}
          label={t('mikanAccount.report.attachLogs')}
        />
        <span>{t('mikanAccount.report.attachLogs')}</span>
      </label>
      {withLogs ? (
        <Expansion
          icon="logs"
          header={t('mikanAccount.report.preview')}
          open={previewOpen}
          onToggle={onPreviewToggle}
        >
          <ReportPreview preview={preview} />
        </Expansion>
      ) : null}
      {waitUntil !== null ? (
        <ReportWait until={waitUntil} />
      ) : result?.ok ? (
        <p className="acNotice" role="status">
          {t('mikanAccount.report.sent', { id: result.reportId ?? 0 })}
        </p>
      ) : result ? (
        <p className="inlineError" role="alert">
          {mikanCodeText(t, result.code ?? '', i18n.language, result)}
        </p>
      ) : null}
    </div>
  )
}

/**
 * How long the panel's wait still lasts, counted down: only this line renders
 * again every WAIT_TICK_MS, not the form and its logs.
 */
function ReportWait({ until }: { until: number }) {
  const { t, i18n } = useTranslation()
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), WAIT_TICK_MS)
    return () => window.clearInterval(timer)
  }, [])
  // At least a second: the line goes once the dialog sees the wait over.
  const retryAfter = Math.max(1, reportWaitLeft(until, now))
  return (
    <p className="inlineError" role="alert">
      {mikanCodeText(t, 'report_later', i18n.language, { retryAfter })}
    </p>
  )
}

function ReportPreview({ preview }: { preview: Preview }) {
  const { t } = useTranslation()
  if (preview === null || preview === 'loading')
    return <p className="acMuted">{t('mikanAccount.report.previewLoading')}</p>
  if (preview === 'failed')
    return <p className="acMuted">{t('mikanAccount.errors.failed')}</p>
  return (
    <div className="acReportPreview">
      <pre className="acReportLogs mono">{preview.logs}</pre>
      <p className="acMuted">
        {formatBytesSmart(preview.bytes)}
        {preview.cut ? ` · ${t('mikanAccount.report.previewCut')}` : ''}
      </p>
    </div>
  )
}
