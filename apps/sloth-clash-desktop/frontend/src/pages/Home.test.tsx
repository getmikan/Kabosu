import { createInstance } from 'i18next'
import type { ComponentProps, ReactElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { I18nextProvider } from 'react-i18next'
import { beforeAll, describe, expect, it } from 'vitest'

import type { main } from '../api/models'
import { OnlineLookupsContext } from '../hooks/useOnlineLookups'
import en from '../locales/en.json'
import homeCss from '../styles/home.css?raw'
import { activeNodeOf } from '../utils/activeNode'
import { extractNodeFlagIso } from '../utils/proxyNames'
import { sectionView } from '../utils/sections'

import { HomePage, SubscriptionAnnouncement } from './Home'

const i18n = createInstance()
beforeAll(async () => {
  await i18n.init({
    lng: 'en',
    resources: { en: { translation: en } },
    interpolation: { escapeValue: false },
  })
})

const noop = () => {}

// An announcement as a mikan panel sends it to Kabosu: up to five lines, a
// blank line between paragraphs and the spaces a line starts with.
const lines =
  '  тариф: 💻 Премиум\n\nосталось дней: 28\n    до 01.01.2027\nпродлить: /start'

// Online lookups as App gives them once prefs.json is read: on by default.
const render = (node: ReactElement, lookups: boolean | null = true) =>
  renderToStaticMarkup(
    <I18nextProvider i18n={i18n}>
      <OnlineLookupsContext value={lookups}>{node}</OnlineLookupsContext>
    </I18nextProvider>,
  )

const shownText = (html: string) =>
  /<p class="homeAnnouncementText[^"]*">([^<]*)<\/p>/.exec(html)?.[1]

describe('subscription announcement on Home', () => {
  it('shows the lines, the blank line and the indents as the panel sent them', () => {
    const html = render(<SubscriptionAnnouncement text={lines} onOpen={noop} />)
    expect(shownText(html)).toBe(lines)
  })

  it('keeps a one-line announcement and its link', () => {
    const html = render(
      <SubscriptionAnnouncement
        text="Скидка 20% до пятницы"
        url="https://t.me/support"
        onOpen={noop}
      />,
    )
    expect(shownText(html)).toBe('Скидка 20% до пятницы')
    expect(html).toContain('>Help<')
  })

  it('shows nothing for a blank announcement', () => {
    expect(
      render(<SubscriptionAnnouncement text={' \n '} onOpen={noop} />),
    ).toBe('')
  })

  it('fits five lines before it scrolls, breaks and indents kept', () => {
    const rule = /\.homeAnnouncementText\s*\{([^}]*)\}/.exec(homeCss)?.[1] ?? ''
    const px = (prop: string) =>
      Number(new RegExp(`${prop}:\\s*(\\d+)px`).exec(rule)?.[1])
    expect(rule).toMatch(/white-space:\s*pre-wrap/)
    expect(px('max-height')).toBeGreaterThanOrEqual(5 * px('line-height'))
  })
})

// A profile a mikan panel made with sections: the main group lists the
// sections' groups, "Для игр" before "Быстрые", against the header's order.
const groups = [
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
const sections = sectionView(
  {
    main: 'VPN',
    sections: [
      { id: 3, name: 'Быстрые', group: 'Быстрые' },
      { id: 5, name: 'Игры', group: 'Для игр' },
    ],
  } as main.MikanSections,
  groups,
)

// Home with its picker on group, as App gives it the groups and its node.
function home(group: string, lookups: boolean | null = true) {
  const activeNode = activeNodeOf(groups, group, sections)
  const server = activeNode.split(' -> ').pop() ?? ''
  return render(
    <HomePage
      state={{
        connection: { status: 'connected' },
        mode: { current: 'rule' },
        insight: {
          exitIp: '203.0.113.7',
          exitFlagIso2: 'NL',
          directIp: '198.51.100.20',
          directFlagIso2: 'DE',
        },
      }}
      activeProfile={{ id: 'p1', type: 'subscription', name: 'Mikan' }}
      service={null}
      linkToast=""
      error={null}
      updateSnap={null}
      homeUpdateTooltip=""
      homeAlertTooltip=""
      hasAnyProfile
      displayMode="rule"
      displayTraffic="proxy"
      connectBusy={false}
      connectVisual="connected"
      connectionLabel="Protected"
      showProtectedBadge
      homeTrafficHealthSubtitle=""
      nodePickerGroup={groups.find((g) => g.name === group)}
      proxyGroups={groups}
      sections={sections}
      pickerGroupName={group}
      activeNode={activeNode}
      activeNodeVisual={{ iso: extractNodeFlagIso(server), text: server }}
      showBuiltinProxyGroups={false}
      onOpenOperator={noop}
      onOpenImport={noop}
      onOpenSupport={noop}
      onOpenUpdate={noop}
      onOpenProfiles={noop}
      onOpenProxies={noop}
      onRefreshProfile={noop}
      profileRefreshBusy={false}
      onSetMode={noop}
      onSwitchTraffic={noop}
      onConnectClick={noop}
      onDisconnectClick={noop}
      onInstallService={noop}
      onRefreshService={noop}
      onSelectGroup={noop}
      onSelectNode={noop}
    />,
    lookups,
  )
}

// The options of a picker on Home: [value, the text it shows].
const options = (html: string, picker: string) => {
  const field = html.split(`class="m3Field ${picker}"`)[1] ?? ''
  const select = field.split('</m3e-form-field>')[0]
  return [
    ...select.matchAll(/<m3e-option value="([^"]*)"[^>]*>(.*?)<\/m3e-option>/g),
  ].map((m) => [m[1], m[2].replace(/<[^>]+>/g, '')])
}

const statusRow = (html: string, label: string) =>
  new RegExp(`>${label}</span><div class="statusRowValue">(.*?)</div>`)
    .exec(html)?.[1]
    ?.replace(/<[^>]+>/g, '')

describe('server sections on Home', () => {
  it('offers the sections’ groups in the header’s order under their names', () => {
    expect(options(home('VPN'), 'homePickerGroup')).toEqual([
      ['VPN', 'VPN'],
      ['Авто', 'Авто'],
      ['Быстрые', 'Быстрые'],
      ['Для игр', 'Игры'],
    ])
  })

  it('shows each section in the main group as the server it takes', () => {
    const html = home('VPN')
    expect(options(html, 'homePickerNode')).toEqual([
      ['Авто', 'Авто'],
      ['srv-free', 'srv-free'],
      ['Быстрые', 'Быстрые · XHTTP'],
      ['Для игр', 'Игры · Game'],
    ])
    expect(statusRow(html, en.ui.home.activeNode)).toBe('🇳🇱 XHTTP')
  })

  it('names the section the picker is on', () => {
    const html = home('Для игр')
    expect(statusRow(html, en.ui.home.pickGroup)).toBe('Игры')
    expect(options(html, 'homePickerNode')).toEqual([['🇩🇪 Game', 'Game']])
  })

  it('offers to point the main group at the section it does not point at', () => {
    // The select cannot pick the server it shows again; the button can.
    const button = `aria-label="${en.panel.useSection.replace('{{main}}', 'VPN')}"`
    expect(home('Для игр')).toContain(button)
    expect(home('Быстрые')).not.toContain(button)
    expect(home('VPN')).not.toContain(button)
  })
})

// A Desync-only profile as App gives it to Home: its hidden route groups are
// the only groups, Rule mode only.
const desyncGroups = [
  {
    name: 'KABOSU-DESYNC-YOUTUBE',
    type: 'Selector',
    proxies: ['KABOSU-DESYNC-YOUTUBE-s15f5cfcd23', 'PASS'],
    selected: 'KABOSU-DESYNC-YOUTUBE-s15f5cfcd23',
  },
]

function homeWith(over: Partial<ComponentProps<typeof HomePage>>) {
  return render(
    <HomePage
      state={{ connection: { status: 'connected' }, mode: { current: 'rule' } }}
      activeProfile={{
        id: 'd1',
        type: 'local',
        kind: 'desync-only',
        name: 'Desync only',
      }}
      service={null}
      linkToast=""
      error={null}
      updateSnap={null}
      homeUpdateTooltip=""
      homeAlertTooltip=""
      hasAnyProfile
      displayMode="rule"
      displayTraffic="proxy"
      connectBusy={false}
      connectVisual="connected"
      connectionLabel="Protected"
      showProtectedBadge
      homeTrafficHealthSubtitle=""
      nodePickerGroup={undefined}
      proxyGroups={desyncGroups}
      sections={null}
      pickerGroupName=""
      activeNode=""
      activeNodeVisual={{ iso: '', text: '' }}
      showBuiltinProxyGroups={false}
      onOpenOperator={noop}
      onOpenImport={noop}
      onOpenSupport={noop}
      onOpenUpdate={noop}
      onOpenProfiles={noop}
      onOpenProxies={noop}
      onRefreshProfile={noop}
      profileRefreshBusy={false}
      onSetMode={noop}
      onSwitchTraffic={noop}
      onConnectClick={noop}
      onDisconnectClick={noop}
      onInstallService={noop}
      onRefreshService={noop}
      onSelectGroup={noop}
      onSelectNode={noop}
      desyncOnly
      {...over}
    />,
  )
}

/** The routing modes Home offers, by their labels. */
const modes = (html: string) => {
  const group =
    html
      .split('aria-label="Routing mode"')[1]
      ?.split('</m3e-button-group>')[0] ?? ''
  return [...group.matchAll(/role="radio"[^>]*>([^<]*)<\/m3e-button>/g)].map(
    (m) => m[1],
  )
}

describe('Desync on Home', () => {
  it('a Desync-only profile: no servers to pick, Rule mode only', () => {
    const html = homeWith({})
    expect(html).toContain('Desync only · no VPN')
    expect(html).not.toContain('homePickerGroup')
    expect(html).not.toContain('KABOSU-DESYNC')
    expect(statusRow(html, 'Active node')).toBe('None · Desync routes only')
    expect(statusRow(html, 'Pick group')).toBeUndefined()
    expect(modes(html)).toEqual(['Rule'])
    // A VPN profile keeps both.
    expect(modes(home('VPN'))).toEqual(['Rule', 'Global'])
  })

  it('shows what Desync covers and opens it', () => {
    const html = homeWith({
      desyncSummary: {
        services: [
          { key: 'youtube', name: 'YouTube', tone: 'ok' },
          { key: 'custom', name: 'My rules 2', tone: 'pending' },
        ],
        tooltip: 'YouTube: HTTPS available · automatic',
      },
      onOpenDesync: noop,
    })
    expect(html).toMatch(/class="[^"]*homeDesyncChip/)
    expect(html).toMatch(/data-tone="ok" data-service="youtube"/)
    expect(html).toContain('My rules 2')
  })

  it('with no profile yet: offers Desync without a subscription', () => {
    const html = homeWith({
      hasAnyProfile: false,
      activeProfile: null,
      desyncOnly: false,
      onStartDesyncOnly: noop,
    })
    expect(html).toContain('No VPN subscription?')
    expect(html).toContain('Unblock YouTube &amp; Discord without VPN')
  })
})

describe('exit IP and flags on Home', () => {
  it('shows the addresses and loads the flags while the lookups are on', () => {
    const html = home('VPN')
    expect(statusRow(html, en.ui.home.insightExit)).toBe('203.0.113.7')
    expect(statusRow(html, en.ui.home.insightDirect)).toBe('198.51.100.20')
    expect(html).toContain('https://flagcdn.com/w20/nl.png')
  })

  it('says Off and asks flagcdn.com for nothing once they are turned off', () => {
    const html = home('VPN', false)
    expect(statusRow(html, en.ui.home.insightExit)).toBe(en.ui.home.lookupsOff)
    expect(statusRow(html, en.ui.home.insightDirect)).toBe(
      en.ui.home.lookupsOff,
    )
    expect(html).not.toContain('flagcdn.com')
  })

  it('loads no flag before the saved choice is known', () => {
    expect(home('VPN', null)).not.toContain('flagcdn.com')
  })
})

describe('kill switch holding on Home', () => {
  const holding = (status: string, active: boolean) =>
    homeWith({
      state: {
        connection: { status },
        mode: { current: 'rule' },
        killSwitch: { active },
      } as main.AppState,
    })

  /** The notice under the connection card, if Home shows one. */
  const notice = (html: string) =>
    html.split('homeConnError')[1]?.split('</div>')[0]

  it('says the block holds and offers Disconnect after a cut-off session', () => {
    // Kabosu took the block over from the run an update ended and has not
    // reconnected yet.
    const box = notice(holding('disconnected', true)) ?? ''
    expect(box).toContain(en.ui.home.killSwitchHolding)
    expect(box).toContain(`>${en.ui.home.disconnect}<`)
  })

  it('says nothing while connecting or with no block', () => {
    expect(notice(holding('connecting', true))).toBeUndefined()
    expect(notice(holding('disconnected', false))).toBeUndefined()
  })
})
