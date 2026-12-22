import { createInstance } from 'i18next'
import type { ComponentProps } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { I18nextProvider } from 'react-i18next'
import { beforeAll, describe, expect, it } from 'vitest'

import en from '../locales/en.json'

import { ImportProfileModal } from './ImportProfileModal'

const i18n = createInstance()
beforeAll(async () => {
  await i18n.init({
    lng: 'en',
    resources: { en: { translation: en } },
    interpolation: { escapeValue: false },
  })
})

const noop = () => {}

function render(props: Partial<ComponentProps<typeof ImportProfileModal>>) {
  return renderToStaticMarkup(
    <I18nextProvider i18n={i18n}>
      <ImportProfileModal
        open
        title="Add subscription"
        blurb=""
        mode="url"
        url="https://sub.example.com/s/token"
        name=""
        content=""
        busy={false}
        onModeChange={noop}
        onUrlChange={noop}
        onNameChange={noop}
        onContentChange={noop}
        onPasteFromClipboard={noop}
        onClose={noop}
        onSubmit={noop}
        {...props}
      />
    </I18nextProvider>,
  )
}

const choice = (
  over: Partial<ComponentProps<typeof ImportProfileModal>['desync']> = {},
) => ({
  checked: false,
  denied: false,
  checking: false,
  onChange: noop,
  ...over,
})

const checkbox = (html: string) => /<m3e-checkbox[^>]*>/.exec(html)?.[0] ?? ''

describe('Connect Desync when adding a subscription', () => {
  it('is offered unchecked: the user chooses it', () => {
    const html = render({ desync: choice() })
    expect(html).toContain('Connect Desync')
    expect(checkbox(html)).not.toMatch(/checked=""/)
    expect(checkbox(html)).not.toMatch(/disabled=""/)
  })

  it('is not offered when this build cannot run Desync, or for a pasted config', () => {
    expect(render({})).not.toContain('<m3e-checkbox')
    expect(render({ desync: choice(), mode: 'paste' })).not.toContain(
      '<m3e-checkbox',
    )
  })

  it('stays off and says why when the provider denies it', () => {
    const html = render({ desync: choice({ checked: true, denied: true }) })
    expect(checkbox(html)).not.toMatch(/checked=""/)
    expect(checkbox(html)).toMatch(/disabled=""/)
    expect(html).toContain(
      en.ui.profiles.importModal.desyncDenied.replace(/'/g, '&#x27;'),
    )
  })

  it('waits while the provider is asked', () => {
    const html = render({ desync: choice({ checked: false, checking: true }) })
    expect(checkbox(html)).toMatch(/disabled=""/)
    expect(html).toContain(en.ui.profiles.importModal.desyncChecking)
  })
})

describe('Desync without a subscription', () => {
  it('offers the Desync-only profile from the add dialog', () => {
    const html = render({ onStartDesyncOnly: noop })
    expect(html).toContain(en.ui.profiles.importModal.desyncAltQuestion)
    expect(html).toContain(en.ui.profiles.importModal.desyncAltLink)
  })

  it('not in a build that hides local profiles', () => {
    const html = render({ onStartDesyncOnly: noop, hidePaste: true })
    expect(html).not.toContain(en.ui.profiles.importModal.desyncAltLink)
  })
})
