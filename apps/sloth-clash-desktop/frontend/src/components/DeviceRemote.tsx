import { AnimatePresence, motion } from 'motion/react'
import {
  type ReactNode,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from 'react'
import { useTranslation } from 'react-i18next'

import {
  CompanionActions,
  CompanionCloseConnections,
  CompanionConnections,
  CompanionDeleteProfile,
  CompanionHealthCheckProvider,
  CompanionLogs,
  CompanionMode,
  CompanionPower,
  CompanionProfiles,
  CompanionProviders,
  CompanionProxies,
  CompanionRename,
  CompanionRunAction,
  CompanionSelectProfile,
  CompanionSelectProxy,
  CompanionSetMode,
  CompanionSetSetting,
  CompanionSettings,
  CompanionShareSubscription,
  CompanionStatus,
  CompanionTestDelay,
  CompanionTraffic,
  CompanionUnfixProxy,
  CompanionUnpair,
  CompanionUnwatchDevice,
  CompanionUpdateProfile,
  CompanionUpdateProvider,
  CompanionWatchDevice,
} from '../api/companion'
import type { companion } from '../api/models'
import { EventsOn } from '../api/runtime'
import {
  Button,
  Dialog,
  FilterChip,
  IconButton,
  Segmented,
  Select,
  Skeleton,
  Switch,
  TextField,
} from '../ui/M3'
import {
  LOG_LEVELS,
  mergeLogLines,
  type RemoteTab,
  remoteErrorText,
  remoteTabs,
  STREAM_LOG_CAP,
  type TFn,
  TRAFFIC_POINTS,
  trafficPolyline,
} from '../utils/deviceRemote'
import { formatBytesSmart } from '../utils/format'

import { MaterialSymbol } from './MaterialSymbol'

/** One event of the agent's stream (Go: companion.EventView). */
type DeviceEvent = {
  deviceId: string
  type: string
  resource?: string
  status?: companion.StatusView
  traffic?: companion.TrafficView
  log?: companion.LogLineView
  error?: string
}

type StreamState = 'connecting' | 'open' | 'down' | 'revoked'

function formatTime(ms: number, lang: string): string {
  return ms ? new Date(ms).toLocaleTimeString(lang) : ''
}

function formatUnix(sec: number, lang: string): string {
  return sec ? new Date(sec * 1000).toLocaleString(lang) : '—'
}

/** Loads data for a tab and reloads it whenever `version` changes. */
function useRemote<T>(load: () => Promise<T>, version: number | string) {
  const { t } = useTranslation()
  const [data, setData] = useState<T | null>(null)
  const [error, setError] = useState('')
  const [tick, setTick] = useState(0)
  const loadRef = useRef(load)
  useEffect(() => {
    loadRef.current = load
  })
  // biome-ignore lint/correctness/useExhaustiveDependencies: version and tick are reload triggers
  useEffect(() => {
    let alive = true
    loadRef
      .current()
      .then((d) => {
        if (!alive) return
        setData(d)
        setError('')
      })
      .catch((e) => alive && setError(remoteErrorText(e, t)))
    return () => {
      alive = false
    }
  }, [version, tick, t])
  const reload = useCallback(() => setTick((n) => n + 1), [])
  return { data, error, reload, t }
}

/** Shared action runner for tabs: one busy key, one error line. */
function useTabAction(t: TFn, after?: () => void) {
  const [busy, setBusy] = useState('')
  const [error, setError] = useState('')
  const act = useCallback(
    async (key: string, fn: () => Promise<unknown>) => {
      setBusy(key)
      setError('')
      try {
        await fn()
        after?.()
      } catch (e) {
        setError(remoteErrorText(e, t))
      } finally {
        setBusy('')
      }
    },
    [t, after],
  )
  return { busy, error, act }
}

function TabError({ text }: { text: string }) {
  if (!text) return null
  return (
    <div className="inlineError" role="alert">
      <p>{text}</p>
    </div>
  )
}

/** Placeholder rows while a tab loads (never a bare spinner). */
function TabSkeleton({ rows = 3 }: { rows?: number }) {
  return (
    <div className="drSkeleton" aria-busy="true">
      {Array.from({ length: rows }, (_, i) => (
        <Skeleton key={i} className="drSkeletonRow" />
      ))}
    </div>
  )
}

function Empty({ t }: { t: TFn }) {
  return <p className="drEmpty">{t('ui.devices.remote.empty')}</p>
}

function Item({
  title,
  meta,
  extra,
  actions,
  active,
}: {
  title: ReactNode
  meta?: ReactNode
  extra?: ReactNode
  actions?: ReactNode
  active?: boolean
}) {
  return (
    <div className="drItem" data-active={active || undefined}>
      <div className="drItemMain">
        <strong>{title}</strong>
        {meta ? <span className="drMeta">{meta}</span> : null}
        {extra}
      </div>
      {actions ? <div className="drItemActions">{actions}</div> : null}
    </div>
  )
}

export function DeviceRemote({
  agent,
  onAgentsChanged,
  onForgotten,
}: {
  agent: companion.AgentInfo
  onAgentsChanged: () => void
  onForgotten: () => void
}) {
  const { t } = useTranslation()
  const id = agent.deviceId
  const [status, setStatus] = useState<companion.StatusView | null>(null)
  const [stream, setStream] = useState<StreamState>('connecting')
  const [versions, setVersions] = useState<Record<string, number>>({})
  const [traffic, setTraffic] = useState<companion.TrafficView[]>([])
  const [streamLogs, setStreamLogs] = useState<companion.LogLineView[]>([])
  const [tab, setTab] = useState<RemoteTab | ''>('')
  const [busy, setBusy] = useState('')
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [renameVal, setRenameVal] = useState('')
  const [confirmForget, setConfirmForget] = useState(false)

  const bump = useCallback((resource?: string) => {
    setVersions((v) => {
      if (!resource) {
        const next: Record<string, number> = { all: (v.all ?? 0) + 1 }
        for (const k of Object.keys(v)) next[k] = (v[k] ?? 0) + 1
        return next
      }
      return { ...v, [resource]: (v[resource] ?? 0) + 1 }
    })
  }, [])
  const versionOf = (resource: string) =>
    (versions[resource] ?? 0) + (versions.all ?? 0)

  const refreshStatus = useCallback(async () => {
    try {
      setStatus(await CompanionStatus(id))
    } catch (e) {
      setError(remoteErrorText(e, t))
    }
  }, [id, t])

  // Status on open, then the event stream for as long as this page shows the
  // device. The parent keys this component by deviceId, so another device
  // starts from fresh state.
  useEffect(() => {
    void refreshStatus()
    const off = EventsOn('companion:event', (payload: unknown) => {
      const e = payload as DeviceEvent
      if (!e || e.deviceId !== id) return
      switch (e.type) {
        case 'open':
          // Events missed while down are not replayed: refetch everything shown.
          setStream('open')
          bump()
          void refreshStatus()
          break
        case 'down':
          setStream('down')
          break
        case 'unauthorized':
          setStream('revoked')
          break
        case 'status':
          if (e.status) setStatus(e.status)
          break
        case 'changed':
          if (e.resource) bump(e.resource)
          break
        case 'traffic':
          if (e.traffic) {
            const point = e.traffic
            setTraffic((s) => [...s.slice(-(TRAFFIC_POINTS - 1)), point])
          }
          break
        case 'log':
          if (e.log) {
            const line = e.log
            setStreamLogs((s) => [...s.slice(-(STREAM_LOG_CAP - 1)), line])
          }
          break
        default:
        // Unknown event types are ignored (PROTOCOL.md §9.2).
      }
    })
    void CompanionWatchDevice(id).catch(() => setStream('down'))
    return () => {
      off()
      void CompanionUnwatchDevice(id)
    }
  }, [id, bump, refreshStatus])

  const caps = useMemo(() => new Set(status?.capabilities ?? []), [status])
  const tabs = useMemo(
    () => remoteTabs(status?.capabilities ?? []),
    [status?.capabilities],
  )
  const activeTab: RemoteTab | '' =
    tab && tabs.includes(tab) ? tab : (tabs[0] ?? '')

  const run = useCallback(
    async (key: string, fn: () => Promise<void>) => {
      setBusy(key)
      setError('')
      setNotice('')
      try {
        await fn()
      } catch (e) {
        setError(remoteErrorText(e, t))
      } finally {
        setBusy('')
      }
    },
    [t],
  )

  const summary = status?.summary
  const summaryParts = [
    summary?.mode
      ? t(`ui.common.${summary.mode}`, { defaultValue: summary.mode })
      : '',
    summary?.profile ?? '',
    summary?.proxy ?? '',
    summary?.appVersion
      ? `${status?.app ?? ''} ${summary.appVersion}`.trim()
      : '',
    summary?.coreVersion ? `core ${summary.coreVersion}` : '',
  ].filter(Boolean)

  return (
    <div className="dvControl drRoot">
      <div className="dvControlHead">
        <div className="drTitle">
          <h3>{agent.name || agent.deviceId}</h3>
          {summaryParts.length ? (
            <p className="drMeta">{summaryParts.join(' · ')}</p>
          ) : null}
        </div>
        <span className="dvPill drStream" data-state={stream}>
          {t(`ui.devices.remote.stream.${stream}`)}
        </span>
        <IconButton
          icon="refresh"
          label={t('ui.devices.refresh')}
          disabled={!!busy}
          onClick={() =>
            void run('refresh', async () => {
              await refreshStatus()
              bump()
            })
          }
        />
      </div>

      <AnimatePresence initial={false}>
        {error ? (
          <motion.div
            key="err"
            className="inlineError"
            role="alert"
            initial={{ opacity: 0, y: -8 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0 }}
          >
            <p>{error}</p>
          </motion.div>
        ) : null}
        {notice ? (
          <motion.div
            key="notice"
            className="dvNotice"
            role="status"
            initial={{ opacity: 0, y: -8 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0 }}
          >
            <MaterialSymbol name="check" />
            {notice}
          </motion.div>
        ) : null}
      </AnimatePresence>
      {stream === 'revoked' ? (
        <div className="inlineError" role="alert">
          <p>{t('ui.devices.remote.revoked')}</p>
        </div>
      ) : null}

      <div className="dvStatus">
        <span
          className={`statusDot${status?.power === 'on' ? ' statusDotOk' : ''}`}
          aria-hidden="true"
        />
        <span className="muted">{t('ui.devices.power')}</span>
        <strong>{status?.power ?? '—'}</strong>
      </div>
      <div className="dvActions">
        <Button
          icon="power"
          busy={busy === 'on'}
          disabled={!!busy || !status || status.power === 'on'}
          onClick={() =>
            void run('on', async () => {
              await CompanionPower(id, 'on')
              await refreshStatus()
            })
          }
        >
          {t('ui.devices.powerOn')}
        </Button>
        <Button
          variant="tonal"
          busy={busy === 'off'}
          disabled={!!busy || !status || status.power === 'off'}
          onClick={() =>
            void run('off', async () => {
              await CompanionPower(id, 'off')
              await refreshStatus()
            })
          }
        >
          {t('ui.devices.powerOff')}
        </Button>
        <Button
          variant="outlined"
          icon="upload"
          busy={busy === 'share'}
          disabled={!!busy}
          onClick={() =>
            void run('share', async () => {
              await CompanionShareSubscription(id)
              setNotice(t('ui.devices.shared'))
            })
          }
        >
          {t('ui.devices.share')}
        </Button>
      </div>

      {!status && !error ? <TabSkeleton rows={2} /> : null}
      {tabs.length ? (
        <>
          <div
            className="drTabs"
            role="group"
            aria-label={t('ui.devices.remote.tabsLabel')}
          >
            {tabs.map((x) => (
              <FilterChip
                key={x}
                selected={x === activeTab}
                onToggle={() => setTab(x)}
              >
                {t(`ui.devices.remote.tab.${x}`)}
              </FilterChip>
            ))}
          </div>
          <div className="drTabBody">
            {activeTab === 'proxies' ? (
              <ProxiesTab id={id} caps={caps} version={versionOf('proxies')} />
            ) : null}
            {activeTab === 'mode' ? (
              <ModeTab id={id} version={versionOf('mode')} />
            ) : null}
            {activeTab === 'profiles' ? (
              <ProfilesTab
                id={id}
                caps={caps}
                version={versionOf('profiles')}
              />
            ) : null}
            {activeTab === 'providers' ? (
              <ProvidersTab id={id} version={versionOf('providers')} />
            ) : null}
            {activeTab === 'connections' ? (
              <ConnectionsTab id={id} version={versionOf('connections')} />
            ) : null}
            {activeTab === 'traffic' ? (
              <TrafficTab
                id={id}
                live={caps.has('events') && stream === 'open'}
                series={traffic}
              />
            ) : null}
            {activeTab === 'logs' ? (
              <LogsTab
                id={id}
                version={versionOf('logs')}
                streamed={streamLogs}
              />
            ) : null}
            {activeTab === 'settings' ? (
              <SettingsTab id={id} version={versionOf('settings')} />
            ) : null}
            {activeTab === 'actions' ? <ActionsTab id={id} /> : null}
          </div>
        </>
      ) : null}

      <div className="dvPairRow">
        <TextField
          placeholder={t('ui.devices.renamePlaceholder')}
          ariaLabel={t('ui.devices.renamePlaceholder')}
          value={renameVal}
          onChange={setRenameVal}
        />
        <Button
          variant="tonal"
          busy={busy === 'rename'}
          disabled={!!busy || !renameVal.trim()}
          onClick={() =>
            void run('rename', async () => {
              await CompanionRename(id, renameVal)
              setRenameVal('')
              onAgentsChanged()
              setNotice(t('ui.devices.renamed'))
            })
          }
        >
          {t('ui.devices.rename')}
        </Button>
      </div>
      <div className="dvActions">
        <Button
          variant="text"
          icon="close"
          disabled={!!busy}
          onClick={() => setConfirmForget(true)}
        >
          {t('ui.devices.unpair')}
        </Button>
      </div>

      <Dialog
        open={confirmForget}
        onClose={() => setConfirmForget(false)}
        disableClose={busy === 'unpair'}
        dismissible={busy !== 'unpair'}
        title={t('ui.devices.remote.forgetTitle', {
          name: agent.name || agent.deviceId,
        })}
        actions={
          <>
            <Button
              variant="text"
              disabled={busy === 'unpair'}
              onClick={() => setConfirmForget(false)}
            >
              {t('ui.devices.remote.cancel')}
            </Button>
            <Button
              variant="filled"
              busy={busy === 'unpair'}
              onClick={() =>
                void run('unpair', async () => {
                  await CompanionUnpair(id)
                  setConfirmForget(false)
                  onForgotten()
                })
              }
            >
              {t('ui.devices.unpair')}
            </Button>
          </>
        }
      >
        <p className="pdBody">{t('ui.devices.remote.forgetConfirm')}</p>
      </Dialog>
    </div>
  )
}

function ProxiesTab({
  id,
  caps,
  version,
}: {
  id: string
  caps: Set<string>
  version: number
}) {
  const { data, error, reload, t } = useRemote(
    () => CompanionProxies(id),
    version,
  )
  const { busy, error: actErr, act } = useTabAction(t, reload)
  const [delays, setDelays] = useState<Record<string, number>>({})
  const canSelect = caps.has('select')
  const canDelay = caps.has('delay')
  const canUnfix = caps.has('unfix')

  const test = (group: string, node: string) =>
    act(`delay:${group}/${node}`, async () => {
      const res = await CompanionTestDelay(id, group, node)
      setDelays((d) => {
        const next = { ...d }
        for (const r of res ?? []) next[r.name] = r.delay
        return next
      })
    })

  if (error) return <TabError text={error} />
  if (!data) return <TabSkeleton />
  return (
    <div className="drList">
      <TabError text={actErr} />
      {data.length === 0 ? <Empty t={t} /> : null}
      {data.map((g) => (
        <section key={g.name} className="drGroup">
          <div className="drGroupHead">
            <strong>{g.name}</strong>
            <span className="dvPill">{g.type}</span>
            <span className="drMeta">
              {g.now}
              {g.fixed
                ? ` · ${t('ui.devices.remote.fixed', { node: g.fixed })}`
                : ''}
            </span>
            <span className="drItemActions">
              {g.fixed && canUnfix ? (
                <Button
                  variant="text"
                  busy={busy === `unfix:${g.name}`}
                  disabled={!!busy}
                  onClick={() =>
                    void act(`unfix:${g.name}`, () =>
                      CompanionUnfixProxy(id, g.name),
                    )
                  }
                >
                  {t('ui.devices.remote.unfix')}
                </Button>
              ) : null}
              {canDelay ? (
                <Button
                  variant="tonal"
                  icon="speed"
                  busy={busy === `delay:${g.name}/`}
                  disabled={!!busy}
                  onClick={() => void test(g.name, '')}
                >
                  {t('ui.devices.remote.pingGroup')}
                </Button>
              ) : null}
            </span>
          </div>
          <div className="drNodes">
            {(g.nodes ?? []).map((n) => {
              const delay = delays[n.name] ?? n.delay
              const active = n.name === g.now
              const pickable = canSelect && g.selectable && !active
              return (
                <div
                  key={n.name}
                  className="drNode"
                  data-active={active || undefined}
                >
                  <button
                    type="button"
                    className="drNodeName"
                    disabled={!!busy || !pickable}
                    aria-pressed={active}
                    title={n.type}
                    onClick={() =>
                      void act(`select:${g.name}`, () =>
                        CompanionSelectProxy(id, g.name, n.name),
                      )
                    }
                  >
                    {n.name}
                  </button>
                  {canDelay ? (
                    <button
                      type="button"
                      className="drNodeDelay"
                      disabled={!!busy}
                      aria-label={`${t('ui.devices.remote.ping')}: ${n.name}`}
                      onClick={() => void test(g.name, n.name)}
                    >
                      {busy === `delay:${g.name}/${n.name}`
                        ? '…'
                        : delay > 0
                          ? `${delay} ms`
                          : '—'}
                    </button>
                  ) : (
                    <span className="drNodeDelay">
                      {delay > 0 ? `${delay} ms` : '—'}
                    </span>
                  )}
                </div>
              )
            })}
          </div>
        </section>
      ))}
    </div>
  )
}

function ModeTab({ id, version }: { id: string; version: number }) {
  const { data, error, reload, t } = useRemote(() => CompanionMode(id), version)
  const { busy, error: actErr, act } = useTabAction(t, reload)
  if (error) return <TabError text={error} />
  if (!data) return <TabSkeleton rows={1} />
  return (
    <div className="drList">
      <TabError text={actErr} />
      <Segmented
        value={data.mode}
        ariaLabel={t('ui.devices.remote.tab.mode')}
        options={(data.modes ?? []).map((mode) => ({
          value: mode,
          label: t(`ui.common.${mode}`, { defaultValue: mode }),
          disabled: !!busy,
        }))}
        onChange={(mode) => void act('mode', () => CompanionSetMode(id, mode))}
      />
    </div>
  )
}

function UsageLine({ usage, t }: { usage?: companion.UsageView; t: TFn }) {
  const { i18n } = useTranslation()
  if (!usage) return null
  const used = usage.upload + usage.download
  return (
    <span className="drMeta">
      {formatBytesSmart(used)}
      {usage.total > 0 ? ` / ${formatBytesSmart(usage.total)}` : ''}
      {usage.expire > 0
        ? ` · ${t('ui.devices.remote.expires', { date: formatUnix(usage.expire, i18n.language) })}`
        : ''}
    </span>
  )
}

function ProfilesTab({
  id,
  caps,
  version,
}: {
  id: string
  caps: Set<string>
  version: number
}) {
  const { data, error, reload, t } = useRemote(
    () => CompanionProfiles(id),
    version,
  )
  const { i18n } = useTranslation()
  const { busy, error: actErr, act } = useTabAction(t, reload)
  const [confirmDelete, setConfirmDelete] = useState('')
  const canUpdate = caps.has('profile_update')
  const canDelete = caps.has('profile_delete')
  if (error) return <TabError text={error} />
  if (!data) return <TabSkeleton />
  const profiles = data.profiles ?? []
  return (
    <div className="drList">
      <TabError text={actErr} />
      {canUpdate ? (
        <div className="dvActions">
          <Button
            variant="tonal"
            icon="refresh"
            busy={busy === 'update:'}
            disabled={!!busy}
            onClick={() =>
              void act('update:', () => CompanionUpdateProfile(id, ''))
            }
          >
            {t('ui.devices.remote.updateAll')}
          </Button>
        </div>
      ) : null}
      {profiles.length === 0 ? <Empty t={t} /> : null}
      {profiles.map((p) => {
        const active = p.id === data.active
        return (
          <Item
            key={p.id}
            active={active}
            title={p.name || p.id}
            meta={`${p.type} · ${formatUnix(p.updatedAt, i18n.language)}`}
            extra={<UsageLine usage={p.usage} t={t} />}
            actions={
              <>
                {active ? (
                  <span className="dvPill">
                    {t('ui.devices.remote.active')}
                  </span>
                ) : (
                  <Button
                    variant="tonal"
                    busy={busy === `use:${p.id}`}
                    disabled={!!busy}
                    onClick={() =>
                      void act(`use:${p.id}`, () =>
                        CompanionSelectProfile(id, p.id),
                      )
                    }
                  >
                    {t('ui.devices.remote.use')}
                  </Button>
                )}
                {canUpdate && p.type === 'remote' ? (
                  <IconButton
                    icon="refresh"
                    label={t('ui.devices.remote.update')}
                    disabled={!!busy}
                    onClick={() =>
                      void act(`update:${p.id}`, () =>
                        CompanionUpdateProfile(id, p.id),
                      )
                    }
                  />
                ) : null}
                {canDelete && !active ? (
                  <IconButton
                    icon="delete"
                    label={t('ui.devices.remote.delete')}
                    disabled={!!busy}
                    onClick={() => setConfirmDelete(p.id)}
                  />
                ) : null}
              </>
            }
          />
        )
      })}
      <Dialog
        open={!!confirmDelete}
        onClose={() => setConfirmDelete('')}
        disableClose={busy === 'delete'}
        dismissible={busy !== 'delete'}
        title={t('ui.devices.remote.deleteTitle')}
        actions={
          <>
            <Button
              variant="text"
              disabled={busy === 'delete'}
              onClick={() => setConfirmDelete('')}
            >
              {t('ui.devices.remote.cancel')}
            </Button>
            <Button
              busy={busy === 'delete'}
              onClick={() =>
                void act('delete', async () => {
                  await CompanionDeleteProfile(id, confirmDelete)
                  setConfirmDelete('')
                })
              }
            >
              {t('ui.devices.remote.delete')}
            </Button>
          </>
        }
      >
        <p className="pdBody">
          {t('ui.devices.remote.deleteBody', {
            name:
              profiles.find((p) => p.id === confirmDelete)?.name ||
              confirmDelete,
          })}
        </p>
      </Dialog>
    </div>
  )
}

function ProvidersTab({ id, version }: { id: string; version: number }) {
  const { data, error, reload, t } = useRemote(
    () => CompanionProviders(id),
    version,
  )
  const { i18n } = useTranslation()
  const { busy, error: actErr, act } = useTabAction(t, reload)
  if (error) return <TabError text={error} />
  if (!data) return <TabSkeleton />
  return (
    <div className="drList">
      <TabError text={actErr} />
      {data.length === 0 ? <Empty t={t} /> : null}
      {data.map((p) => {
        const key = `${p.kind}/${p.name}`
        return (
          <Item
            key={key}
            title={p.name}
            meta={`${p.kind} · ${p.vehicle} · ${p.count} · ${formatUnix(p.updatedAt, i18n.language)}`}
            extra={<UsageLine usage={p.usage} t={t} />}
            actions={
              <>
                {p.vehicle !== 'inline' ? (
                  <Button
                    variant="tonal"
                    busy={busy === `update:${key}`}
                    disabled={!!busy}
                    onClick={() =>
                      void act(`update:${key}`, () =>
                        CompanionUpdateProvider(id, p.kind, p.name),
                      )
                    }
                  >
                    {t('ui.devices.remote.update')}
                  </Button>
                ) : null}
                {p.kind === 'proxy' ? (
                  <Button
                    variant="text"
                    busy={busy === `check:${key}`}
                    disabled={!!busy}
                    onClick={() =>
                      void act(`check:${key}`, () =>
                        CompanionHealthCheckProvider(id, p.name),
                      )
                    }
                  >
                    {t('ui.devices.remote.healthcheck')}
                  </Button>
                ) : null}
              </>
            }
          />
        )
      })}
    </div>
  )
}

function ConnectionsTab({ id, version }: { id: string; version: number }) {
  const { data, error, reload, t } = useRemote(
    () => CompanionConnections(id),
    version,
  )
  const { busy, error: actErr, act } = useTabAction(t, reload)
  if (error) return <TabError text={error} />
  if (!data) return <TabSkeleton />
  const conns = data.connections ?? []
  return (
    <div className="drList">
      <TabError text={actErr} />
      <div className="drToolbar">
        <span className="drMeta">
          ↑ {formatBytesSmart(data.uploadTotal)} · ↓{' '}
          {formatBytesSmart(data.downloadTotal)} · {conns.length}
        </span>
        <span className="spacer" />
        <IconButton
          icon="refresh"
          label={t('ui.devices.refresh')}
          disabled={!!busy}
          onClick={reload}
        />
        <Button
          variant="tonal"
          busy={busy === 'close:'}
          disabled={!!busy || conns.length === 0}
          onClick={() =>
            void act('close:', () => CompanionCloseConnections(id, ''))
          }
        >
          {t('ui.devices.remote.closeAll')}
        </Button>
      </div>
      {conns.length === 0 ? <Empty t={t} /> : null}
      {conns.map((c) => (
        <Item
          key={c.id}
          title={c.host}
          meta={
            <>
              {c.network}
              {c.process ? ` · ${c.process}` : ''} · {c.rule} ·{' '}
              {/* the core lists the chain last hop first */}
              {[...(c.chains ?? [])].reverse().join(' → ')}
            </>
          }
          extra={
            <span className="drMeta">
              ↑ {formatBytesSmart(c.upload)} · ↓ {formatBytesSmart(c.download)}
            </span>
          }
          actions={
            <IconButton
              icon="close"
              label={t('ui.devices.remote.close')}
              disabled={!!busy}
              onClick={() =>
                void act(`close:${c.id}`, () =>
                  CompanionCloseConnections(id, c.id),
                )
              }
            />
          }
        />
      ))}
    </div>
  )
}

function TrafficTab({
  id,
  live,
  series,
}: {
  id: string
  live: boolean
  series: companion.TrafficView[]
}) {
  const { t } = useTranslation()
  const [polled, setPolled] = useState<companion.TrafficView[]>([])
  const [error, setError] = useState('')
  // Without a live stream, poll the snapshot while this tab is open.
  useEffect(() => {
    if (live) return
    let alive = true
    const tick = () =>
      CompanionTraffic(id)
        .then((v) => {
          if (alive && v) {
            setPolled((s) => [...s.slice(-(TRAFFIC_POINTS - 1)), v])
            setError('')
          }
        })
        .catch((e) => alive && setError(remoteErrorText(e, t)))
    void tick()
    const timer = window.setInterval(tick, 2000)
    return () => {
      alive = false
      window.clearInterval(timer)
    }
  }, [id, live, t])
  const points = live ? series : polled
  const last = points.at(-1)
  return (
    <div className="drList">
      <TabError text={error} />
      <div className="drToolbar">
        <span className="drRate" data-dir="up">
          ↑ {last ? `${formatBytesSmart(last.up)}/s` : '—'}
        </span>
        <span className="drRate" data-dir="down">
          ↓ {last ? `${formatBytesSmart(last.down)}/s` : '—'}
        </span>
        <span className="spacer" />
        <span className="drMeta">
          {t('ui.devices.remote.totals')}: ↑{' '}
          {last ? formatBytesSmart(last.upTotal) : '—'} · ↓{' '}
          {last ? formatBytesSmart(last.downTotal) : '—'}
        </span>
      </div>
      {points.length ? (
        <svg
          className="drChart"
          viewBox="0 0 100 40"
          preserveAspectRatio="none"
          aria-hidden="true"
        >
          <polyline
            className="drChartDown"
            points={trafficPolyline(points, (p) => p.down)}
          />
          <polyline
            className="drChartUp"
            points={trafficPolyline(points, (p) => p.up)}
          />
        </svg>
      ) : error ? null : (
        <Skeleton className="drChart" />
      )}
    </div>
  )
}

function LogsTab({
  id,
  version,
  streamed,
}: {
  id: string
  version: number
  streamed: companion.LogLineView[]
}) {
  const [level, setLevel] = useState('info')
  const { data, error, t } = useRemote(
    () => CompanionLogs(id, level, 200),
    `${version}:${level}`,
  )
  const { i18n } = useTranslation()
  const lines = useMemo(
    () => mergeLogLines(data ?? [], streamed, level),
    [data, streamed, level],
  )
  return (
    <div className="drList">
      <div className="drToolbar">
        <Select
          value={level}
          onChange={setLevel}
          ariaLabel={t('ui.devices.remote.logLevel')}
          options={LOG_LEVELS.map((l) => ({ value: l, label: l }))}
        />
      </div>
      <TabError text={error} />
      {!data && !error ? (
        <TabSkeleton />
      ) : (
        <pre className="drLogs allowSelect">
          {lines
            .map(
              (l) =>
                `${formatTime(l.time, i18n.language)} [${l.level}] ${l.msg}`,
            )
            .join('\n') || t('ui.devices.remote.empty')}
        </pre>
      )}
    </div>
  )
}

function SettingsTab({ id, version }: { id: string; version: number }) {
  const { data, error, reload, t } = useRemote(
    () => CompanionSettings(id),
    version,
  )
  const { busy, error: actErr, act } = useTabAction(t, reload)
  if (error) return <TabError text={error} />
  if (!data) return <TabSkeleton />
  return (
    <div className="drList">
      {/* An apply error on the device (no helper service, …) shows here. */}
      <TabError text={actErr} />
      {data.length === 0 ? <Empty t={t} /> : null}
      {data.map((s) => {
        const label =
          s.label ||
          t(`ui.devices.remote.setting.${s.key}`, { defaultValue: s.key })
        let control: ReactNode
        if (s.type === 'bool') {
          control = (
            <Switch
              label={label}
              checked={s.value === true}
              disabled={!!busy}
              onChange={(next) =>
                void act(s.key, () => CompanionSetSetting(id, s.key, next))
              }
            />
          )
        } else if (s.type === 'enum') {
          control = (
            <Select
              value={String(s.value ?? '')}
              ariaLabel={label}
              disabled={!!busy}
              options={(s.options ?? []).map((o) => ({ value: o, label: o }))}
              onChange={(next) =>
                void act(s.key, () => CompanionSetSetting(id, s.key, next))
              }
            />
          )
        } else {
          // A setting type this app does not know is shown, not edited.
          control = <span className="drMeta">{String(s.value ?? '')}</span>
        }
        return (
          <div key={s.key} className="drSetting">
            <span>{label}</span>
            {control}
          </div>
        )
      })}
    </div>
  )
}

function ActionsTab({ id }: { id: string }) {
  const { data, error, t } = useRemote(() => CompanionActions(id), 0)
  const [done, setDone] = useState('')
  const { busy, error: actErr, act } = useTabAction(t)
  if (error) return <TabError text={error} />
  if (!data) return <TabSkeleton rows={2} />
  return (
    <div className="drList">
      <TabError text={actErr} />
      {done ? (
        <div className="dvNotice" role="status">
          <MaterialSymbol name="check" />
          {done}
        </div>
      ) : null}
      {data.length === 0 ? <Empty t={t} /> : null}
      <div className="dvActions">
        {data.map((a) => {
          const label =
            a.label ||
            t(`ui.devices.remote.action.${a.id}`, { defaultValue: a.id })
          return (
            <Button
              key={a.id}
              variant="tonal"
              busy={busy === a.id}
              disabled={!!busy}
              onClick={() =>
                void act(a.id, async () => {
                  setDone('')
                  await CompanionRunAction(id, a.id)
                  setDone(t('ui.devices.remote.actionDone', { action: label }))
                })
              }
            >
              {label}
            </Button>
          )
        })}
      </div>
    </div>
  )
}
