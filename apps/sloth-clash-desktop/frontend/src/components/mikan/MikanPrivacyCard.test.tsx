import { createInstance } from 'i18next'
import { renderToStaticMarkup } from 'react-dom/server'
import { I18nextProvider } from 'react-i18next'
import { beforeAll, describe, expect, it, vi } from 'vitest'

import ru from '../../locales/ru.json'

import { MikanPrivacyCard } from './MikanPrivacyCard'

// Prefs saved before the switch existed: no reachReports at all.
vi.mock('../../api/prefs', () => ({
  GetDesktopPrefs: vi.fn(() => Promise.resolve({ privacy: {} })),
}))
vi.mock('../../api/mikan', () => ({
  SetReachReportsEnabled: vi.fn((enabled: boolean) =>
    Promise.resolve({ privacy: { reachReports: enabled } }),
  ),
}))

const i18n = createInstance()
beforeAll(async () => {
  await i18n.init({
    lng: 'ru',
    resources: { ru: { translation: ru } },
    interpolation: { escapeValue: false },
  })
})

const render = () =>
  renderToStaticMarkup(
    <I18nextProvider i18n={i18n}>
      <MikanPrivacyCard />
    </I18nextProvider>,
  )

describe('MikanPrivacyCard', () => {
  it('shows the reach switch on by default, in Russian', () => {
    const html = render()
    expect(html).toContain('Что получает провайдер')
    expect(html).toContain('Сообщать, какие серверы доступны')
    expect(html).toMatch(/<m3e-switch[^>]*\schecked=""/)
    expect(html).not.toMatch(/<m3e-switch[^>]*\sdisabled/)
  })

  it('says what a report holds, what it never holds and when it goes', () => {
    const html = render()
    for (const key of [
      'lead',
      'toggleHint',
      'sends',
      'never',
      'when',
      'changes',
      'reports',
    ] as const) {
      expect(html).toContain(ru.mikanReach[key])
    }
    expect(html).not.toContain('mikanReach.')
  })
})
