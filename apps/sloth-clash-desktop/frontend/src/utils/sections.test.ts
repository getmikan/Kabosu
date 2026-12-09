import { describe, expect, it } from 'vitest'

import type { main } from '../api/models'

import { nodeDisplayName } from './proxyNames'
import {
  groupTitle,
  mainGroupFor,
  orderBySections,
  pickShown,
  picksFor,
  sectionEntry,
  sectionName,
  sectionReuse,
  sectionUnused,
  sectionView,
  sendPicks,
} from './sections'

// A profile a mikan panel made with sections (mikan #347): the main group
// lists "Авто", a country, a server outside the sections and the sections'
// groups; the sections' servers are in their groups only.
const groups = [
  {
    name: 'VPN',
    type: 'Selector',
    proxies: ['Авто', '🇳🇱 Нидерланды', 'srv-free', 'Для игр', 'Быстрые'],
    selected: 'Быстрые',
  },
  {
    name: 'Авто',
    type: 'URLTest',
    proxies: ['srv-free', '🇳🇱 Vision'],
    selected: 'srv-free',
  },
  {
    name: '🇳🇱 Нидерланды',
    type: 'URLTest',
    proxies: ['🇳🇱 Vision'],
    selected: '🇳🇱 Vision',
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
  {
    name: 'PROXY',
    type: 'Selector',
    proxies: ['VPN'],
    selected: 'VPN',
    hidden: true,
  },
]

// X-Mikan-Sections of that profile, its sections in the panel's order; the
// last one has no group in this profile.
const sections = {
  main: 'VPN',
  sections: [
    {
      id: 3,
      name: 'Быстрые',
      group: 'Быстрые',
      proxies: ['🇳🇱 Vision', '🇳🇱 XHTTP'],
    },
    { id: 5, name: 'Игры', group: 'Для игр' },
    { id: 7, name: 'Резерв', group: 'Резерв' },
    { id: 9, name: 'Без группы' },
  ],
} as main.MikanSections

const view = sectionView(sections, groups)
const names = (list: { name: string }[]) => list.map((g) => g.name)

describe('sections of a mikan panel in the profile', () => {
  it('knows the sections whose groups the profile has', () => {
    expect(view?.main).toBe('VPN')
    expect([...(view?.groups.keys() ?? [])]).toEqual(['Быстрые', 'Для игр'])
    expect(sectionName(view, 'Для игр')).toBe('Игры')
    expect(sectionName(view, 'VPN')).toBeUndefined()
    expect(groupTitle(view, 'Для игр')).toBe('Игры')
    expect(groupTitle(view, 'VPN')).toBe('VPN')
    expect(groupTitle(null, 'Для игр')).toBe('Для игр')
  })

  it('shows nothing of sections without the header or their groups', () => {
    expect(sectionView(undefined, groups)).toBeNull()
    expect(sectionView({ sections: [] } as never, groups)).toBeNull()
    expect(
      sectionView(
        { main: 'VPN', sections: [{ id: 1, name: 'A', group: 'A' }] } as never,
        groups,
      ),
    ).toBeNull()
  })

  it('forgets a main group the profile lacks', () => {
    const lost = sectionView(
      { ...sections, main: 'Main' } as main.MikanSections,
      groups,
    )
    expect(lost?.main).toBe('')
    expect(mainGroupFor(lost, groups, 'Быстрые')).toBe('')
    expect(picksFor(lost, groups, 'Быстрые', '🇳🇱 Vision')).toEqual([
      ['Быстрые', '🇳🇱 Vision'],
    ])
  })

  it('puts the sections’ groups in the header’s order, the rest in the profile’s', () => {
    expect(names(orderBySections(view, groups, (g) => g.name))).toEqual([
      'VPN',
      'Авто',
      '🇳🇱 Нидерланды',
      'Быстрые',
      'Для игр',
      'PROXY',
    ])
    expect(orderBySections(view, groups[0].proxies, (p) => p)).toEqual([
      'Авто',
      '🇳🇱 Нидерланды',
      'srv-free',
      'Быстрые',
      'Для игр',
    ])
    const plain = orderBySections(null, groups, (g) => g.name)
    expect(names(plain)).toEqual(names(groups))
    expect(plain).not.toBe(groups)
  })
})

describe('a pick inside a section', () => {
  it('points the main group at the section’s group', () => {
    expect(mainGroupFor(view, groups, 'Для игр')).toBe('VPN')
    expect(picksFor(view, groups, 'Для игр', '🇩🇪 Game')).toEqual([
      ['Для игр', '🇩🇪 Game'],
      ['VPN', 'Для игр'],
    ])
  })

  it('is an ordinary pick in any other group', () => {
    for (const group of ['VPN', 'Авто', 'PROXY', 'Резерв']) {
      expect(mainGroupFor(view, groups, group)).toBe('')
    }
    expect(picksFor(view, groups, 'VPN', 'Авто')).toEqual([['VPN', 'Авто']])
    expect(picksFor(null, groups, 'Быстрые', '🇳🇱 Vision')).toEqual([
      ['Быстрые', '🇳🇱 Vision'],
    ])
  })

  it('is worth making for the server already picked in an unused section', () => {
    expect(sectionUnused(view, groups, 'Для игр')).toBe(true)
    expect(sectionUnused(view, groups, 'Быстрые')).toBe(false)
    expect(sectionUnused(view, groups, 'Авто')).toBe(false)
    expect(sectionUnused(null, groups, 'Для игр')).toBe(false)
  })

  it('can be made again to point the main group at an unused section', () => {
    expect(sectionReuse(view, groups, 'Для игр')).toEqual([
      'Для игр',
      '🇩🇪 Game',
    ])
    expect(sectionReuse(view, groups, 'Быстрые')).toBeNull()
    expect(sectionReuse(view, groups, 'Авто')).toBeNull()
    const unpicked = groups.map((g) =>
      g.name === 'Для игр' ? { ...g, selected: '' } : g,
    )
    expect(sectionReuse(view, unpicked, 'Для игр')).toBeNull()
  })

  it('leaves a main group alone that cannot pick the section', () => {
    const unlisted = groups.map((g) =>
      g.name === 'VPN' ? { ...g, proxies: ['Авто', 'Быстрые'] } : g,
    )
    expect(mainGroupFor(view, unlisted, 'Для игр')).toBe('')
    const auto = groups.map((g) =>
      g.name === 'VPN' ? { ...g, type: 'URLTest' } : g,
    )
    expect(mainGroupFor(view, auto, 'Быстрые')).toBe('')
  })
})

describe('sending the picks to the core', () => {
  // A core of a test: it writes what it gets and refuses the group refuses names.
  const core = (refuses = '') => {
    const got: string[] = []
    const send = async (group: string, node: string) => {
      got.push(`${group}=${node}`)
      if (group === refuses) throw new Error(`refused ${group}`)
    }
    return { got, send }
  }
  const picks = () => picksFor(view, groups, 'Для игр', '🇩🇪 Game')

  it('sends the section’s server before the main group’s move', async () => {
    const { got, send } = core()
    const made: string[][] = []
    await sendPicks(picks(), send, (taken) =>
      made.push(taken.map((p) => p.join('='))),
    )
    expect(got).toEqual(['Для игр=🇩🇪 Game', 'VPN=Для игр'])
    expect(made).toEqual([['Для игр=🇩🇪 Game', 'VPN=Для игр']])
  })

  it('stops at a refused pick and keeps only those the core took', async () => {
    const main = core('VPN')
    const made: string[][] = []
    await expect(
      sendPicks(picks(), main.send, (taken) =>
        made.push(taken.map((p) => p.join('='))),
      ),
    ).rejects.toThrow('refused VPN')
    expect(made).toEqual([['Для игр=🇩🇪 Game']])

    // The main group is not moved to a section whose server was refused.
    const server = core('Для игр')
    made.length = 0
    await expect(
      sendPicks(picks(), server.send, (taken) =>
        made.push(taken.map((p) => p.join('='))),
      ),
    ).rejects.toThrow('refused Для игр')
    expect(server.got).toEqual(['Для игр=🇩🇪 Game'])
    expect(made).toEqual([])
  })
})

describe('the profile of a mikan panel with sections', () => {
  // The panel's own profile of a client with servers in two sections (its
  // golden multi-sections_all.clash.yaml) and the header it sends with it.
  const panelGroups = [
    {
      name: 'VPN',
      type: 'Selector',
      proxies: ['Auto', '🇳🇱 Нидерланды', '🇺🇸 США', 'srv', 'Быстрые', 'Резерв'],
      selected: 'Auto',
    },
    { name: 'Auto', type: 'Fallback', proxies: ['srv'], selected: 'srv' },
    { name: '🇳🇱 Нидерланды', type: 'URLTest', proxies: ['srv'] },
    { name: '🇺🇸 США', type: 'URLTest', proxies: ['srv'] },
    {
      name: 'Быстрые',
      type: 'Selector',
      proxies: ['🇳🇱 VLESS Vision', 'Особый'],
      selected: '🇳🇱 VLESS Vision',
    },
    {
      name: 'Резерв',
      type: 'Selector',
      proxies: ['🇳🇱 Hysteria2', '🇺🇸 TUIC'],
      selected: '🇳🇱 Hysteria2',
    },
    {
      name: '🤖 ChatGPT · Claude · Gemini',
      type: 'Selector',
      proxies: ['VPN'],
    },
    { name: 'PROXY', type: 'Selector', proxies: ['VPN'], hidden: true },
  ]
  const panelView = sectionView(
    {
      main: 'VPN',
      sections: [
        {
          id: 5,
          name: 'Быстрые',
          group: 'Быстрые',
          proxies: ['🇳🇱 VLESS Vision', 'Особый'],
        },
        {
          id: 3,
          name: 'Резерв',
          group: 'Резерв',
          proxies: ['🇳🇱 Hysteria2', '🇺🇸 TUIC'],
        },
      ],
    } as main.MikanSections,
    panelGroups,
  )

  it('keeps its order and points VPN at the section picked in', () => {
    expect(
      names(orderBySections(panelView, panelGroups, (g) => g.name)),
    ).toEqual(names(panelGroups))
    expect(
      orderBySections(panelView, panelGroups[0].proxies, (p) => p),
    ).toEqual(panelGroups[0].proxies)
    expect(picksFor(panelView, panelGroups, 'Резерв', '🇺🇸 TUIC')).toEqual([
      ['Резерв', '🇺🇸 TUIC'],
      ['VPN', 'Резерв'],
    ])
    expect(sectionReuse(panelView, panelGroups, 'Быстрые')).toEqual([
      'Быстрые',
      '🇳🇱 VLESS Vision',
    ])
  })
})

describe('the server a pick of a section goes through', () => {
  it('is the one picked in the section’s group', () => {
    expect(sectionEntry(view, groups, 'Быстрые')).toEqual({
      section: 'Быстрые',
      server: '🇳🇱 XHTTP',
    })
    expect(sectionEntry(view, groups, 'Для игр')).toEqual({
      section: 'Игры',
      server: '🇩🇪 Game',
    })
  })

  it('is no section’s for a pick of anything else', () => {
    for (const pick of ['Авто', '🇳🇱 Vision', 'VPN', 'Резерв']) {
      expect(sectionEntry(view, groups, pick)).toBeNull()
    }
    expect(sectionEntry(null, groups, 'Быстрые')).toBeNull()
  })

  it('shows as the section and that server, with the server’s flag', () => {
    expect(pickShown(view, groups, 'Для игр', nodeDisplayName)).toEqual({
      iso: 'DE',
      text: 'Игры · Game',
    })
    expect(pickShown(view, groups, '🇳🇱 Vision', nodeDisplayName)).toEqual({
      iso: 'NL',
      text: 'Vision',
    })
    const unpicked = groups.map((g) =>
      g.name === 'Быстрые' ? { ...g, selected: '' } : g,
    )
    expect(pickShown(view, unpicked, 'Быстрые', nodeDisplayName)).toEqual({
      iso: '',
      text: 'Быстрые',
    })
  })
})
