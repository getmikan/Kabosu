import type { TFunction } from 'i18next'

import type { companion } from '../api/models'

// Pure helpers of the paired-device page (components/DeviceRemote.tsx).

export type TFn = TFunction

/** Tabs in display order; each shows only when the agent advertises its capability. */
export const REMOTE_TABS = [
  'proxies',
  'mode',
  'profiles',
  'providers',
  'connections',
  'traffic',
  'logs',
  'settings',
  'actions',
] as const
export type RemoteTab = (typeof REMOTE_TABS)[number]

export const LOG_LEVELS = ['error', 'warning', 'info', 'debug']
export const TRAFFIC_POINTS = 60
export const STREAM_LOG_CAP = 500

/** Tabs the agent supports, in display order. */
export function remoteTabs(capabilities: readonly string[]): RemoteTab[] {
  const caps = new Set(capabilities)
  return REMOTE_TABS.filter((x) => caps.has(x))
}

/** Agent errors read "[code] message" (companion.RemoteError). */
export function remoteErrorText(e: unknown, t: TFn): string {
  const raw =
    String((e as { message?: string })?.message ?? e ?? '').trim() ||
    'unknown error'
  const m = raw.match(/^\[([a-z_]+)\]\s*([\s\S]*)$/)
  if (!m) return raw
  const label = t(`ui.devices.remote.err.${m[1]}`, { defaultValue: m[1] })
  return m[2] ? `${label}: ${m[2]}` : label
}

function severity(level: string): number {
  const i = LOG_LEVELS.indexOf(level)
  return i < 0 ? LOG_LEVELS.length : i
}

/**
 * The fetched log tail plus the streamed lines that came after it, at or above
 * level, capped. Streamed lines older than the tail are already in it.
 */
export function mergeLogLines(
  fetched: companion.LogLineView[],
  streamed: companion.LogLineView[],
  level: string,
): companion.LogLineView[] {
  const max = severity(level)
  const lastTime = fetched.length ? fetched[fetched.length - 1].time : 0
  return [
    ...fetched,
    ...streamed.filter((l) => l.time > lastTime && severity(l.level) <= max),
  ].slice(-STREAM_LOG_CAP)
}

/** SVG polyline points for a 100x40 chart, scaled to the larger direction. */
export function trafficPolyline(
  points: companion.TrafficView[],
  pick: (p: companion.TrafficView) => number,
): string {
  const max = Math.max(1, ...points.map((p) => Math.max(p.up, p.down)))
  return points
    .map(
      (p, i) =>
        `${(i / Math.max(1, TRAFFIC_POINTS - 1)) * 100},${40 - (pick(p) / max) * 38}`,
    )
    .join(' ')
}
