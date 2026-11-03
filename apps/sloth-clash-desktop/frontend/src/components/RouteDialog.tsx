import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { FetchConnectionsOverview } from '../api/connections'
import { main } from '../api/models'
import {
  GetRouteCatalog,
  ListRunningApps,
  PickAppExecutable,
  SaveRoute,
} from '../api/routes'
import {
  Button,
  Dialog,
  FilterChip,
  IconButton,
  Select,
  type SelectOption,
  Skeleton,
  SwitchRow,
  TextField,
} from '../ui/M3'
import {
  appEntry,
  appName,
  baseDomain,
  entryKey,
  parseRouteEntry,
  type RouteEntry,
  routeEntries,
  routeEntryLabel,
  serviceEntries,
  serviceName,
  siteEntry,
  splitRouteInput,
  suggestServices,
} from '../utils/routes'

import { CustomProxyDialog } from './CustomProxyDialog'
import { RouteEntryChip } from './RouteEntryChip'

import '../styles/routes.css'

const SUGGESTIONS = 12

function errText(e: unknown): string {
  const m = (e as { message?: string })?.message
  return String(m ?? e ?? '').trim()
}

/** Prefill for a route opened from something the user is looking at. */
export type RoutePrefill = {
  sites?: string[]
  /** Offered first among the programs, not added on its own. */
  app?: string
}

/**
 * One route: which apps and sites, and where they go. Everything goes in through
 * one field, with what is running, what is open and the known services a click
 * away.
 */
export function RouteDialog({
  route,
  prefill,
  settings,
  servers,
  onClose,
  onSaved,
  onSettingsChange,
}: {
  /** The route to edit; undefined adds a new one. */
  route?: main.Route
  prefill?: RoutePrefill
  settings: main.AppRoutingSettings
  servers: string[]
  onClose: () => void
  onSaved: (next: main.AppRoutingSettings) => void
  /** A proxy added from here; the route is not saved yet. */
  onSettingsChange: (next: main.AppRoutingSettings) => void
}) {
  const { t } = useTranslation()
  const proxies = useMemo(() => settings.proxies ?? [], [settings.proxies])
  const [entries, setEntries] = useState<RouteEntry[]>(() =>
    route
      ? routeEntries(route)
      : (prefill?.sites ?? []).map((site) => siteEntry(site)),
  )
  const [sitesInApps, setSitesInApps] = useState(Boolean(route?.sitesInApps))
  const [target, setTarget] = useState(
    route?.target ?? (proxies[0] ? `proxy:${proxies[0].id}` : 'direct'),
  )
  const [input, setInput] = useState('')
  const [inputError, setInputError] = useState('')
  const [catalog, setCatalog] = useState<main.RouteCatalog | null>(null)
  const [running, setRunning] = useState<main.RunningApp[] | null>(null)
  const [openHosts, setOpenHosts] = useState<string[]>([])
  const [addingProxy, setAddingProxy] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    let alive = true
    GetRouteCatalog()
      .then((c) => alive && setCatalog(c))
      .catch(() => alive && setCatalog(null))
    ListRunningApps()
      .then((apps) => alive && setRunning(apps ?? []))
      .catch(() => alive && setRunning([]))
    // Only while connected; without a core there is simply nothing to offer.
    FetchConnectionsOverview()
      .then((overview) => {
        if (!alive) return
        const traffic = new Map<string, number>()
        for (const c of overview?.connections ?? []) {
          const host = String(c.metadata?.host ?? '').trim()
          if (!host) continue
          const site = baseDomain(host)
          traffic.set(
            site,
            (traffic.get(site) ?? 0) +
              Number(c.upload ?? 0) +
              Number(c.download ?? 0),
          )
        }
        setOpenHosts(
          [...traffic.entries()].sort((a, b) => b[1] - a[1]).map(([h]) => h),
        )
      })
      .catch(() => {})
    return () => {
      alive = false
    }
  }, [])

  const geosite = useMemo(
    () => new Set(catalog?.geosite ?? []),
    [catalog?.geosite],
  )
  const selected = useMemo(() => new Set(entries.map(entryKey)), [entries])
  const hasApps = entries.some((e) => e.kind === 'app')
  const hasSites = entries.some((e) => e.kind !== 'app')

  // What other routes already match: the one higher up wins, say so.
  const taken = useMemo(() => {
    const keys = new Set<string>()
    for (const r of settings.routes ?? []) {
      if (r.id === route?.id) continue
      for (const e of routeEntries(r)) keys.add(entryKey(e))
    }
    return entries.filter((e) => keys.has(entryKey(e)))
  }, [settings.routes, route?.id, entries])

  const addEntries = (next: RouteEntry[]) =>
    setEntries((current) => {
      const out = [...current]
      for (const e of next) {
        if (!out.some((o) => entryKey(o) === entryKey(e))) out.push(e)
      }
      return out
    })

  const toggleEntries = (list: RouteEntry[]) => {
    if (list.every((e) => selected.has(entryKey(e)))) {
      const drop = new Set(list.map(entryKey))
      setEntries((current) => current.filter((e) => !drop.has(entryKey(e))))
    } else {
      addEntries(list)
    }
  }

  /** Moves what the field holds into the list; false when it cannot read it. */
  const commitInput = (text: string): RouteEntry[] | null => {
    const parts = splitRouteInput(text)
    const read = parts.map((part) => parseRouteEntry(part, geosite))
    const bad = parts.filter((_, i) => !read[i])
    const good = read.filter((e): e is RouteEntry => e !== null)
    addEntries(good)
    setInput(bad.join(' '))
    setInputError(
      bad.length
        ? t('ui.routes.routeDialog.inputBad', { value: bad.join(', ') })
        : '',
    )
    return bad.length ? null : good
  }

  const onInput = (next: string) => {
    setInputError('')
    // A multi-line paste has nothing left to type.
    if (/[\r\n]/.test(next)) commitInput(next)
    else setInput(next)
  }

  const services = useMemo(
    () => suggestServices(catalog, input, SUGGESTIONS),
    [catalog, input],
  )
  const programs = useMemo(() => {
    const q = input.trim().toLowerCase()
    const seen = new Set<string>()
    const out: RouteEntry[] = []
    const add = (app: string) => {
      const name = appName(app).toLowerCase()
      if (!seen.has(name) && (!q || name.includes(q))) {
        seen.add(name)
        out.push(appEntry(app))
      }
    }
    if (prefill?.app) add(prefill.app)
    // By name: paths of self-updating apps change with every version.
    for (const a of running ?? []) add(a.name || a.path)
    return out.slice(0, SUGGESTIONS)
  }, [running, prefill?.app, input])
  const open = useMemo(() => {
    const q = input.trim().toLowerCase()
    return openHosts
      .filter((h) => !q || h.includes(q))
      .slice(0, SUGGESTIONS)
      .map((h) => parseRouteEntry(h, new Set()))
      .filter((e): e is RouteEntry => e !== null)
  }, [openHosts, input])

  const targetOptions = useMemo<SelectOption[]>(() => {
    const options: SelectOption[] = []
    if (proxies.length) {
      options.push({
        value: '#proxies',
        label: t('ui.routes.routeDialog.groupProxies'),
        disabled: true,
      })
      for (const p of proxies)
        options.push({ value: `proxy:${p.id}`, label: p.name })
    }
    if (servers.length) {
      options.push({
        value: '#servers',
        label: t('ui.routes.routeDialog.groupServers'),
        disabled: true,
      })
      for (const s of servers) options.push({ value: `server:${s}`, label: s })
    }
    options.push({ value: 'direct', label: t('ui.routes.targetDirect') })
    options.push({ value: 'reject', label: t('ui.routes.targetReject') })
    // A server that is gone from the current profile stays selectable, so
    // editing the route does not silently change it.
    if (!options.some((o) => o.value === target)) {
      options.push({
        value: target,
        label: target.replace(/^(server|proxy):/, ''),
      })
    }
    return options
  }, [proxies, servers, target, t])

  const browse = async () => {
    try {
      const path = await PickAppExecutable(t('ui.routes.routeDialog.pickTitle'))
      if (path) addEntries([appEntry(path)])
    } catch (e) {
      setError(errText(e))
    }
  }

  const save = async () => {
    // What is still in the field was meant to be in the route.
    const pending = input.trim() ? commitInput(input) : []
    if (pending === null) return
    const all = [...entries]
    for (const e of pending) {
      if (!all.some((o) => entryKey(o) === entryKey(e))) all.push(e)
    }
    setBusy(true)
    setError('')
    try {
      const apps = all.filter((e) => e.kind === 'app').map((e) => e.value)
      const sites = all.filter((e) => e.kind !== 'app').map((e) => e.value)
      onSaved(
        await SaveRoute(
          new main.Route({
            id: route?.id ?? '',
            apps,
            sites,
            sitesInApps: sitesInApps && apps.length > 0 && sites.length > 0,
            disabled: route?.disabled,
            target,
          }),
        ),
      )
    } catch (e) {
      setError(errText(e) || t('ui.routes.saveFailed'))
    } finally {
      setBusy(false)
    }
  }

  const canSave = (entries.length > 0 || input.trim() !== '') && !busy

  return (
    <>
      <Dialog
        open
        wide
        onClose={onClose}
        disableClose={busy}
        title={
          route
            ? t('ui.routes.routeDialog.titleEdit')
            : t('ui.routes.routeDialog.titleAdd')
        }
        actions={
          <>
            <Button variant="text" disabled={busy} onClick={onClose}>
              {t('common.cancel')}
            </Button>
            <Button busy={busy} disabled={!canSave} onClick={() => void save()}>
              {t('common.save')}
            </Button>
          </>
        }
      >
        <div className="rtDialogGrid">
          <div className="rtForm">
            <div className="rtField">
              <span className="rtFieldLabel">
                {t('ui.routes.routeDialog.what')}
              </span>
              {entries.length ? (
                <div className="rtEntries">
                  {entries.map((entry) => (
                    <RouteEntryChip
                      key={entryKey(entry)}
                      entry={entry}
                      warn={taken.includes(entry)}
                      onRemove={() =>
                        setEntries((current) =>
                          current.filter((e) => e !== entry),
                        )
                      }
                    />
                  ))}
                </div>
              ) : (
                <p className="rtMuted">{t('ui.routes.routeDialog.empty')}</p>
              )}
              {taken.length ? (
                <p className="rtWarn" role="status">
                  {t('ui.routes.routeDialog.taken', {
                    what: taken.map((e) => routeEntryLabel(t, e)).join(', '),
                  })}
                </p>
              ) : null}
            </div>

            <div className="rtInputRow">
              <TextField
                className="rtInput"
                multiline
                rows={1}
                label={t('ui.routes.routeDialog.input')}
                hint={t('ui.routes.routeDialog.inputHint')}
                error={inputError || undefined}
                value={input}
                onChange={onInput}
                onKeyDown={(e) => {
                  if (e.key === 'Enter') {
                    e.preventDefault()
                    commitInput(input)
                  }
                }}
                spellCheck={false}
                autoFocus={!route}
              />
              <IconButton
                icon="add"
                variant="tonal"
                label={t('ui.routes.routeDialog.add')}
                disabled={!input.trim()}
                onClick={() => commitInput(input)}
              />
            </div>

            <div className="rtInputRow">
              <Select
                className="rtInput"
                label={t('ui.routes.routeDialog.target')}
                value={target}
                options={targetOptions}
                disabled={busy}
                onChange={setTarget}
              />
              <Button
                variant="tonal"
                icon="add"
                disabled={busy}
                onClick={() => setAddingProxy(true)}
              >
                {t('ui.routes.routeDialog.newProxy')}
              </Button>
            </div>

            {hasApps && hasSites ? (
              <SwitchRow
                label={t('ui.routes.routeDialog.sitesInApps')}
                description={t('ui.routes.routeDialog.sitesInAppsHint')}
                checked={sitesInApps}
                disabled={busy}
                onChange={setSitesInApps}
              />
            ) : null}
            {error ? (
              <p className="rtFormError" role="alert">
                {error}
              </p>
            ) : null}
          </div>
          <div className="rtSuggest">
            {services.length ? (
              <div className="rtSuggestRow">
                <span className="rtFieldLabel">
                  {t('ui.routes.routeDialog.services')}
                </span>
                <div className="rtSuggestChips">
                  {services.map((id) => {
                    const list = serviceEntries(id, catalog)
                    return (
                      <FilterChip
                        key={id}
                        selected={list.every((e) => selected.has(entryKey(e)))}
                        onToggle={() => toggleEntries(list)}
                      >
                        {serviceName(id)}
                      </FilterChip>
                    )
                  })}
                </div>
              </div>
            ) : null}
            <div className="rtSuggestRow">
              <span className="rtFieldLabel">
                {t('ui.routes.routeDialog.running')}
              </span>
              <div className="rtSuggestChips">
                {running === null ? (
                  <Skeleton className="rtSkeletonChips" />
                ) : (
                  programs.map((entry) => (
                    <FilterChip
                      key={entryKey(entry)}
                      selected={selected.has(entryKey(entry))}
                      onToggle={() => toggleEntries([entry])}
                    >
                      {entry.text}
                    </FilterChip>
                  ))
                )}
                <Button
                  variant="text"
                  icon="folder"
                  disabled={busy}
                  onClick={() => void browse()}
                >
                  {t('ui.routes.routeDialog.browse')}
                </Button>
              </div>
            </div>
            {open.length ? (
              <div className="rtSuggestRow">
                <span className="rtFieldLabel">
                  {t('ui.routes.routeDialog.open')}
                </span>
                <div className="rtSuggestChips">
                  {open.map((entry) => (
                    <FilterChip
                      key={entryKey(entry)}
                      selected={selected.has(entryKey(entry))}
                      onToggle={() => toggleEntries([entry])}
                    >
                      {entry.text}
                    </FilterChip>
                  ))}
                </div>
              </div>
            ) : null}
          </div>
        </div>
      </Dialog>
      {addingProxy ? (
        <CustomProxyDialog
          onClose={() => setAddingProxy(false)}
          onChange={onSettingsChange}
          onSaved={(next) => {
            const known = new Set(proxies.map((p) => p.id))
            const added = (next.proxies ?? []).find((p) => !known.has(p.id))
            if (added) setTarget(`proxy:${added.id}`)
            onSettingsChange(next)
            setAddingProxy(false)
          }}
        />
      ) : null}
    </>
  )
}
