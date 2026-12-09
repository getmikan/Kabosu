import { createInstance } from 'i18next'
import { renderToStaticMarkup } from 'react-dom/server'
import { I18nextProvider } from 'react-i18next'
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'

import type { main } from '../api/models'
import ru from '../locales/ru.json'
import { ProxiesPage } from '../pages/Proxies'
import { sectionView } from '../utils/sections'

import { OperatorModal } from './OperatorModal'
import { ProfileContextMenu } from './ProfileContextMenu'
import { ServerGroups } from './ServerGroups'

const i18n = createInstance()
beforeAll(async () => {
  await i18n.init({
    lng: 'ru',
    resources: { ru: { translation: ru } },
    interpolation: { escapeValue: false },
  })
})
const render = (element: React.ReactNode) =>
  renderToStaticMarkup(<I18nextProvider i18n={i18n}>{element}</I18nextProvider>)

type ProxiesProps = Parameters<typeof ProxiesPage>[0]

// ProxiesPage as App renders it: the panel's props are named by every test,
// as App has to pass them; the rest are an empty page's.
const proxiesPage = (
  props: Partial<ProxiesProps> &
    Pick<ProxiesProps, 'panel' | 'profileID' | 'hideGlobalMode' | 'sections'>,
) => (
  <ProxiesPage
    groups={[]}
    activeGroup=""
    connectionStatus="connected"
    displayMode="rule"
    showBuiltin={false}
    proxyDelayBusy={{}}
    proxyDelayMap={{}}
    proxyDelayErr={{}}
    error={null}
    onRefreshProxies={vi.fn()}
    onToggleShowBuiltin={vi.fn()}
    onSetMode={vi.fn()}
    onSelectNode={vi.fn()}
    onSelectGroup={vi.fn()}
    onPingAll={vi.fn()}
    {...props}
  />
)

// A profile a mikan panel made with sections: the main group lists the
// sections' groups, "Для игр" before "Быстрые", against the header's order.
const sectionGroups = [
  {
    name: 'VPN',
    type: 'Selector',
    proxies: ['Авто', 'srv-free', 'Для игр', 'Быстрые'],
    selected: 'Быстрые',
  },
  {
    name: 'Авто',
    type: 'URLTest',
    proxies: ['srv-free'],
    selected: 'srv-free',
  },
  {
    name: 'Для игр',
    type: 'Selector',
    proxies: ['🇩🇪 Game'],
    selected: '🇩🇪 Game',
  },
  {
    name: 'Быстрые',
    type: 'Selector',
    proxies: ['🇳🇱 Vision', '🇳🇱 XHTTP'],
    selected: '🇳🇱 XHTTP',
  },
]
const sectionsHeader = {
  main: 'VPN',
  sections: [
    { id: 3, name: 'Быстрые', group: 'Быстрые' },
    { id: 5, name: 'Игры', group: 'Для игр' },
  ],
} as main.MikanSections

const shown = (html: string, cls: string) =>
  [...html.matchAll(new RegExp(`class="${cls}"[^>]*>([^<]*)<`, 'g'))].map(
    (m) => m[1],
  )

describe('panel headers in the desktop UI', () => {
  it('shows native quota, packages, reset and exhaustion with a billing action', () => {
    const html = render(
      <ServerGroups
        metadata={
          {
            resetsAt: 1793491200,
            groups: [
              {
                id: 3,
                name: 'Premium',
                mode: 'own',
                used: 1024,
                left: 0,
                limit: 1024,
                extra: 128,
                exhausted: true,
              },
            ],
          } as main.MikanGroups
        }
        pageUrl="https://billing.example.test"
        onOpen={vi.fn()}
      />,
    )
    expect(html).toContain('Трафик группы закончился')
    expect(html).toContain('value="100"')
    expect(html).toContain('Добавить трафик')
    expect(html).toContain('Пакеты:')
  })
  it('escapes operator-controlled labels', () => {
    const html = render(
      <ServerGroups
        metadata={
          {
            groups: [
              {
                id: 1,
                name: '<script>alert(1)</script>',
                mode: 'unlimited',
                used: 0,
                extra: 0,
                exhausted: false,
              },
            ],
          } as main.MikanGroups
        }
        onOpen={vi.fn()}
      />,
    )
    expect(html).toContain('&lt;script&gt;')
    expect(html).not.toContain('<script>')
  })
  it('does not invent server quotas without a supported header', () => {
    expect(render(<ServerGroups onOpen={vi.fn()} />)).toBe('')
  })
  it('disables URL copying and script editing under per-profile policies', () => {
    const html = render(
      <ProfileContextMenu
        target={{ id: 'one', name: 'A', x: 0, y: 0 }}
        profile={{
          url: 'https://panel.example.test/sub',
          panel: {
            shareLinksLocked: true,
            brand: { lockConfigScript: true } as main.BrandManifest,
          } as main.SubscriptionPanel,
        }}
        onUpdate={vi.fn()}
        onEditInfo={vi.fn()}
        onCopyUrl={vi.fn()}
        onOpenRules={vi.fn()}
        onDelete={vi.fn()}
        onOpenExtendConfig={vi.fn()}
        onOpenProxyGroups={vi.fn()}
        onOpenScript={vi.fn()}
        onOpenEditFile={vi.fn()}
      />,
    )
    expect(html).toMatch(
      /<button[^>]*disabled=""[^>]*>Копировать URL подписки<\/button>/,
    )
    expect(html).toContain('Провайдер отключил скрипты')
  })
  it('never offers global routing when the operator pins rule mode', () => {
    const html = render(
      proxiesPage({
        panel: undefined,
        profileID: undefined,
        hideGlobalMode: true,
        sections: null,
      }),
    )
    expect(html).not.toContain(`>${ru.ui.common.global}<`)
    expect(html).toContain('Вид групп')
  })
  it('labels and filters servers by the panel’s server groups on Proxies', () => {
    const html = render(
      proxiesPage({
        panel: {
          groups: {
            groups: [
              {
                id: 3,
                name: 'Premium',
                mode: 'own',
                used: 0,
                extra: 0,
                exhausted: true,
                proxies: ['🇳🇱 Vision'],
              },
            ],
          },
          brand: { proxyGroupLayout: 'dropdown' },
        } as main.SubscriptionPanel,
        profileID: 'profile-1',
        hideGlobalMode: undefined,
        sections: null,
        groups: [
          {
            name: 'VPN',
            type: 'Selector',
            proxies: ['🇳🇱 Vision', 'srv-free'],
            selected: 'srv-free',
          },
        ],
      }),
    )
    expect(html).toContain(`aria-label="${ru.panel.serverGroups}"`)
    expect(html).toMatch(/class="pxNodeTag"[^>]*>Premium</)
  })
  it('renders an operator page with account fallback and fixed app attribution', () => {
    const html = render(
      <OperatorModal
        embedded
        open
        branding={
          {
            manifest: { enabled: true, name: 'Operator' } as main.BrandManifest,
          } as main.ActiveBranding
        }
        activeProfile={{
          panel: {
            webPageUrl: 'https://billing.example.test/me',
          } as main.SubscriptionPanel,
        }}
        deviceIdentity={null}
        appVersion="test"
        coreVersion="dev"
        serviceVersion=""
        lightUI
        onClose={vi.fn()}
        onBrowserOpen={vi.fn()}
      />,
    )
    expect(html).toContain('operatorPageCard')
    expect(html).toContain('Powered by Kabosu · Citrus')
    expect(html).not.toContain('aria-modal="true"')
  })
})

describe('server sections on Proxies', () => {
  const sections = sectionView(sectionsHeader, sectionGroups)
  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('lists the sections’ groups in the header’s order under their names', () => {
    const html = render(
      proxiesPage({
        panel: { sections: sectionsHeader } as main.SubscriptionPanel,
        profileID: 'profile-1',
        hideGlobalMode: undefined,
        sections,
        groups: sectionGroups,
      }),
    )
    expect(shown(html, 'pxName')).toEqual(['VPN', 'Авто', 'Быстрые', 'Игры'])
    expect(html).toContain('title="Для игр"')
    expect(shown(html, 'pxChip')).toEqual([ru.panel.section, ru.panel.section])
    // The main group goes through the section it points at.
    expect(shown(html, 'pxCurrentName')[0]).toBe('Быстрые · XHTTP')
  })

  it('shows the sections in the main group as the server each one takes', () => {
    const html = render(
      proxiesPage({
        panel: {
          sections: sectionsHeader,
          brand: { proxyGroupLayout: 'dropdown' },
        } as main.SubscriptionPanel,
        profileID: 'profile-1',
        hideGlobalMode: undefined,
        sections,
        groups: sectionGroups,
      }),
    )
    expect(shown(html, 'pxNodeName')).toEqual([
      'Авто',
      'srv-free',
      'Быстрые · XHTTP',
      'Игры · Game',
    ])
  })

  it('says that a pick inside a section also switches the main group', () => {
    vi.stubGlobal('localStorage', {
      getItem: (key: string) =>
        key === 'slothProxies.open' ? 'Для игр' : null,
      setItem: vi.fn(),
    })
    const html = render(
      proxiesPage({
        panel: { sections: sectionsHeader } as main.SubscriptionPanel,
        profileID: 'profile-1',
        hideGlobalMode: undefined,
        sections,
        groups: sectionGroups,
      }),
    )
    expect(html).toContain(ru.panel.sectionHint.replace('{{main}}', 'VPN'))
    expect(shown(html, 'pxNodeName')).toEqual(['Game'])
  })

  it('keeps the profile’s groups as they are without sections', () => {
    const html = render(
      proxiesPage({
        panel: undefined,
        profileID: 'profile-1',
        hideGlobalMode: undefined,
        sections: null,
        groups: sectionGroups,
      }),
    )
    expect(shown(html, 'pxName')).toEqual(['VPN', 'Авто', 'Для игр', 'Быстрые'])
    expect(html).not.toContain(ru.panel.section)
    expect(shown(html, 'pxCurrentName')[0]).toBe('Быстрые')
  })
})

describe('the layout of the groups on Proxies', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
  })
  const stored = (values: Record<string, string>) =>
    vi.stubGlobal('localStorage', {
      getItem: (key: string) => values[key] ?? null,
      setItem: vi.fn(),
    })
  const page = () =>
    render(
      proxiesPage({
        panel: undefined,
        profileID: 'profile-1',
        hideGlobalMode: undefined,
        sections: null,
        groups: sectionGroups,
      }),
    )

  it('keeps the layout picked before it was kept per profile', () => {
    // Releases before kept one pick for every profile, under the key without an id.
    stored({ 'kabosu.groupLayout.': 'dropdown' })
    expect(shown(page(), 'pxName')).toEqual(['VPN'])
  })

  it('takes the profile’s own pick first', () => {
    stored({
      'kabosu.groupLayout.': 'dropdown',
      'kabosu.groupLayout.profile-1': 'tabs',
    })
    expect(shown(page(), 'pxName')).toEqual([
      'VPN',
      'Авто',
      'Для игр',
      'Быстрые',
    ])
  })
})
