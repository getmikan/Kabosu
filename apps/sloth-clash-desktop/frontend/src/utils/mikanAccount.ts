import type { TFunction } from 'i18next'

import type { main, mikanapi } from '../api/models'

/**
 * Pure helpers of the Account screen of a mikan panel's subscription
 * (mikan #303): what its state, money, dates, devices and codes read as.
 */

const DAY_MS = 86_400_000
const HOURS_PER_DAY = 24
const MINUTES_PER_HOUR = 60
const SECONDS_PER_MINUTE = 60
const SECOND_MS = 1000
/** Waits up to this many minutes read in minutes, longer ones in hours. */
const MINUTES_MAX = 119

/** The most letters of a report's text the panel keeps (mikanapi.MaxReportText). */
export const REPORT_TEXT_MAX = 4000

/**
 * How long after a failed first read the account is asked again: the item of
 * the Account screen shows only once the panel answered, and nothing else asks
 * again before the subscription's next update (hours away).
 */
export const ACCOUNT_RETRY_MS = 120_000

/** The failures of a read worth asking again after: the panel was not heard, failed or asked to wait. */
const ACCOUNT_RETRY_CODES = new Set([
  'offline',
  'failed',
  'internal',
  'too_many_requests',
])

/**
 * When to ask the panel again for an account it has not given yet: after
 * ACCOUNT_RETRY_MS, or the longer wait a 429 named; false once the account is
 * there, for a subscription of no mikan panel and after a 404 (the panel has
 * no app endpoints: the app asks again with the subscription's next update).
 */
export function accountRetryMs(
  account: main.MikanAccount | null | undefined,
): number | false {
  if (!account?.mikan || account.available) return false
  if (!ACCOUNT_RETRY_CODES.has(account.error ?? '')) return false
  return Math.max((account.retryAfter ?? 0) * SECOND_MS, ACCOUNT_RETRY_MS)
}

/** A text's length in letters as the panel counts them: code points, not UTF-16 units. */
export function reportTextLength(text: string): number {
  return Array.from(text).length
}

/** text cut to REPORT_TEXT_MAX letters. */
export function limitReportText(text: string): string {
  const letters = Array.from(text)
  return letters.length > REPORT_TEXT_MAX
    ? letters.slice(0, REPORT_TEXT_MAX).join('')
    : text
}

/** The refusals of a report that name a wait: the panel's 429s. */
const REPORT_WAIT_CODES = new Set(['report_later', 'too_many_requests'])

/**
 * Until when (ms) no report may go after the result of a send: the panel
 * answered 429 and named its wait (retry_after or Retry-After), which the app
 * keeps itself too, refusing a send before then without asking the panel.
 * null when the result names no wait.
 */
export function reportWaitUntil(
  result: Pick<main.MikanActionResult, 'ok' | 'code' | 'retryAfter'>,
  now = Date.now(),
): number | null {
  const seconds = result.retryAfter ?? 0
  if (result.ok || !REPORT_WAIT_CODES.has(result.code ?? '') || seconds <= 0)
    return null
  return now + seconds * SECOND_MS
}

/** The whole seconds left until until, rounded up; 0 when none or past. */
export function reportWaitLeft(until: number | null, now = Date.now()): number {
  if (until === null || until <= now) return 0
  return Math.ceil((until - now) / SECOND_MS)
}

/**
 * A report dialog's logs, collected at most once: the preview shows them and
 * a send with logs waits for them, so the logs that go are those the dialog
 * shows (the app attaches what its last preview collected). A collection that
 * failed is asked again next time.
 */
export function reportLogsOnce<T>(collect: () => Promise<T>): () => Promise<T> {
  let asked: Promise<T> | null = null
  return () => {
    asked ??= collect().catch((err: unknown) => {
      asked = null
      throw err
    })
    return asked
  }
}

/** The tone of a subscription state's chip. */
export type AccountTone = 'ok' | 'warn' | 'error'

/** The chip tone of the panel's state; null for a state this app does not know. */
export function accountStateTone(
  state: string | undefined,
): AccountTone | null {
  switch (state) {
    case 'active':
      return 'ok'
    case 'expiring':
    case 'limited':
      return 'warn'
    case 'expired':
    case 'disabled':
      return 'error'
  }
  return null
}

/** Renewing is the screen's main action while the subscription ends, ran out or ended. */
export function renewIsUrgent(state: string | undefined): boolean {
  return state === 'expired' || state === 'expiring' || state === 'limited'
}

/** The i18n key of the renew button: where the panel sends the subscriber. */
export function renewLabelKey(via: string | undefined): string {
  if (via === 'telegram') return 'mikanAccount.renew.telegram'
  if (via === 'support') return 'mikanAccount.renew.support'
  return 'mikanAccount.renew.web'
}

/**
 * A time of the panel (RFC 3339) in ms; null when absent, unreadable or Go's
 * zero time. Go writes up to nine digits of a second, the date format of
 * JavaScript has three: the rest go before parsing, as WebKit may refuse them.
 */
export function panelTime(value: unknown): number | null {
  if (typeof value !== 'string' || value === '') return null
  const ms = Date.parse(value.replace(/(\.\d{3})\d+/, '$1'))
  return Number.isFinite(ms) && ms > 0 ? ms : null
}

/** Whole days until ms, rounded up: 1 on the last day, 0 or less once it passed. */
export function daysLeft(ms: number, now = Date.now()): number {
  return Math.ceil((ms - now) / DAY_MS)
}

export function formatDate(ms: number, lang: string): string {
  return new Date(ms).toLocaleDateString(lang)
}

export function formatDateTime(ms: number, lang: string): string {
  return new Date(ms).toLocaleString(lang, {
    dateStyle: 'medium',
    timeStyle: 'short',
  })
}

/**
 * The panel keeps a balance in hundredths of its currency, whatever the
 * currency (its own pages show amount / 100).
 */
const BALANCE_PER_UNIT = 100
const BALANCE_DIGITS = { minimumFractionDigits: 2, maximumFractionDigits: 2 }

/**
 * A balance as money in lang: 15000 RUB is 150,00 ₽, 1500 USDT is
 * 15,00 USDT.
 */
export function formatBalance(balance: mikanapi.Balance, lang: string): string {
  const sum = balance.amount / BALANCE_PER_UNIT
  try {
    return new Intl.NumberFormat(lang, {
      style: 'currency',
      currency: balance.currency,
      ...BALANCE_DIGITS,
    }).format(sum)
  } catch {
    // A code Intl does not take (USDT has four letters): the sum, then the code.
    return `${new Intl.NumberFormat(lang, BALANCE_DIGITS).format(sum)} ${balance.currency}`
  }
}

/** The traffic used of its limit in percent (0..100); null without a limit. */
export function trafficPercent(traffic: mikanapi.Traffic): number | null {
  const limit = traffic.limit ?? 0
  if (limit <= 0) return null
  return Math.min(100, Math.round(((traffic.up + traffic.down) / limit) * 100))
}

/** A device as the list names it: its own name, else its model and system. */
export function deviceTitle(
  device: Pick<mikanapi.Device, 'name' | 'model' | 'os' | 'os_version'>,
): string {
  const name = device.name?.trim()
  if (name) return name
  const system = [device.os, device.os_version]
    .map((part) => part?.trim())
    .filter(Boolean)
    .join(' ')
  return [device.model?.trim(), system].filter(Boolean).join(' · ')
}

/** Why no device can be unbound now. */
export type UnbindBlock = 'off' | 'wait' | 'used'

/** Why the subscriber cannot unbind a device now; null when they can. */
export function unbindBlock(
  rules: mikanapi.Unbind | undefined,
  now = Date.now(),
): UnbindBlock | null {
  if (!rules || rules.off) return 'off'
  if (unbindWaitUntil(rules, now) !== null) return 'wait'
  // left -1 or limit 0: no limit.
  if (rules.limit > 0 && rules.left === 0) return 'used'
  return null
}

/** When the next unbind is allowed, while that is still ahead; else null. */
function unbindWaitUntil(rules: mikanapi.Unbind, now: number): number | null {
  const after = panelTime(rules.after)
  return after !== null && after > now ? after : null
}

/** A pause in hours as words, whole days as days: "24 hours" reads "1 day". */
export function formatPause(t: TFunction, hours: number): string {
  return hours % HOURS_PER_DAY === 0
    ? t('mikanAccount.unbind.days', { count: hours / HOURS_PER_DAY })
    : t('mikanAccount.unbind.hours', { count: hours })
}

/**
 * The subscriber's rules of unbinding, a sentence each: who unbinds, how many
 * are left or when the next is allowed, and when an unbound device may come
 * back.
 */
export function unbindRulesText(
  t: TFunction,
  rules: mikanapi.Unbind | undefined,
  lang: string,
  now = Date.now(),
): string[] {
  if (!rules || rules.off) return [t('mikanAccount.unbind.off')]
  return [
    unbindAllowanceText(t, rules, lang, now),
    unbindReturnText(t, rules.return_hours),
  ]
}

/** How many unbinds are left, or when the next one is allowed. */
function unbindAllowanceText(
  t: TFunction,
  rules: mikanapi.Unbind,
  lang: string,
  now: number,
): string {
  const wait = unbindWaitUntil(rules, now)
  if (wait !== null)
    return t('mikanAccount.unbind.wait', { time: formatDateTime(wait, lang) })
  if (rules.left < 0 || rules.limit <= 0) return t('mikanAccount.unbind.free')
  return t('mikanAccount.unbind.left', {
    left: rules.left,
    limit: rules.limit,
    period: t('mikanAccount.unbind.days', { count: Math.max(1, rules.days) }),
  })
}

/** When an unbound device may connect again. */
function unbindReturnText(t: TFunction, hours: number): string {
  if (hours > 0)
    return t('mikanAccount.unbind.returnAfter', {
      pause: formatPause(t, hours),
    })
  if (hours < 0) return t('mikanAccount.unbind.returnNever')
  return t('mikanAccount.unbind.returnNow')
}

/** A wait in seconds as words: "40 seconds", "5 minutes", "3 hours". */
export function formatWait(t: TFunction, seconds: number): string {
  if (seconds < SECONDS_PER_MINUTE)
    return t('mikanAccount.wait.seconds', {
      count: Math.max(1, Math.ceil(seconds)),
    })
  const minutes = Math.ceil(seconds / SECONDS_PER_MINUTE)
  if (minutes <= MINUTES_MAX)
    return t('mikanAccount.wait.minutes', { count: minutes })
  return t('mikanAccount.wait.hours', {
    count: Math.ceil(minutes / MINUTES_PER_HOUR),
  })
}

/** What may come with a code: the seconds to wait, when an unbind is allowed. */
export type CodeDetails = { retryAfter?: number; after?: number }

/** The codes that read the same whatever came with them. */
const CODE_TEXTS: Record<string, string> = {
  not_supported: 'mikanAccount.errors.notSupported',
  offline: 'mikanAccount.errors.offline',
  unbind_off: 'mikanAccount.errors.unbindOff',
  reports_off: 'mikanAccount.errors.reportsOff',
  report_empty: 'mikanAccount.errors.reportEmpty',
  too_large: 'mikanAccount.errors.tooLarge',
}

/**
 * What the user reads for a code of the panel or of the app (the client
 * contract's table); "" for not_mikan, which hides the screen instead. A code
 * this version does not know reads as a failure.
 */
export function mikanCodeText(
  t: TFunction,
  code: string,
  lang: string,
  details: CodeDetails = {},
): string {
  const wait = details.retryAfter ? formatWait(t, details.retryAfter) : ''
  switch (code) {
    case 'not_mikan':
      return ''
    case 'too_many_requests':
      return wait
        ? t('mikanAccount.errors.tooManyRequests', { wait })
        : t('mikanAccount.errors.tooManyRequestsNoWait')
    case 'report_later':
      return wait
        ? t('mikanAccount.errors.reportLater', { wait })
        : t('mikanAccount.errors.reportLaterNoWait')
    case 'unbind_cooldown':
      return details.after
        ? t('mikanAccount.errors.unbindCooldown', {
            time: formatDateTime(details.after * 1000, lang),
          })
        : t('mikanAccount.errors.unbindCooldownNoTime')
  }
  return t(CODE_TEXTS[code] ?? 'mikanAccount.errors.failed')
}
