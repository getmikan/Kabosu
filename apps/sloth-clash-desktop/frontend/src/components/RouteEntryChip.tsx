import { useTranslation } from 'react-i18next'

import { type RouteEntry, routeEntryLabel } from '../utils/routes'

import { MaterialSymbol, type MaterialSymbolName } from './MaterialSymbol'

const ICONS: Record<RouteEntry['kind'], MaterialSymbolName> = {
  app: 'apps',
  suffix: 'proxies',
  exact: 'proxies',
  wildcard: 'proxies',
  keyword: 'textFields',
  geosite: 'category',
  geoip: 'public',
  ip: 'dns',
}

/** One app or site of a route. */
export function RouteEntryChip({
  entry,
  warn,
  onRemove,
}: {
  entry: RouteEntry
  /** Highlights an entry another route has too. */
  warn?: boolean
  onRemove?: () => void
}) {
  const { t } = useTranslation()
  const label = routeEntryLabel(t, entry)
  const kind = t(`ui.routes.kind.${entry.kind}`)
  return (
    <span
      className="rtEntry"
      data-warn={warn || undefined}
      title={entry.kind === 'app' ? `${kind}: ${entry.value}` : kind}
    >
      <span className="rtEntryIcon" aria-hidden>
        <MaterialSymbol name={ICONS[entry.kind]} />
      </span>
      <span className="rtEntryText">{label}</span>
      {onRemove ? (
        <button
          type="button"
          className="rtEntryRemove"
          aria-label={`${t('common.remove')}: ${label}`}
          onClick={onRemove}
        >
          <MaterialSymbol name="close" />
        </button>
      ) : null}
    </span>
  )
}
