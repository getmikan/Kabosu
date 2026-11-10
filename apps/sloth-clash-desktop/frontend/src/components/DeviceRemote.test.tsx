import { createInstance } from 'i18next'
import { renderToStaticMarkup } from 'react-dom/server'
import { I18nextProvider } from 'react-i18next'
import { beforeAll, describe, expect, it } from 'vitest'

import type { companion } from '../api/models'
import ru from '../locales/ru.json'

import { DeviceRemote } from './DeviceRemote'

const i18n = createInstance()
beforeAll(async () => {
  await i18n.init({
    lng: 'ru',
    resources: { ru: { translation: ru } },
    interpolation: { escapeValue: false },
  })
})

describe('DeviceRemote first paint', () => {
  it('shows the device, a connecting stream and skeletons while status loads', () => {
    const html = renderToStaticMarkup(
      <I18nextProvider i18n={i18n}>
        <DeviceRemote
          agent={
            {
              deviceId: 'dev-1',
              name: '<b>TV</b>',
              paired: true,
            } as companion.AgentInfo
          }
          onAgentsChanged={() => {}}
          onForgotten={() => {}}
        />
      </I18nextProvider>,
    )
    // Device-controlled name is escaped.
    expect(html).toContain('&lt;b&gt;TV&lt;/b&gt;')
    expect(html).toContain('Подключение…')
    expect(html).toContain('m3e-skeleton')
    expect(html).not.toContain('>…<')
    // Power buttons wait for the status before they can be pressed.
    expect(html).toMatch(
      /<m3e-button[^>]*disabled[^>]*>(?:(?!<\/m3e-button>).)*Включить/s,
    )
    // Unpair asks first: the confirmation dialog exists but is closed.
    expect(html).toContain('Отвязать')
    expect(html).not.toContain('Устройство попросят отозвать')
  })
})
