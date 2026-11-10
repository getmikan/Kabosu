/**
 * Whether a closed or unmounted dialog should hand focus back to its opener:
 * only when focus is lost (nothing, the body, a removed node) or still on the
 * dialog itself. Never when it already sits somewhere else, such as another
 * dialog that opened meanwhile or a control the user moved to.
 */
export function shouldRestoreFocus(
  active: Element | null,
  body: Element | null,
  dialog: Element | null,
): boolean {
  if (!active || active === body || !active.isConnected) return true
  return dialog !== null && (active === dialog || dialog.contains(active))
}
