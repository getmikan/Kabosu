import { useTranslation } from 'react-i18next'

import type { DesyncPhaseView } from '../../utils/desyncStatus'

/** A status line: a toned dot plus the phase text. */
export function DesyncStatusChip({
  view,
  prefix,
}: {
  view: DesyncPhaseView
  /** Names the line, e.g. "Discord voice". */
  prefix?: string
}) {
  const { t } = useTranslation()
  const text = t(`desync.phase.${view.phase}`, {
    attempt: view.attempt,
    total: view.total,
  })
  return (
    <span
      className="dsChip"
      data-tone={view.tone}
      data-phase={view.phase}
      role="status"
    >
      <span className="dsChipDot" aria-hidden />
      <span className="dsChipText">{prefix ? `${prefix}: ${text}` : text}</span>
    </span>
  )
}
