import {
  type GroupLike,
  groupNameOf,
  type SectionView,
  sectionEntry,
} from './sections'

/**
 * The node Home shows for group: what the group picked; for GLOBAL, the group
 * it picked and that group's pick as "group -> node". A pick of a section's
 * group stands for the server picked in the section, the one the traffic
 * takes ("section -> server"). '' without the group or its pick.
 */
export function activeNodeOf(
  groups: readonly GroupLike[],
  group: string,
  sections: SectionView | null,
): string {
  const pickOf = (name: string) =>
    String(groups.find((g) => groupNameOf(g) === name)?.selected ?? '')
  const selected = group ? pickOf(group).trim() : ''
  if (!selected) return ''
  if (group === 'GLOBAL') {
    const leaf = pickOf(selected).trim()
    const server = sectionEntry(sections, groups, leaf)?.server || leaf
    return leaf ? `${selected} -> ${server}` : selected
  }
  const inSection = sectionEntry(sections, groups, selected)
  return inSection?.server
    ? `${inSection.section} -> ${inSection.server}`
    : selected
}
