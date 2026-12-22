import type { TFunction } from 'i18next'

import type { DesyncService } from '../api/desync'

import {
  type DesyncContext,
  type DesyncSnapshot,
  type DesyncTone,
  desyncBuiltinTone,
  desyncBuiltinViews,
  desyncCustomTone,
  desyncCustomViews,
  desyncServiceViews,
} from './desyncStatus'

/** What Desync covers on Home: one item per service, its tone. */
export type HomeDesyncSummary = {
  services: { key: string; name: string; tone: DesyncTone }[]
  /** Every line's status, one per line, for the tooltip. */
  tooltip: string
}

/**
 * The Home summary of Desync: null while it is off, covers nothing or has
 * not loaded. Each switched-on service is an item; all own rules share one
 * ("My rules 3") with their combined tone.
 */
export function homeDesyncSummary(
  t: TFunction,
  snapshot: DesyncSnapshot | null,
  catalog: DesyncService[],
  ctx: DesyncContext,
): HomeDesyncSummary | null {
  if (!snapshot || snapshot.status.settings.enabled !== true) return null
  const builtins = desyncBuiltinViews(snapshot, ctx).filter((v) => v.checked)
  const popular = desyncServiceViews(snapshot, ctx, catalog).filter(
    (v) => v.checked,
  )
  const custom = desyncCustomViews(snapshot, ctx).filter((v) => v.checked)
  if (builtins.length === 0 && popular.length === 0 && custom.length === 0)
    return null
  const phaseText = (v: { phase: string; attempt: number; total: number }) =>
    t(`desync.phase.${v.phase}`, { attempt: v.attempt, total: v.total })
  const lines: string[] = []
  for (const v of builtins) {
    lines.push(`${v.name}: ${phaseText(v.status)}`)
    if (v.voice) lines.push(`${t('desync.voice')}: ${phaseText(v.voice)}`)
  }
  for (const v of popular) lines.push(`${v.name}: ${phaseText(v.status)}`)
  for (const v of custom) lines.push(`${v.domain}: ${phaseText(v.status)}`)
  const services: HomeDesyncSummary['services'] = builtins.map((v) => ({
    key: v.key,
    name: v.name,
    tone: desyncBuiltinTone(v),
  }))
  for (const v of popular)
    services.push({ key: `service:${v.id}`, name: v.name, tone: v.status.tone })
  if (custom.length > 0)
    services.push({
      key: 'custom',
      name: t('desync.custom.homeItem', { count: custom.length }),
      tone: desyncCustomTone(custom),
    })
  return { services, tooltip: lines.join('\n') }
}
