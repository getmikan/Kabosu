import { useTranslation } from 'react-i18next'

import '../../styles/desync.css'
import { Button } from '../../ui/M3'
import type { HomeDesyncSummary } from '../../utils/desyncHomeSummary'

/** Home: Desync's services with a dot each; opens the Desync dialog. */
export function DesyncHomeChip({
  summary,
  onOpen,
}: {
  summary: HomeDesyncSummary
  onOpen: () => void
}) {
  const { t } = useTranslation()
  return (
    <Button
      variant="tonal"
      className="homeDesyncChip"
      icon="unlock"
      title={summary.tooltip}
      aria-label={`${t('desync.homeChipAria')}: ${summary.tooltip.split('\n').join('; ')}`}
      onClick={onOpen}
    >
      <span className="dsHomeItems">
        {summary.services.map((s) => (
          <span
            key={s.key}
            className="dsHomeItem dsChip"
            data-tone={s.tone}
            data-service={s.key}
          >
            <span className="dsChipDot" aria-hidden />
            {s.name}
          </span>
        ))}
      </span>
    </Button>
  )
}
