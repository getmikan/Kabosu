import { AnimatePresence, motion } from 'motion/react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { main } from '../api/models'
import { GetAppRouting } from '../api/routes'
import { FlagMark } from '../components/FlagMark'
import { MaterialSymbol } from '../components/MaterialSymbol'
import { RouteDialog, type RoutePrefill } from '../components/RouteDialog'
import type { ConnectionsOverview } from '../types/app'
import {
  Button,
  Expansion,
  IconButton,
  Progress,
  Shape,
  TextField,
} from '../ui/M3'
import { formatBytesSmart } from '../utils/format'
import {
  extractNodeFlagIso,
  proxyNodeLabelBesideFlag,
} from '../utils/proxyNames'
import {
  baseDomain,
  parseRouteEntry,
  type ProxyGroupLike,
  routableServers,
} from '../utils/routes'

import '../styles/connections.css'

type ConnectionRow = NonNullable<ConnectionsOverview['connections']>[number]

const SPRING = { type: 'spring', stiffness: 420, damping: 34 } as const

export function ConnectionsPage({
  overview,
  filtered,
  busy,
  search,
  onSearchChange,
  onRefresh,
  onCloseAll,
  onClose,
  proxyGroups,
}: {
  overview: ConnectionsOverview | null
  filtered: ConnectionRow[]
  busy: boolean
  search: string
  onSearchChange: (next: string) => void
  onRefresh: () => void
  onCloseAll: () => void
  /** Close the given connections: one row, or every row the search shows. */
  onClose: (ids: string[]) => Promise<unknown> | void
  proxyGroups: ProxyGroupLike[]
}) {
  const { t } = useTranslation()
  // Ids whose close is in flight: their buttons stay disabled until the core
  // answered and the list was refetched, so a double click sends one DELETE.
  const [closing, setClosing] = useState<ReadonlySet<string>>(() => new Set())
  const closeIds = async (ids: string[]) => {
    const fresh = ids.filter((id) => !closing.has(id))
    if (!fresh.length) return
    setClosing((current) => new Set([...current, ...fresh]))
    try {
      await onClose(fresh)
    } finally {
      setClosing((current) => {
        const next = new Set(current)
        for (const id of fresh) next.delete(id)
        return next
      })
    }
  }
  const totalCount = overview?.connections?.length ?? 0
  const searching = search.trim() !== ''
  const canCloseShown =
    searching && filtered.length > 0 && filtered.length < totalCount
  const closingShown =
    canCloseShown && filtered.every((row) => closing.has(row.id))
  const [routing, setRouting] = useState<{
    settings: main.AppRoutingSettings
    prefill: RoutePrefill
  } | null>(null)
  const servers = useMemo(() => routableServers(proxyGroups), [proxyGroups])

  // From a connection to a route for its site; its program is a click away.
  const routeConnection = async (row: ConnectionRow) => {
    const meta = row.metadata || {}
    const host = String(meta.host || meta.destinationIP || '').trim()
    const site = host ? parseRouteEntry(baseDomain(host)) : null
    setRouting({
      settings: await GetAppRouting(),
      prefill: {
        sites: site ? [site.value] : [],
        app: String(meta.process || '').trim() || undefined,
      },
    })
  }

  const groups = useMemo(() => {
    const result = new Map<
      string,
      { name: string; rows: ConnectionRow[]; up: number; down: number }
    >()
    for (const row of filtered) {
      const raw = String(row.metadata?.process || '').trim()
      const name = raw
        ? raw.split(/[\\/]/).at(-1) || raw
        : t('ui.connections.direct')
      const group = result.get(name) || { name, rows: [], up: 0, down: 0 }
      group.rows.push(row)
      group.up += Number(row.upload || 0)
      group.down += Number(row.download || 0)
      result.set(name, group)
    }
    return [...result.values()].sort((a, b) => a.name.localeCompare(b.name))
  }, [filtered, t])
  const maxTraffic = useMemo(
    () => Math.max(1, ...groups.map((g) => g.up + g.down)),
    [groups],
  )
  return (
    <div className="page cnPage">
      <div className="cnToolbar">
        <span className="cnCount">
          <span className="cnLiveDot" aria-hidden="true" />
          {t('expressive.processes')} <strong>{groups.length}</strong>
        </span>
        <TextField
          className="cnSearch"
          value={search}
          onChange={onSearchChange}
          placeholder={t('ui.connections.searchPlaceholder')}
          ariaLabel={t('ui.connections.searchPlaceholder')}
          leadingIcon="search"
        />
        <div className="cnTotals">
          <span className="cnTotal" data-dir="up">
            ↑ {formatBytesSmart(Number(overview?.uploadTotal || 0))}
          </span>
          <span className="cnTotal" data-dir="down">
            ↓ {formatBytesSmart(Number(overview?.downloadTotal || 0))}
          </span>
        </div>
        <IconButton
          icon="refresh"
          label={t('ui.connections.refresh')}
          disabled={busy}
          onClick={onRefresh}
        />
        {canCloseShown ? (
          <Button
            variant="tonal"
            disabled={closingShown}
            onClick={() => void closeIds(filtered.map((row) => row.id))}
          >
            {t('ui.connections.closeShown', { count: filtered.length })}
          </Button>
        ) : null}
        <Button variant="tonal" disabled={!totalCount} onClick={onCloseAll}>
          {t('ui.connections.closeAll')}
        </Button>
      </div>
      {overview?.lastError ? (
        <div className="inlineError" role="alert">
          <p>{overview.lastError}</p>
        </div>
      ) : null}
      <div className="cnGroups">
        <AnimatePresence initial={false}>
          {groups.map((group) => (
            <motion.div
              key={group.name}
              layout="position"
              initial={{ opacity: 0, y: 12, scale: 0.98 }}
              animate={{ opacity: 1, y: 0, scale: 1 }}
              exit={{ opacity: 0, scale: 0.96 }}
              transition={SPRING}
            >
              <Expansion
                className="cnGroup"
                header={
                  <span className="cnGroupHead">
                    <span className="cnGroupIcon">
                      <MaterialSymbol name="devices" />
                    </span>
                    <span className="cnGroupText">
                      <span className="cnGroupName">
                        <strong>{group.name}</strong>
                        <span className="cnGroupCount">
                          {group.rows.length}
                        </span>
                      </span>
                      <span className="cnGroupBytes">
                        ↑ {formatBytesSmart(group.up)} · ↓{' '}
                        {formatBytesSmart(group.down)}
                      </span>
                    </span>
                    <span className="cnGroupBar">
                      <Progress
                        wavy={false}
                        value={group.up + group.down}
                        max={maxTraffic}
                        ariaLabel={group.name}
                      />
                    </span>
                  </span>
                }
              >
                <div className="cnRows">
                  <AnimatePresence initial={false}>
                    {group.rows.map((row) => {
                      const meta = row.metadata || {}
                      const node = row.chains?.[0] || ''
                      return (
                        <motion.article
                          className="cnRow"
                          key={row.id}
                          layout="position"
                          initial={{ opacity: 0, x: -12 }}
                          animate={{ opacity: 1, x: 0 }}
                          exit={{ opacity: 0, x: 12 }}
                          transition={SPRING}
                        >
                          <div className="cnRowMain">
                            <strong>
                              {meta.host || meta.destinationIP || '—'}
                              {meta.destinationPort
                                ? `:${meta.destinationPort}`
                                : ''}
                            </strong>
                            <span className="cnRowBytes">
                              ↑ {formatBytesSmart(Number(row.upload || 0))} ↓{' '}
                              {formatBytesSmart(Number(row.download || 0))}
                            </span>
                            <span className="cnRowActions">
                              <IconButton
                                icon="altRoute"
                                label={t('ui.connections.route')}
                                onClick={() => void routeConnection(row)}
                              />
                              <IconButton
                                icon="close"
                                label={t('ui.connections.close')}
                                disabled={closing.has(row.id)}
                                onClick={() => void closeIds([row.id])}
                              />
                            </span>
                          </div>
                          <div className="cnRowMeta">
                            <span>{meta.network || meta.type || '—'}</span>
                            <span>{row.rulePayload || row.rule || '—'}</span>
                            {node ? (
                              <span
                                className="cnNodeChip"
                                title={[...(row.chains || [])]
                                  .reverse()
                                  .join(' → ')}
                              >
                                <FlagMark
                                  iso2={extractNodeFlagIso(node)}
                                  width={16}
                                  height={12}
                                />
                                {proxyNodeLabelBesideFlag(node)}
                              </span>
                            ) : null}
                          </div>
                        </motion.article>
                      )
                    })}
                  </AnimatePresence>
                </div>
              </Expansion>
            </motion.div>
          ))}
        </AnimatePresence>
      </div>
      {!groups.length ? (
        <div className="emptyState">
          <Shape name="soft-burst" />
          <strong>{t('expressive.emptyConnections')}</strong>
          <p>{t('ui.proxies.connectFirst')}</p>
        </div>
      ) : null}
      {routing ? (
        <RouteDialog
          prefill={routing.prefill}
          settings={routing.settings}
          servers={servers}
          onClose={() => setRouting(null)}
          onSaved={() => setRouting(null)}
          onSettingsChange={(settings) =>
            setRouting((current) => current && { ...current, settings })
          }
        />
      ) : null}
    </div>
  )
}
