import type { TFunction } from 'i18next'

const BUILTIN_POLICIES = new Set([
  'DIRECT',
  'REJECT',
  'REJECT-DROP',
  'PASS',
  'GLOBAL',
])
/** The runtime config names the user's own proxies with this prefix. */
const CUSTOM_PROXY_PREFIX = '👤 '

export type ProxyGroupLike = { name?: string; proxies?: string[] }

/**
 * What a route may target on the server side: the profile's groups first, then
 * their servers. Built-ins and the user's own proxies are left out (they have
 * their own choices).
 */
export function routableServers(groups: ProxyGroupLike[]): string[] {
  const names: string[] = []
  const add = (name?: string) => {
    const n = String(name ?? '').trim()
    if (
      n &&
      !BUILTIN_POLICIES.has(n) &&
      !n.startsWith(CUSTOM_PROXY_PREFIX) &&
      !names.includes(n)
    ) {
      names.push(n)
    }
  }
  for (const g of groups) add(g.name)
  for (const g of groups) for (const p of g.proxies ?? []) add(p)
  return names
}

/** The executable's file name, for a path or a bare process name. */
export function appName(process: string): string {
  return process.split(/[\\/]/).pop() || process
}

export type RouteSiteKind =
  | 'suffix'
  | 'exact'
  | 'wildcard'
  | 'keyword'
  | 'geosite'
  | 'geoip'
  | 'ip'

/** One thing a route matches. */
export type RouteEntry = {
  kind: 'app' | RouteSiteKind
  /** As Route.apps / Route.sites store it. */
  value: string
  /** What to show: the value without its prefix. */
  text: string
}

export function appEntry(app: string): RouteEntry {
  return { kind: 'app', value: app, text: appName(app) }
}

/** Reads the form Route.sites stores. The backend checks it on save. */
export function siteEntry(site: string): RouteEntry {
  if (site.startsWith('=')) {
    return { kind: 'exact', value: site, text: site.slice(1) }
  }
  for (const kind of ['geosite', 'geoip', 'keyword'] as const) {
    if (site.startsWith(`${kind}:`)) {
      return { kind, value: site, text: site.slice(kind.length + 1) }
    }
  }
  if (isIP(site.split('/')[0])) {
    return { kind: 'ip', value: site, text: site.replace(/\/(32|128)$/, '') }
  }
  if (/[*?]/.test(site)) return { kind: 'wildcard', value: site, text: site }
  return { kind: 'suffix', value: site, text: site }
}

export function routeEntries(route: {
  apps?: string[]
  sites?: string[]
}): RouteEntry[] {
  return [
    ...(route.apps ?? []).map(appEntry),
    ...(route.sites ?? []).map(siteEntry),
  ]
}

/** Identity of an entry: Windows process names ignore case. */
export function entryKey(entry: RouteEntry): string {
  return entry.kind === 'app' ? `app:${entry.value.toLowerCase()}` : entry.value
}

/** How a route is named where it needs one line. */
export function routeTitle(route: {
  apps?: string[]
  sites?: string[]
}): string {
  const entries = routeEntries(route)
  if (!entries.length) return ''
  return entries.length > 1
    ? `${entries[0].text} +${entries.length - 1}`
    : entries[0].text
}

function isIPv4(text: string): boolean {
  const parts = text.split('.')
  return (
    parts.length === 4 &&
    parts.every((p) => /^\d{1,3}$/.test(p) && Number(p) <= 255)
  )
}

function isIPv6(text: string): boolean {
  if (!text.includes(':') || !/^[0-9a-f:.]+$/i.test(text)) return false
  try {
    return Boolean(new URL(`http://[${text}]/`).hostname)
  } catch {
    return false
  }
}

function isIP(text: string): boolean {
  return isIPv4(text) || isIPv6(text)
}

const SITE_RULES: Record<string, RouteSiteKind> = {
  DOMAIN: 'exact',
  'DOMAIN-SUFFIX': 'suffix',
  'DOMAIN-WILDCARD': 'wildcard',
  'DOMAIN-KEYWORD': 'keyword',
  GEOSITE: 'geosite',
  GEOIP: 'geoip',
  'IP-CIDR': 'ip',
  'IP-CIDR6': 'ip',
}
const APP_RULES = new Set(['PROCESS-NAME', 'PROCESS-PATH'])

function isAppPath(text: string): boolean {
  return /^([a-z]:[\\/]|\\\\|\/)/i.test(text)
}

function makeSite(kind: RouteSiteKind, raw: string): RouteEntry | null {
  const value = raw.trim().toLowerCase()
  switch (kind) {
    case 'suffix':
    case 'exact': {
      const host = value.replace(/\.$/, '')
      if (!/^[\p{L}\p{N}_-]+(\.[\p{L}\p{N}_-]+)*$/u.test(host)) return null
      return siteEntry(kind === 'exact' ? `=${host}` : host)
    }
    case 'wildcard': {
      const host = value.replace(/\.$/, '')
      if (
        !/^[\p{L}\p{N}_*?.-]+$/u.test(host) ||
        !/[*?]/.test(host) ||
        !host.replace(/[*?.]/g, '')
      ) {
        return null
      }
      return { kind, value: host, text: host }
    }
    case 'keyword':
      return /^[a-z0-9_.-]+$/.test(value) ? siteEntry(`keyword:${value}`) : null
    case 'geosite':
    case 'geoip':
      return /^[a-z0-9_-][a-z0-9!_-]*$/.test(value)
        ? siteEntry(`${kind}:${value}`)
        : null
    case 'ip': {
      const [addr, bits, extra] = value.split('/')
      if (extra !== undefined || !isIP(addr)) return null
      const max = isIPv4(addr) ? 32 : 128
      const mask = bits === undefined ? max : Number(bits)
      if (!/^\d*$/.test(bits ?? '') || mask > max) return null
      return siteEntry(`${addr}/${mask}`)
    }
  }
}

/** Keeps the host of an address pasted with its scheme, port or path. */
function hostOf(text: string): string {
  let host = text
    .replace(/^[a-z][a-z0-9+.-]*:\/\//i, '')
    .replace(/[/?#].*$/, '')
  host = host.slice(host.lastIndexOf('@') + 1)
  const bracketed = /^\[([^\]]+)\](:\d+)?$/.exec(host)
  if (bracketed) return bracketed[1]
  if (isIPv6(host)) return host
  host = host.replace(/:\d+$/, '')
  return host
    .replace(/^\+?\./, '')
    .toLowerCase()
    .replace(/^www\./, '')
}

/**
 * Reads one thing as typed or pasted. A bare word is a service when the
 * database has it, otherwise a word to look for in the address. Mirrors
 * parseRouteSite on the backend, which has the last word on save.
 */
export function parseRouteEntry(
  raw: string,
  geosite: ReadonlySet<string> = new Set(),
): RouteEntry | null {
  const text = raw.trim().replace(/^["']|["']$/g, '')
  if (!text) return null
  const comma = text.indexOf(',')
  if (comma >= 0) {
    const type = text.slice(0, comma).trim().toUpperCase()
    const [payload = ''] = text.slice(comma + 1).split(',')
    if (APP_RULES.has(type)) {
      return payload.trim() ? appEntry(payload.trim()) : null
    }
    return type in SITE_RULES ? makeSite(SITE_RULES[type], payload) : null
  }
  if (isAppPath(text) || /\.exe$/i.test(text)) return appEntry(text)
  const lower = text.toLowerCase()
  for (const [prefix, kind] of [
    ['geosite:', 'geosite'],
    ['geoip:', 'geoip'],
    ['keyword:', 'keyword'],
  ] as const) {
    if (lower.startsWith(prefix))
      return makeSite(kind, text.slice(prefix.length))
  }
  if (text.startsWith('=')) return makeSite('exact', text.slice(1))
  if (text.includes('/') && isIP(text.split('/')[0]))
    return makeSite('ip', text)
  const host = hostOf(text)
  if (isIP(host)) return makeSite('ip', host)
  if (/[*?]/.test(host)) return makeSite('wildcard', host)
  if (host.includes('.') || text.startsWith('.') || text.startsWith('+.')) {
    return makeSite('suffix', host)
  }
  return geosite.has(lower)
    ? makeSite('geosite', lower)
    : makeSite('keyword', lower)
}

/**
 * Splits pasted text into single things. Separators are newlines, spaces, commas
 * and semicolons, except that a mihomo rule keeps its commas and a path its
 * spaces.
 */
export function splitRouteInput(text: string): string[] {
  const out: string[] = []
  for (const raw of text.split(/\r?\n/)) {
    const line = raw.trim()
    if (!line) continue
    const head = line.split(',')[0].trim().toUpperCase()
    if (head in SITE_RULES || APP_RULES.has(head) || isAppPath(line)) {
      out.push(line)
    } else {
      out.push(...line.split(/[\s,;]+/).filter(Boolean))
    }
  }
  return out
}

const TWO_PART_ZONES = new Set(['ac', 'co', 'com', 'edu', 'gov', 'net', 'org'])

/** The site a host belongs to: cdn1.example.com is example.com. */
export function baseDomain(host: string): string {
  const name = host.trim().toLowerCase().replace(/\.$/, '')
  if (isIP(name)) return name
  const parts = name.split('.')
  if (parts.length <= 2) return name
  const twoPart =
    parts.at(-1)!.length === 2 && TWO_PART_ZONES.has(parts.at(-2)!)
  return parts.slice(twoPart ? -3 : -2).join('.')
}

/** Services worth offering at once; the catalog decides which of them exist. */
const POPULAR_SERVICES: [id: string, name: string][] = [
  ['youtube', 'YouTube'],
  ['discord', 'Discord'],
  ['telegram', 'Telegram'],
  ['instagram', 'Instagram'],
  ['facebook', 'Facebook'],
  ['twitter', 'X'],
  ['tiktok', 'TikTok'],
  ['whatsapp', 'WhatsApp'],
  ['openai', 'ChatGPT'],
  ['anthropic', 'Claude'],
  ['google', 'Google'],
  ['netflix', 'Netflix'],
  ['spotify', 'Spotify'],
  ['twitch', 'Twitch'],
  ['steam', 'Steam'],
  ['github', 'GitHub'],
]
const SERVICE_NAMES = new Map(POPULAR_SERVICES)

export function serviceName(id: string): string {
  return SERVICE_NAMES.get(id) ?? id
}

/** What an entry's chip reads: it also says what kind of thing it is. */
export function routeEntryLabel(t: TFunction, entry: RouteEntry): string {
  switch (entry.kind) {
    case 'keyword':
      return t('ui.routes.chip.keyword', { value: entry.text })
    case 'geosite':
      return t('ui.routes.chip.geosite', { value: serviceName(entry.text) })
    case 'geoip':
      return t('ui.routes.chip.geoip', { value: serviceName(entry.text) })
    default:
      return entry.text
  }
}

export type RouteCatalogLike = { geosite?: string[]; geoip?: string[] }

/**
 * Services to suggest: what matches the search, or the popular ones without one.
 */
export function suggestServices(
  catalog: RouteCatalogLike | null,
  search: string,
  limit = 12,
): string[] {
  const geosite = catalog?.geosite ?? []
  const has = new Set(geosite)
  const popular = POPULAR_SERVICES.map(([id]) => id).filter((id) => has.has(id))
  const q = search.trim().toLowerCase()
  if (!q) return popular.slice(0, limit)
  const matches = (id: string) =>
    id.includes(q) || serviceName(id).toLowerCase().includes(q)
  return [
    ...popular.filter(matches),
    ...geosite.filter((id) => matches(id) && !popular.includes(id)),
  ].slice(0, limit)
}

/**
 * What choosing a service adds: its sites, and its IP addresses when the geoip
 * database lists the service too. Telegram, for one, connects by plain IP. Two
 * letter names there are countries, which is a different thing than the service.
 */
export function serviceEntries(
  id: string,
  catalog: RouteCatalogLike | null,
): RouteEntry[] {
  const entries = [siteEntry(`geosite:${id}`)]
  if (id.length > 2 && catalog?.geoip?.includes(id)) {
    entries.push(siteEntry(`geoip:${id}`))
  }
  return entries
}
