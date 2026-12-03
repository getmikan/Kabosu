import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { SetReachReportsEnabled } from '../../api/mikan'
import type { main } from '../../api/models'
import { GetDesktopPrefs } from '../../api/prefs'
import { SwitchRow } from '../../ui/M3'
import { MaterialSymbol } from '../MaterialSymbol'

/** Prefs without the key keep the default: on. */
const reachReportsOn = (prefs?: main.DesktopPrefs | null) =>
  prefs?.privacy?.reachReports !== false

/**
 * What Kabosu tells a mikan panel (Settings → Profiles & data): the switch of
 * the reach reports (mikan #304, prefs privacy.reachReports, on by default)
 * and what each report holds and never holds. Every user sees it, so that it
 * is known before a subscription from a mikan panel is added.
 */
export function MikanPrivacyCard() {
  const { t } = useTranslation()
  const [on, setOn] = useState(true)
  const [saving, setSaving] = useState(false)

  useEffect(() => {
    let cancelled = false
    void GetDesktopPrefs().then((prefs) => {
      if (!cancelled) setOn(reachReportsOn(prefs))
    })
    return () => {
      cancelled = true
    }
  }, [])

  // The switch moves at once; a save that fails puts it back.
  const toggle = (next: boolean) => {
    setSaving(true)
    setOn(next)
    void SetReachReportsEnabled(next)
      .then((prefs) => setOn(reachReportsOn(prefs)))
      .catch(() => setOn(!next))
      .finally(() => setSaving(false))
  }

  return (
    <section className="stCard">
      <h3 className="stCardTitle">
        <span className="stIcon" aria-hidden>
          <MaterialSymbol name="dns" />
        </span>
        {t('mikanReach.title')}
      </h3>
      <p className="stCardLead">{t('mikanReach.lead')}</p>
      <SwitchRow
        label={t('mikanReach.toggle')}
        description={t('mikanReach.toggleHint')}
        checked={on}
        disabled={saving}
        onChange={toggle}
      />
      <p className="stHint">{t('mikanReach.sends')}</p>
      <p className="stHint">{t('mikanReach.never')}</p>
      <p className="stHint">{t('mikanReach.when')}</p>
      <p className="stHint">{t('mikanReach.changes')}</p>
      <p className="stHint">{t('mikanReach.reports')}</p>
    </section>
  )
}
