import { describe, expect, it } from 'vitest'

import type { main } from '../api/models'

import { activeNodeOf } from './activeNode'
import { sectionView } from './sections'

const groups = [
  {
    name: 'GLOBAL',
    type: 'Selector',
    proxies: ['VPN', 'Авто'],
    selected: 'VPN',
  },
  {
    name: 'VPN',
    type: 'Selector',
    proxies: ['Авто', 'srv-free', 'Быстрые'],
    selected: 'Быстрые',
  },
  {
    name: 'Авто',
    type: 'URLTest',
    proxies: ['srv-free'],
    selected: 'srv-free',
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
    sections: [{ id: 3, name: 'Быстрые', group: 'Быстрые' }],
  } as main.MikanSections,
  groups,
)

const picking = (group: string, node: string) =>
  groups.map((g) => (g.name === group ? { ...g, selected: node } : g))

describe('the node Home shows', () => {
  it('is the server inside the section the main group points at', () => {
    expect(activeNodeOf(groups, 'VPN', sections)).toBe('Быстрые -> 🇳🇱 XHTTP')
  })

  it('goes through the section from GLOBAL too', () => {
    expect(activeNodeOf(groups, 'GLOBAL', sections)).toBe('VPN -> 🇳🇱 XHTTP')
  })

  it('is the pick itself for anything but a section', () => {
    expect(activeNodeOf(picking('VPN', 'Авто'), 'VPN', sections)).toBe('Авто')
    expect(activeNodeOf(groups, 'Быстрые', sections)).toBe('🇳🇱 XHTTP')
    expect(activeNodeOf(groups, 'VPN', null)).toBe('Быстрые')
    expect(activeNodeOf(groups, 'GLOBAL', null)).toBe('VPN -> Быстрые')
  })

  it('is none without the group or its pick', () => {
    expect(activeNodeOf(groups, '', sections)).toBe('')
    expect(activeNodeOf(groups, 'Missing', sections)).toBe('')
    expect(activeNodeOf(picking('VPN', ''), 'VPN', sections)).toBe('')
    expect(activeNodeOf([], 'VPN', sections)).toBe('')
  })
})
