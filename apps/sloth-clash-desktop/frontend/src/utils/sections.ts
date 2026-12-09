import type { main } from '../api/models'

import { extractNodeFlagIso } from './proxyNames'

/** A proxy group as the core lists it, or as the profile has it before Connect. */
export type GroupLike = {
  name?: unknown
  type?: unknown
  proxies?: unknown
  selected?: unknown
}

/** A pick of a node in a group: [group, node]. */
export type ProxyPick = readonly [group: string, node: string]

/** The section a group of the profile stands for, and its place in the header. */
export type SectionOfGroup = { name: string; index: number }

/**
 * The sections of a mikan panel's subscription (X-Mikan-Sections, mikan #347)
 * as far as the profile has them. A section shows only through its group of
 * the profile, and the main group counts only if the profile has it: without
 * them the groups show as for any other subscription.
 */
export type SectionView = {
  /** The main group, which lists the sections' groups; '' if the profile lacks it. */
  main: string
  /** The section of each section's group the profile has, by the group's name. */
  groups: ReadonlyMap<string, SectionOfGroup>
}

/** A group's name, '' for none. */
export const groupNameOf = (group: GroupLike | undefined) =>
  String(group?.name ?? '')

const findGroup = (groups: readonly GroupLike[], name: string) =>
  groups.find((g) => groupNameOf(g) === name)

/** null when the profile has no group of any section. */
export function sectionView(
  sections: main.MikanSections | undefined,
  groups: readonly GroupLike[],
): SectionView | null {
  const present = new Set(groups.map(groupNameOf))
  const byGroup = new Map<string, SectionOfGroup>()
  sections?.sections?.forEach((section, index) => {
    const group = section.group ?? ''
    if (group && present.has(group) && !byGroup.has(group))
      byGroup.set(group, { name: section.name, index })
  })
  if (byGroup.size === 0) return null
  const mainGroup = sections?.main ?? ''
  return { main: present.has(mainGroup) ? mainGroup : '', groups: byGroup }
}

/** The name of the section a group stands for; undefined for other groups. */
export function sectionName(
  view: SectionView | null,
  group: string,
): string | undefined {
  return view?.groups.get(group)?.name
}

/** The name a group shows under: its section's, else its own. */
export function groupTitle(view: SectionView | null, group: string): string {
  return sectionName(view, group) ?? group
}

/**
 * items with the sections' groups in the header's order. They take the places
 * the sections' groups had among items, so the rest keeps the profile's order.
 */
export function orderBySections<T>(
  view: SectionView | null,
  items: readonly T[],
  key: (item: T) => string,
): T[] {
  const out = [...items]
  if (!view) return out
  const places = out.flatMap((item, i) =>
    view.groups.has(key(item)) ? [i] : [],
  )
  const index = (item: T) => view.groups.get(key(item))?.index ?? 0
  const inOrder = places
    .map((i) => items[i])
    .sort((a, b) => index(a) - index(b))
  places.forEach((place, k) => {
    out[place] = inOrder[k]
  })
  return out
}

/**
 * The main group a pick inside group must point at group too: the servers of
 * a section reach no traffic but through the main group. '' when group is no
 * section's or the main group cannot pick it: then the pick is an ordinary one.
 */
export function mainGroupFor(
  view: SectionView | null,
  groups: readonly GroupLike[],
  group: string,
): string {
  if (!view?.main || !view.groups.has(group)) return ''
  const mainGroup = findGroup(groups, view.main)
  const choices = Array.isArray(mainGroup?.proxies) ? mainGroup.proxies : []
  const selectable = String(mainGroup?.type ?? '') === 'Selector'
  return selectable && choices.includes(group) ? view.main : ''
}

/**
 * Whether group is a section's group the main group could point at but does
 * not: its servers carry no traffic now, and even a pick of the server already
 * picked in it is worth making, as it points the main group there.
 */
export function sectionUnused(
  view: SectionView | null,
  groups: readonly GroupLike[],
  group: string,
): boolean {
  const mainGroup = mainGroupFor(view, groups, group)
  if (!mainGroup) return false
  return String(findGroup(groups, mainGroup)?.selected ?? '') !== group
}

/** The picks a choice of node in group makes, in the order they apply. */
export function picksFor(
  view: SectionView | null,
  groups: readonly GroupLike[],
  group: string,
  node: string,
): ProxyPick[] {
  const mainGroup = mainGroupFor(view, groups, group)
  return mainGroup
    ? [
        [group, node],
        [mainGroup, group],
      ]
    : [[group, node]]
}

/**
 * The pick that points the main group at group, an unused section's group,
 * and keeps the server picked in it (Home's "use the section"); null while
 * the main group points there already, cannot, or group has no server picked.
 */
export function sectionReuse(
  view: SectionView | null,
  groups: readonly GroupLike[],
  group: string,
): ProxyPick | null {
  if (!sectionUnused(view, groups, group)) return null
  const server = String(findGroup(groups, group)?.selected ?? '')
  return server ? [group, server] : null
}

/**
 * Sends picks to the core one after another, in the order picksFor gives
 * them: a section's server before the main group's move to the section.
 * Stops at the first pick the core refuses and rethrows its error, so the
 * main group never moves to a section whose server was refused. taken gets
 * the picks the core took, even then: they alone stand for the user's choice.
 */
export async function sendPicks(
  picks: readonly ProxyPick[],
  send: (group: string, node: string) => Promise<unknown>,
  taken: (made: ProxyPick[]) => void,
): Promise<void> {
  const made: ProxyPick[] = []
  try {
    for (const [group, node] of picks) {
      await send(group, node)
      made.push([group, node])
    }
  } finally {
    if (made.length > 0) taken(made)
  }
}

/**
 * What a pick of a section's group stands for: the section and the server
 * picked in its group, the one the traffic really goes through. null for a
 * pick of anything else.
 */
export function sectionEntry(
  view: SectionView | null,
  groups: readonly GroupLike[],
  pick: string,
): { section: string; server: string } | null {
  const section = view?.groups.get(pick)
  if (!section) return null
  return {
    section: section.name,
    server: String(findGroup(groups, pick)?.selected ?? ''),
  }
}

/**
 * How a pick shows: a section's group as its section and the server picked in
 * it, with that server's flag; anything else as itself. label names a server
 * as the screen does.
 */
export function pickShown(
  view: SectionView | null,
  groups: readonly GroupLike[],
  pick: string,
  label: (server: string) => string,
): { iso: string; text: string } {
  const entry = sectionEntry(view, groups, pick)
  if (!entry) return { iso: extractNodeFlagIso(pick), text: label(pick) }
  return {
    iso: extractNodeFlagIso(entry.server),
    text: entry.server
      ? `${entry.section} · ${label(entry.server)}`
      : entry.section,
  }
}
