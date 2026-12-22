import { useCallback, useState } from 'react'

/**
 * - manage: the active profile's Desync controls (Home, Settings, the card
 *   of an active Desync-only profile).
 * - onboarding: choosing what a new Desync-only profile unblocks, before it
 *   exists ("Without a VPN" on an empty Home and in the import dialog).
 */
export type DesyncDialogView = 'manage' | 'onboarding'

export type DesyncModalState = {
  /** null = closed; otherwise which flavor of the dialog is shown. */
  view: DesyncDialogView | null
  openManage: () => void
  openOnboarding: () => void
  close: () => void
}

/**
 * Whether the Desync dialog is open, and in which flavor. Held by App: Home,
 * Profiles, Settings and the import dialog all open it.
 */
export function useDesyncModal(): DesyncModalState {
  const [view, setView] = useState<DesyncDialogView | null>(null)
  const openManage = useCallback(() => setView('manage'), [])
  const openOnboarding = useCallback(() => setView('onboarding'), [])
  const close = useCallback(() => setView(null), [])
  return { view, openManage, openOnboarding, close }
}
