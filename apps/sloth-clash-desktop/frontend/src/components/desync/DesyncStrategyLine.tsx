import { useTranslation } from 'react-i18next'

import { useDesyncCapabilities } from '../../hooks/queries/useDesyncCapabilities'
import type { DesyncPhaseView } from '../../utils/desyncStatus'
import { desyncStrategyLabel } from '../../utils/desyncStrategy'

/**
 * Under a status line: the strategy calibration chose for it, in plain words
 * ("Strategy: Split the TLS record, variant 2 · chosen automatically").
 * Nothing while calibration has not settled or the route uses none.
 */
export function DesyncStrategyLine({
  view,
  voice = false,
}: {
  view: DesyncPhaseView
  /** The Discord voice line ("Voice strategy: …"). */
  voice?: boolean
}) {
  const { t } = useTranslation()
  const caps = useDesyncCapabilities()
  const label = desyncStrategyLabel(t, view, caps?.strategies ?? [])
  if (!label) return null
  // An app rule cannot be tested: it uses the catalog's default strategy.
  const how = t(
    view.phase === 'fixed'
      ? 'desync.strategy.catalogDefault'
      : 'desync.strategy.automatic',
  )
  const strategy = label.strategy ? `${label.text} · ${how}` : label.text
  return (
    <span
      className="dsStrategy"
      data-strategy={label.strategy?.id ?? ''}
      title={label.strategy?.description || undefined}
    >
      {t(voice ? 'desync.strategy.voiceLine' : 'desync.strategy.line', {
        strategy,
      })}
    </span>
  )
}
