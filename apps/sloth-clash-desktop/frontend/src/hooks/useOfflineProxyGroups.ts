import { useCallback, useEffect, useMemo, useRef, useState } from 'react'

import { GetProfileProxyGroupsBaseline } from '../api/profile'
import { SetProxyNode } from '../api/proxy'
import type { ProxyPick } from '../utils/sections'

const LS_PICKS_PREFIX = 'kabosu.pendingNodes.'

type Picks = Record<string, string>

export type OfflineProxyGroup = {
  name: string
  type: string
  proxies: string[]
  selected: string
  hidden?: boolean
  offline: true
}

// Config group types → the names the core reports at runtime, so the Proxies
// screen renders offline groups exactly like live ones.
const TYPE_NAMES: Record<string, string> = {
  select: 'Selector',
  'url-test': 'URLTest',
  fallback: 'Fallback',
  'load-balance': 'LoadBalance',
  relay: 'Relay',
}

function readPicks(profileId: string): Picks {
  if (!profileId) return {}
  try {
    const raw = localStorage.getItem(LS_PICKS_PREFIX + profileId)
    const parsed = raw ? JSON.parse(raw) : null
    return parsed && typeof parsed === 'object' ? (parsed as Picks) : {}
  } catch {
    return {}
  }
}

/** A pick's key among those already sent to the core: its group and node. */
const pickKey = (group: string, node: string) => `${group}\u0000${node}`

function writePicks(profileId: string, picks: Picks) {
  try {
    localStorage.setItem(LS_PICKS_PREFIX + profileId, JSON.stringify(picks))
  } catch {
    // Storage unavailable: the pick still applies for this session.
  }
}

/**
 * Proxy groups read from the active profile's config while the core is not
 * running, so the user can browse servers and pick one before Connect. The
 * user's last pick per group is remembered per profile and pushed to the core
 * whenever a live group disagrees with it (i.e. right after Connect).
 */
export function useOfflineProxyGroups({
  profileId,
  coreRunning,
  liveGroups,
  onApplied,
  enqueue,
}: {
  profileId: string
  coreRunning: boolean
  liveGroups: any[]
  /** Called after picks were pushed to the core (refresh state). */
  onApplied: () => void
  /** The line the user's own picks reach the core by (serialJobs). */
  enqueue: (job: () => Promise<void>) => Promise<void>
}) {
  const [baseline, setBaseline] = useState<{ id: string; groups: any[] }>({
    id: '',
    groups: [],
  })
  const [stored, setStored] = useState<{ id: string; picks: Picks }>(() => ({
    id: profileId,
    picks: readPicks(profileId),
  }))
  const picks = useMemo(
    () => (stored.id === profileId ? stored.picks : readPicks(profileId)),
    [stored, profileId],
  )
  // The picks as last remembered, for rememberPicks: a pick that reaches the
  // core while another is on its way merges into the latest, not into those
  // of the render it was made in.
  const latestRef = useRef(stored)

  // Load the profile's groups whenever we need them offline. Cheap: the
  // backend reads the cached subscription, not the network.
  useEffect(() => {
    if (!profileId || coreRunning || baseline.id === profileId) return
    let cancelled = false
    void GetProfileProxyGroupsBaseline(profileId)
      .then((peek) => {
        if (!cancelled)
          setBaseline({ id: profileId, groups: peek?.groups ?? [] })
      })
      .catch(() => {
        if (!cancelled) setBaseline({ id: profileId, groups: [] })
      })
    return () => {
      cancelled = true
    }
  }, [profileId, coreRunning, baseline.id])

  const groups = useMemo<OfflineProxyGroup[]>(() => {
    if (baseline.id !== profileId) return []
    return baseline.groups
      .map((g: any) => {
        const name = String(g?.name ?? '').trim()
        const proxies = Array.isArray(g?.proxies)
          ? (g.proxies as unknown[]).map((p) => String(p)).filter(Boolean)
          : []
        const rawType = String(g?.type ?? '')
          .trim()
          .toLowerCase()
        const pick = picks[name]
        return {
          name,
          type: TYPE_NAMES[rawType] ?? (rawType || 'Selector'),
          proxies,
          selected: pick && proxies.includes(pick) ? pick : (proxies[0] ?? ''),
          hidden: g?.hidden === true,
          offline: true as const,
        }
      })
      .filter((g) => g.name && g.proxies.length > 0)
  }, [baseline, profileId, picks])

  // Each pick is pushed at most once per core session, so a group that
  // refuses manual selection (url-test) can never cause a retry loop.
  const attemptedRef = useRef(new Set<string>())
  useEffect(() => {
    if (!coreRunning) attemptedRef.current.clear()
  }, [coreRunning])

  /**
   * Remember the user's picks, the last one per group: offline ones before
   * Connect pushes them, live ones once the core took them, which therefore
   * need no push of their own.
   */
  const rememberPicks = useCallback(
    (made: readonly ProxyPick[]) => {
      if (!profileId) return
      const latest = latestRef.current
      const base = latest.id === profileId ? latest.picks : readPicks(profileId)
      const next = { ...base, ...Object.fromEntries(made) }
      latestRef.current = { id: profileId, picks: next }
      writePicks(profileId, next)
      setStored(latestRef.current)
      if (coreRunning) {
        for (const [group, node] of made)
          attemptedRef.current.add(pickKey(group, node))
      }
    },
    [profileId, coreRunning],
  )

  useEffect(() => {
    if (!profileId || !coreRunning || liveGroups.length === 0) return
    const todo = Object.entries(picks).filter(([group, node]) => {
      const live = liveGroups.find((g: any) => g?.name === group)
      return (
        live &&
        live.type === 'Selector' &&
        live.selected !== node &&
        (live.proxies ?? []).includes(node) &&
        !attemptedRef.current.has(pickKey(group, node))
      )
    })
    if (todo.length === 0) return
    for (const [group, node] of todo) {
      attemptedRef.current.add(pickKey(group, node))
    }
    // In line with the user's own picks: one made at Connect lands after these.
    void enqueue(async () => {
      for (const [group, node] of todo) {
        try {
          await SetProxyNode(group, node)
        } catch {
          // The core keeps its own choice; the next pick retries.
        }
      }
      onApplied()
    })
  }, [profileId, coreRunning, liveGroups, picks, onApplied, enqueue])

  return { groups, rememberPicks }
}
