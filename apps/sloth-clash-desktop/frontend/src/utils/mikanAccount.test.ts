import { createInstance, type TFunction } from 'i18next'
import { beforeAll, describe, expect, it } from 'vitest'

import type { main, mikanapi } from '../api/models'
import ru from '../locales/ru.json'

import {
  ACCOUNT_RETRY_MS,
  accountRetryMs,
  accountStateTone,
  daysLeft,
  deviceTitle,
  formatBalance,
  formatDateTime,
  formatPause,
  formatWait,
  limitReportText,
  mikanCodeText,
  panelTime,
  renewIsUrgent,
  renewLabelKey,
  REPORT_TEXT_MAX,
  reportLogsOnce,
  reportTextLength,
  reportWaitLeft,
  reportWaitUntil,
  trafficPercent,
  unbindBlock,
  unbindRulesText,
} from './mikanAccount'

const i18n = createInstance()
let t: TFunction
beforeAll(async () => {
  t = await i18n.init({
    lng: 'ru',
    resources: { ru: { translation: ru } },
    interpolation: { escapeValue: false },
  })
})

const NOW = Date.UTC(2026, 11, 3, 9)
const HOUR = 3_600_000

function rules(over: Partial<mikanapi.Unbind>): mikanapi.Unbind {
  return {
    limit: 2,
    days: 7,
    left: 1,
    return_hours: 0,
    ...over,
  } as mikanapi.Unbind
}

describe('account state', () => {
  it.each([
    ['active', 'ok'],
    ['expiring', 'warn'],
    ['limited', 'warn'],
    ['expired', 'error'],
    ['disabled', 'error'],
    ['paused-by-moon', null],
    [undefined, null],
  ])('%s reads as %s', (state, tone) => {
    expect(accountStateTone(state)).toBe(tone)
  })

  it('makes renewing the main action only when the subscription ends', () => {
    expect(['expired', 'expiring', 'limited'].map(renewIsUrgent)).toEqual([
      true,
      true,
      true,
    ])
    expect(['active', 'disabled', undefined].map(renewIsUrgent)).toEqual([
      false,
      false,
      false,
    ])
  })

  it.each([
    ['web', 'mikanAccount.renew.web'],
    ['telegram', 'mikanAccount.renew.telegram'],
    ['support', 'mikanAccount.renew.support'],
    ['barter', 'mikanAccount.renew.web'],
    [undefined, 'mikanAccount.renew.web'],
  ])('renew via %s is labelled %s', (via, key) => {
    expect(renewLabelKey(via)).toBe(key)
  })
})

describe('times', () => {
  it.each([
    ['2026-12-31T21:00:00Z', Date.UTC(2026, 11, 31, 21)],
    ['2026-12-31T21:00:00.123456789Z', Date.UTC(2026, 11, 31, 21, 0, 0, 123)],
    ['2026-12-31T21:00:00.123456+03:00', Date.UTC(2026, 11, 31, 18, 0, 0, 123)],
    ['0001-01-01T00:00:00Z', null],
    ['', null],
    ['not a date', null],
    [undefined, null],
    [42, null],
  ])('panel time %s', (value, ms) => {
    expect(panelTime(value)).toBe(ms)
  })

  it('counts whole days left, the last day as one', () => {
    expect(daysLeft(NOW + 3 * HOUR, NOW)).toBe(1)
    expect(daysLeft(NOW + 48 * HOUR, NOW)).toBe(2)
    expect(daysLeft(NOW - HOUR, NOW)).toBeLessThanOrEqual(0)
    expect(daysLeft(NOW - 25 * HOUR, NOW)).toBe(-1)
  })

  it.each([
    [30, '30 секунд'],
    [0.2, '1 секунду'],
    [90, '2 минуты'],
    [3600, '60 минут'],
    [7200, '2 часа'],
    [86_400, '24 часа'],
  ])('waits %s s as "%s"', (seconds, text) => {
    expect(formatWait(t, seconds)).toBe(text)
  })

  it('reads a pause of whole days in days', () => {
    expect(formatPause(t, 24)).toBe('1 день')
    expect(formatPause(t, 72)).toBe('3 дня')
    expect(formatPause(t, 5)).toBe('5 часов')
  })
})

describe('money and traffic', () => {
  it('reads the amount as hundredths of the currency, as the panel keeps it', () => {
    expect(formatBalance({ amount: 15000, currency: 'RUB' }, 'ru')).toMatch(
      /^150,00\s₽$/,
    )
    expect(formatBalance({ amount: 1250, currency: 'USD' }, 'en')).toBe(
      '$12.50',
    )
    expect(formatBalance({ amount: 1234567, currency: 'UZS' }, 'en')).toMatch(
      /^UZS\s12,345\.67$/,
    )
  })

  it('writes a currency code Intl does not take after the sum', () => {
    expect(formatBalance({ amount: 1500, currency: 'USDT' }, 'ru')).toBe(
      '15,00 USDT',
    )
    expect(formatBalance({ amount: 15000, currency: 'R$1' }, 'en')).toBe(
      '150.00 R$1',
    )
  })

  it('gives the used share of a limit, capped at 100', () => {
    expect(trafficPercent({ up: 25, down: 25, limit: 200, left: 150 })).toBe(25)
    expect(trafficPercent({ up: 300, down: 0, limit: 200, left: 0 })).toBe(100)
    expect(trafficPercent({ up: 1, down: 1, left: -1 })).toBeNull()
  })
})

describe('devices', () => {
  const device = { name: '', model: 'Pixel 8', os: 'Android', os_version: '15' }

  it('names a device by its own name, else model and system', () => {
    expect(deviceTitle({ ...device, name: ' Work laptop ' })).toBe(
      'Work laptop',
    )
    expect(deviceTitle(device)).toBe('Pixel 8 · Android 15')
    expect(deviceTitle({ ...device, model: '' })).toBe('Android 15')
    expect(deviceTitle({ name: '', model: '', os: '', os_version: '' })).toBe(
      '',
    )
  })

  it.each([
    ['off', rules({ off: true }), 'off'],
    ['missing rules', undefined, 'off'],
    ['wait', rules({ after: new Date(NOW + HOUR).toISOString() }), 'wait'],
    ['past wait', rules({ after: new Date(NOW - HOUR).toISOString() }), null],
    ['none left', rules({ left: 0 }), 'used'],
    ['no limit', rules({ limit: 0, left: 0 }), null],
    ['unlimited', rules({ left: -1 }), null],
  ])('unbinding %s', (_name, given, block) => {
    expect(unbindBlock(given, NOW)).toBe(block)
  })

  it('says the rules of unbinding plainly', () => {
    expect(unbindRulesText(t, rules({ off: true }), 'ru', NOW)).toEqual([
      'Отвязать устройство может только провайдер.',
    ])
    expect(unbindRulesText(t, rules({ return_hours: 24 }), 'ru', NOW)).toEqual([
      'Можно отвязать ещё 1 из 2 за 7 дней.',
      'Подключиться снова отвязанное устройство сможет через 1 день.',
    ])
    expect(
      unbindRulesText(t, rules({ left: -1, return_hours: -1 }), 'ru', NOW),
    ).toEqual([
      'Отвязывать устройства можно без ограничений.',
      'Подключиться снова отвязанное устройство сможет, только если разрешит провайдер.',
    ])
    const after = new Date(NOW + HOUR).toISOString()
    expect(unbindRulesText(t, rules({ after }), 'ru', NOW)).toEqual([
      `Следующее устройство можно отвязать после ${formatDateTime(NOW + HOUR, 'ru')}.`,
      'Отвязанное устройство сможет подключиться снова сразу.',
    ])
  })
})

describe('codes', () => {
  it.each([
    ['offline', {}, 'Панель провайдера не ответила. Попробуйте позже.'],
    [
      'too_many_requests',
      { retryAfter: 90 },
      'Слишком много запросов. Попробуйте через 2 минуты.',
    ],
    ['too_many_requests', {}, 'Слишком много запросов. Попробуйте позже.'],
    [
      'report_later',
      { retryAfter: 3600 },
      'Следующее сообщение можно отправить через 60 минут.',
    ],
    ['unbind_cooldown', {}, 'Лимит отвязок пока исчерпан.'],
    ['unbind_off', {}, 'Отвязать устройство может только провайдер.'],
    ['reports_off', {}, 'Этот провайдер не принимает сообщения о проблемах.'],
    ['report_empty', {}, 'Напишите, что случилось.'],
    ['too_large', {}, 'Сообщение слишком большое. Отправьте его без логов.'],
    ['not_supported', {}, 'Панель провайдера этого не поддерживает.'],
    ['internal', {}, 'Что-то пошло не так. Попробуйте позже.'],
    ['not_mikan', {}, ''],
  ])('%s %o', (code, details, text) => {
    expect(mikanCodeText(t, code, 'ru', details)).toBe(text)
  })

  it('names when the next unbind is allowed', () => {
    const after = Math.floor(NOW / 1000) + 3600
    expect(mikanCodeText(t, 'unbind_cooldown', 'ru', { after })).toBe(
      `Следующее устройство можно отвязать после ${formatDateTime(after * 1000, 'ru')}.`,
    )
  })
})

describe('asking again', () => {
  const account = (over: Partial<main.MikanAccount>) =>
    ({ mikan: true, available: false, ...over }) as main.MikanAccount

  it.each([
    ['offline', 0, ACCOUNT_RETRY_MS],
    ['failed', 0, ACCOUNT_RETRY_MS],
    ['internal', 0, ACCOUNT_RETRY_MS],
    ['too_many_requests', 30, ACCOUNT_RETRY_MS],
    ['too_many_requests', 600, 600_000],
  ])(
    'asks again after a first read that failed: %s, wait %i s',
    (error, retryAfter, ms) => {
      expect(accountRetryMs(account({ error, retryAfter }))).toBe(ms)
    },
  )

  it('leaves an account that came, no mikan panel and a 404 alone', () => {
    expect(accountRetryMs(null)).toBe(false)
    expect(accountRetryMs(account({ mikan: false }))).toBe(false)
    expect(accountRetryMs(account({ available: true, error: 'offline' }))).toBe(
      false,
    )
    // A 404 comes as an account of a mikan panel with no state and no error.
    expect(accountRetryMs(account({}))).toBe(false)
    expect(accountRetryMs(account({ error: 'bad_request' }))).toBe(false)
  })
})

describe('report text', () => {
  it('counts and cuts letters as the panel does, not UTF-16 units', () => {
    expect(reportTextLength('я😀')).toBe(2)
    const long = '😀'.repeat(REPORT_TEXT_MAX + 5)
    expect(reportTextLength(limitReportText(long))).toBe(REPORT_TEXT_MAX)
    expect(limitReportText('short')).toBe('short')
  })
})

describe('report wait', () => {
  const result = (over: Partial<main.MikanActionResult>) =>
    ({ ok: false, ...over }) as main.MikanActionResult

  it.each([
    // 3 kept in an hour, 10 in a day, the tries of the hour, the panel busy.
    [3600],
    [86400],
    [1234],
    [60],
  ])('holds the reports for the %i s report_later names', (seconds) => {
    const until = reportWaitUntil(
      result({ code: 'report_later', retryAfter: seconds }),
      NOW,
    )
    expect(until).toBe(NOW + seconds * 1000)
    expect(reportWaitLeft(until, NOW)).toBe(seconds)
    expect(reportWaitLeft(until, NOW + seconds * 1000 - 1)).toBe(1)
    expect(reportWaitLeft(until, NOW + seconds * 1000)).toBe(0)
  })

  it('holds them for a 429 of the rate too', () => {
    expect(
      reportWaitUntil(
        result({ code: 'too_many_requests', retryAfter: 30 }),
        NOW,
      ),
    ).toBe(NOW + 30_000)
  })

  it('holds nothing for a report sent, refused otherwise or naming no wait', () => {
    for (const r of [
      result({ ok: true, reportId: 7 }),
      result({ code: 'reports_off' }),
      result({ code: 'failed', retryAfter: 1 }),
      result({ code: 'report_later' }),
    ])
      expect(reportWaitUntil(r, NOW)).toBeNull()
    expect(reportWaitLeft(null, NOW)).toBe(0)
  })
})

describe('report logs', () => {
  it('collects once: the preview and the send share one collection', async () => {
    let calls = 0
    const logs = reportLogsOnce(async () => ++calls)
    const [shown, sent] = await Promise.all([logs(), logs()])
    expect([shown, sent, await logs(), calls]).toEqual([1, 1, 1, 1])
  })

  it('asks again after a collection that failed', async () => {
    let calls = 0
    const logs = reportLogsOnce(async () => {
      calls += 1
      if (calls === 1) throw new Error('the bridge is gone')
      return calls
    })
    await expect(logs()).rejects.toThrow('the bridge is gone')
    expect(await logs()).toBe(2)
    expect(await logs()).toBe(2)
  })
})
