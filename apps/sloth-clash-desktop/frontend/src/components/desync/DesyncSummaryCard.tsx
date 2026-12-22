import { useTranslation } from 'react-i18next'

import { useDesyncServices } from '../../hooks/queries/useDesyncServices'
import { useDesyncStatus } from '../../hooks/queries/useDesyncStatus'
import '../../styles/desync.css'
import { Button } from '../../ui/M3'
import { desyncSelectionNames } from '../../utils/desyncStatus'
import { MaterialSymbol } from '../MaterialSymbol'

/**
 * Settings: whether Desync is on for the active profile and what it covers,
 * with a button to the Desync dialog, where its controls live.
 */
export function DesyncSummaryCard({
  connected,
  mode,
  traffic,
  profileId,
  onOpen,
}: {
  connected: boolean
  mode: string
  traffic: string
  /** The active profile: the settings shown are its own. */
  profileId: string
  onOpen: () => void
}) {
  const { t } = useTranslation()
  const { snapshot } = useDesyncStatus({ connected, mode, traffic, profileId })
  const settings = snapshot?.status.settings
  const catalog = useDesyncServices()
  const names = settings ? desyncSelectionNames(t, settings, catalog) : []
  return (
    <section className="stCard dsSummaryCard">
      <div className="stCardHead">
        <h3 className="stCardTitle">
          <span className="stIcon" aria-hidden>
            <MaterialSymbol name="unlock" />
          </span>
          {t('desync.title')}
          <span className="dsBadge" title={t('desync.experimentalHint')}>
            {t('desync.experimental')}
          </span>
        </h3>
      </div>
      <p className="muted stHint">
        {snapshot?.status.desyncOnly
          ? t('desync.leadDesyncOnly')
          : t('desync.lead')}
      </p>
      <dl className="stTunSummary">
        <div className="stTunItem">
          <dt>{t('desync.summary.status')}</dt>
          <dd data-on={settings ? settings.enabled === true : undefined}>
            {!settings
              ? '…'
              : settings.enabled === true
                ? t('common.on')
                : t('common.off')}
          </dd>
        </div>
        <div className="stTunItem">
          <dt>{t('desync.summary.covers')}</dt>
          <dd>
            {!settings
              ? '…'
              : names.length > 0
                ? names.join(', ')
                : t('desync.summary.nothing')}
          </dd>
        </div>
      </dl>
      <div className="stActions">
        <Button variant="tonal" onClick={onOpen}>
          {t('desync.summary.open')}
        </Button>
      </div>
    </section>
  )
}
