import { AnimatePresence, motion } from 'motion/react'
import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { main } from '../api/models'
import {
  CheckCustomProxies,
  DeleteCustomProxy,
  DeleteRoute,
  GetAppRouting,
  MoveRoute,
  SetRouteEnabled,
} from '../api/routes'
import { CustomProxyDialog } from '../components/CustomProxyDialog'
import { MaterialSymbol } from '../components/MaterialSymbol'
import { RouteDialog } from '../components/RouteDialog'
import { RouteEntryChip } from '../components/RouteEntryChip'
import {
  Button,
  Card,
  Dialog,
  IconButton,
  Shape,
  Skeleton,
  Switch,
} from '../ui/M3'
import { proxyTypeLabel } from '../utils/proxyUrl'
import {
  appEntry,
  entryKey,
  type ProxyGroupLike,
  routableServers,
  routeTitle,
  siteEntry,
} from '../utils/routes'

import '../styles/routes.css'

/** A long route shows this many entries, the rest as a count. */
const VISIBLE_ENTRIES = 6

/** Not problems: a setting got turned on for the routes. */
const NOTE_ISSUES = new Set(['processLookupOn', 'snifferOn'])

const SPRING = { type: 'spring', stiffness: 420, damping: 34 } as const

function errText(e: unknown): string {
  const m = (e as { message?: string })?.message
  return String(m ?? e ?? '').trim()
}

/** What a route matches: apps, and with "only" the sites inside them. */
function RouteEntries({ route }: { route: main.Route }) {
  const { t } = useTranslation()
  const apps = (route.apps ?? []).map(appEntry)
  const sites = (route.sites ?? []).map(siteEntry)
  const total = apps.length + sites.length
  const shownApps = apps.slice(0, VISIBLE_ENTRIES)
  const shownSites = sites.slice(0, VISIBLE_ENTRIES - shownApps.length)
  return (
    <div className="rtEntries">
      {shownApps.map((entry) => (
        <RouteEntryChip key={entryKey(entry)} entry={entry} />
      ))}
      {route.sitesInApps ? (
        <span className="rtOnlyIn">{t('ui.routes.onlyIn')}</span>
      ) : null}
      {shownSites.map((entry) => (
        <RouteEntryChip key={entryKey(entry)} entry={entry} />
      ))}
      {total > VISIBLE_ENTRIES ? (
        <span className="rtPill">
          {t('ui.routes.more', { count: total - VISIBLE_ENTRIES })}
        </span>
      ) : null}
    </div>
  )
}

export function RoutesPage({
  appRouting,
  proxyGroups,
  traffic,
}: {
  appRouting?: main.AppRoutingState
  proxyGroups: ProxyGroupLike[]
  traffic: string
}) {
  const { t } = useTranslation()
  const [settings, setSettings] = useState<main.AppRoutingSettings | null>(null)
  const [error, setError] = useState('')
  const [checking, setChecking] = useState(false)
  const [proxyDialog, setProxyDialog] = useState<{
    proxy?: main.CustomProxy
  } | null>(null)
  const [routeDialog, setRouteDialog] = useState<{
    route?: main.Route
  } | null>(null)
  const [deleting, setDeleting] = useState<main.CustomProxy | null>(null)
  const [busyId, setBusyId] = useState('')

  useEffect(() => {
    let alive = true
    GetAppRouting()
      .then((s) => alive && setSettings(s))
      .catch((e) => alive && setError(errText(e)))
    return () => {
      alive = false
    }
  }, [])

  const proxies = useMemo(() => settings?.proxies ?? [], [settings])
  const routes = useMemo(() => settings?.routes ?? [], [settings])
  const servers = useMemo(() => routableServers(proxyGroups), [proxyGroups])
  const down = useMemo(
    () => new Map((appRouting?.down ?? []).map((d) => [d.id, d])),
    [appRouting?.down],
  )
  const issues = useMemo(() => appRouting?.issues ?? [], [appRouting?.issues])
  const problems = useMemo(
    () => issues.filter((i) => !NOTE_ISSUES.has(i.kind)),
    [issues],
  )
  const notes = useMemo(
    () => issues.filter((i) => NOTE_ISSUES.has(i.kind)),
    [issues],
  )
  const blocked = useMemo(() => {
    const set = new Set<string>()
    for (const issue of issues) if (issue.routeId) set.add(issue.routeId)
    for (const d of appRouting?.down ?? [])
      for (const r of routes) {
        if (r.target === `proxy:${d.id}`) set.add(r.id)
      }
    return set
  }, [issues, appRouting?.down, routes])

  const targetLabel = (target: string) => {
    if (target === 'direct') return t('ui.routes.targetDirect')
    if (target === 'reject') return t('ui.routes.targetReject')
    if (target.startsWith('proxy:')) {
      return (
        proxies.find((p) => `proxy:${p.id}` === target)?.name ?? target.slice(6)
      )
    }
    return target.replace(/^server:/, '')
  }

  const issueText = (issue: main.AppRoutingIssue) =>
    t(`ui.routes.issues.${issue.kind}`, {
      proxy: issue.proxy,
      route: issue.route,
      server: issue.server,
      site: issue.site,
    })

  const run = async (
    id: string,
    fn: () => Promise<main.AppRoutingSettings>,
  ) => {
    setBusyId(id)
    setError('')
    try {
      setSettings(await fn())
    } catch (e) {
      setError(errText(e) || t('ui.routes.saveFailed'))
    } finally {
      setBusyId('')
    }
  }

  const check = async () => {
    setChecking(true)
    try {
      await CheckCustomProxies()
    } finally {
      setChecking(false)
    }
  }

  const routesTo = (proxy: main.CustomProxy) =>
    routes.filter((r) => r.target === `proxy:${proxy.id}`)

  return (
    <div className="page rtPage">
      <h2 className="srOnly">{t('ui.routes.title')}</h2>
      <p className="pageLead">{t('ui.routes.lead')}</p>
      {traffic !== 'tun' && routes.some((r) => r.apps?.length) ? (
        <p className="rtNote">{t('ui.routes.tunHint')}</p>
      ) : null}

      {error ? (
        <div className="inlineError" role="alert">
          <p>{error}</p>
        </div>
      ) : null}
      {problems.length ? (
        <div className="inlineError" role="alert">
          <ul className="rtIssues">
            {problems.map((issue) => (
              <li
                key={`${issue.kind}:${issue.proxy}:${issue.routeId}:${issue.server}:${issue.site}`}
              >
                {issueText(issue)}
              </li>
            ))}
          </ul>
        </div>
      ) : null}
      {notes.map((issue) => (
        <p key={issue.kind} className="rtNote" role="status">
          {issueText(issue)}
        </p>
      ))}

      <Card variant="filled">
        <section className="rtSection" aria-labelledby="rtRoutesTitle">
          <div className="rtSectionHead">
            <div className="rtSectionText">
              <h3 id="rtRoutesTitle">{t('ui.routes.routesTitle')}</h3>
              {routes.length > 1 ? (
                <p className="rtMuted">{t('ui.routes.routesHint')}</p>
              ) : null}
            </div>
            <Button
              variant="tonal"
              icon="add"
              disabled={!settings}
              onClick={() => setRouteDialog({})}
            >
              {t('ui.routes.addRoute')}
            </Button>
          </div>
          {!settings ? (
            <div className="rtRows" aria-busy="true">
              <Skeleton className="rtSkeletonRow" />
              <Skeleton className="rtSkeletonRow" />
            </div>
          ) : routes.length === 0 ? (
            <div className="emptyState rtEmpty">
              <Shape name="flower" />
              <p>{t('ui.routes.routesEmpty')}</p>
            </div>
          ) : (
            <ul className="rtRows">
              <AnimatePresence initial={false}>
                {routes.map((r, i) => (
                  <motion.li
                    key={r.id}
                    className="rtRow"
                    data-error={blocked.has(r.id) || undefined}
                    data-off={r.disabled || undefined}
                    layout="position"
                    initial={{ opacity: 0, y: 8 }}
                    animate={{ opacity: 1, y: 0 }}
                    exit={{ opacity: 0, scale: 0.97 }}
                    transition={SPRING}
                  >
                    <Switch
                      checked={!r.disabled}
                      disabled={busyId === r.id}
                      label={`${t('ui.routes.routeEnabled')}: ${routeTitle(r)}`}
                      onChange={(on) =>
                        void run(r.id, () => SetRouteEnabled(r.id, on))
                      }
                    />
                    <div className="rtRowMain">
                      <RouteEntries route={r} />
                    </div>
                    <span className="rtArrow" aria-hidden>
                      <MaterialSymbol name="arrowForward" />
                    </span>
                    <span
                      className="rtPill rtTarget"
                      data-kind={r.target.split(':')[0]}
                      title={targetLabel(r.target)}
                    >
                      {targetLabel(r.target)}
                    </span>
                    <div className="rtActions">
                      <IconButton
                        icon="arrowUp"
                        label={t('ui.routes.moveUp')}
                        disabled={i === 0 || busyId === r.id}
                        onClick={() =>
                          void run(r.id, () => MoveRoute(r.id, -1))
                        }
                      />
                      <IconButton
                        icon="arrowDown"
                        label={t('ui.routes.moveDown')}
                        disabled={i === routes.length - 1 || busyId === r.id}
                        onClick={() => void run(r.id, () => MoveRoute(r.id, 1))}
                      />
                      <IconButton
                        icon="edit"
                        label={t('ui.routes.edit')}
                        onClick={() => setRouteDialog({ route: r })}
                      />
                      <IconButton
                        icon="delete"
                        label={t('common.delete')}
                        disabled={busyId === r.id}
                        onClick={() => void run(r.id, () => DeleteRoute(r.id))}
                      />
                    </div>
                  </motion.li>
                ))}
              </AnimatePresence>
            </ul>
          )}
        </section>
      </Card>

      <Card variant="filled">
        <section className="rtSection" aria-labelledby="rtProxiesTitle">
          <div className="rtSectionHead">
            <div className="rtSectionText">
              <h3 id="rtProxiesTitle">{t('ui.routes.proxiesTitle')}</h3>
            </div>
            {proxies.length ? (
              <Button
                variant="text"
                icon="refresh"
                busy={checking}
                onClick={() => void check()}
              >
                {t('ui.routes.check')}
              </Button>
            ) : null}
            <Button
              variant="tonal"
              icon="add"
              disabled={!settings}
              onClick={() => setProxyDialog({})}
            >
              {t('ui.routes.addProxy')}
            </Button>
          </div>
          {!settings ? (
            <div className="rtRows" aria-busy="true">
              <Skeleton className="rtSkeletonRow" />
            </div>
          ) : proxies.length === 0 ? (
            <div className="emptyState rtEmpty">
              <Shape name="flower" />
              <p>{t('ui.routes.proxiesEmpty')}</p>
            </div>
          ) : (
            <ul className="rtRows">
              {proxies.map((p) => {
                const failed = down.get(p.id)
                const delay = appRouting?.delays?.[p.id]
                return (
                  <li
                    key={p.id}
                    className="rtRow"
                    data-error={failed ? true : undefined}
                  >
                    <div className="rtRowMain">
                      <span className="rtRowTitle">{p.name}</span>
                      <span className="rtRowMeta">
                        <span className="rtPill">{proxyTypeLabel(p.type)}</span>
                        <span className="rtMono">
                          {p.server}:{p.port}
                        </span>
                        <span className="rtPill">
                          {p.viaVpn === false
                            ? t('ui.routes.direct')
                            : t('ui.routes.viaVpn')}
                        </span>
                        {delay && !failed ? (
                          <span className="rtPill" data-kind="ok">
                            {t('ui.routes.delay', { ms: delay })}
                          </span>
                        ) : null}
                      </span>
                      {failed ? (
                        <span className="rtRowError" role="status">
                          {t('ui.routes.down', { error: failed.error })}
                        </span>
                      ) : null}
                    </div>
                    <div className="rtActions">
                      <IconButton
                        icon="edit"
                        label={t('ui.routes.edit')}
                        onClick={() => setProxyDialog({ proxy: p })}
                      />
                      <IconButton
                        icon="delete"
                        label={t('common.delete')}
                        disabled={busyId === p.id}
                        onClick={() => setDeleting(p)}
                      />
                    </div>
                  </li>
                )
              })}
            </ul>
          )}
        </section>
      </Card>

      {proxyDialog ? (
        <CustomProxyDialog
          proxy={proxyDialog.proxy}
          onClose={() => setProxyDialog(null)}
          onChange={setSettings}
          onSaved={(next) => {
            setSettings(next)
            setProxyDialog(null)
          }}
        />
      ) : null}
      {routeDialog && settings ? (
        <RouteDialog
          route={routeDialog.route}
          settings={settings}
          servers={servers}
          onClose={() => setRouteDialog(null)}
          onSaved={(next) => {
            setSettings(next)
            setRouteDialog(null)
          }}
          onSettingsChange={setSettings}
        />
      ) : null}
      <Dialog
        open={deleting !== null}
        onClose={() => setDeleting(null)}
        title={t('ui.routes.deleteProxyTitle', { name: deleting?.name ?? '' })}
        actions={
          <>
            <Button variant="text" onClick={() => setDeleting(null)}>
              {t('common.cancel')}
            </Button>
            <Button
              onClick={() => {
                const p = deleting
                setDeleting(null)
                if (p) void run(p.id, () => DeleteCustomProxy(p.id))
              }}
            >
              {t('common.delete')}
            </Button>
          </>
        }
      >
        <p>
          {deleting && routesTo(deleting).length
            ? t('ui.routes.deleteProxyRoutes', {
                routes: routesTo(deleting).map(routeTitle).join(', '),
              })
            : t('ui.routes.deleteProxyBody')}
        </p>
      </Dialog>
    </div>
  )
}
