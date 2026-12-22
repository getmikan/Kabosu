import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import type {
  DesyncRuleInput,
  DesyncRuleKind,
  DesyncRuleRoute,
} from '../../api/desync'
import { Button, IconButton, Select, Switch, TextField } from '../../ui/M3'
import type { DesyncCustomView } from '../../utils/desyncStatus'

import { DesyncStatusChip } from './DesyncStatusChip'
import { DesyncStrategyLine } from './DesyncStrategyLine'

const KINDS: DesyncRuleKind[] = ['suffix', 'domain', 'process']
const ROUTES: DesyncRuleRoute[] = ['desync', 'vpn', 'direct']

const PLACEHOLDER: Record<DesyncRuleKind, string> = {
  suffix: 'example.com',
  domain: 'www.example.com',
  process: 'Telegram.exe',
}

/**
 * "My rules": the user's routing rules, one row each (what it matches, its
 * live status, on/off, edit, remove), and the form that adds a rule or edits
 * the one picked with Edit. A rule matches a domain with its subdomains, one
 * domain or an app (process name), and goes through Desync (strategy found
 * automatically; an app gets the default one), the VPN or directly.
 */
export function DesyncRules({
  rows,
  onboarding,
  busy,
  supported,
  allowVPN,
  atLimit,
  limit,
  ipHint,
  error,
  onSubmit,
  onToggle,
  onRemove,
  onClearError,
}: {
  rows: DesyncCustomView[]
  /** Onboarding: rows without live status. */
  onboarding: boolean
  busy: boolean
  /** The core runs Desync: adding and switching rules on is possible. */
  supported: boolean
  /** The profile has a VPN to send a rule to (not a Desync-only profile). */
  allowVPN: boolean
  /** The list is full: nothing can be added. */
  atLimit: boolean
  limit: number
  /** Under a rule Desync cannot unblock. */
  ipHint: string
  /** The last write's error (translated), shown under the form. */
  error: string
  /** Add a rule (`editing` null) or replace rule `editing`; true on success. */
  onSubmit: (rule: DesyncRuleInput, editing: string | null) => Promise<boolean>
  onToggle: (id: string, enabled: boolean) => void
  onRemove: (id: string) => void
  onClearError: () => void
}) {
  const { t } = useTranslation()
  const [kind, setKind] = useState<DesyncRuleKind>('suffix')
  const [value, setValue] = useState('')
  const [route, setRoute] = useState<DesyncRuleRoute>('desync')
  const [editing, setEditing] = useState<string | null>(null)
  const routes = ROUTES.filter((r) => allowVPN || r !== 'vpn')
  // A rule stored with the VPN route on a profile without one cannot be
  // edited into a new one.
  const shownRoute = routes.includes(route) ? route : 'desync'
  const editedRow = rows.find((r) => r.id === editing) ?? null

  function reset() {
    setKind('suffix')
    setValue('')
    setRoute('desync')
    setEditing(null)
  }

  function startEdit(row: DesyncCustomView) {
    onClearError()
    setKind(row.kind)
    setValue(row.domain)
    setRoute(row.route)
    setEditing(row.id)
  }

  async function submit() {
    const typed = value.trim()
    if (!typed) return
    const target = editedRow ? editing : null
    if (await onSubmit({ kind, value: typed, route: shownRoute }, target))
      reset()
  }

  const describe = (row: DesyncCustomView) =>
    `${t(`desync.rules.kindShort.${row.kind}`)} → ${t(`desync.rules.route.${row.route}`)}`
  const disabledForm = busy || !supported || (atLimit && !editedRow)

  return (
    <>
      {rows.length > 0 ? (
        <ul className="dsList">
          {rows.map((row) => (
            <li
              key={row.id}
              className="dsRow"
              data-custom={row.id}
              data-kind={row.kind}
              data-route={row.route}
              aria-current={row.id === editing ? 'true' : undefined}
            >
              <div className="dsRowMain">
                <span className="dsRowName" title={row.domain}>
                  {row.domain}
                </span>
                <span className="dsRowMeta">{describe(row)}</span>
                {onboarding ? null : (
                  <>
                    <DesyncStatusChip view={row.status} />
                    <DesyncStrategyLine view={row.status} />
                    {row.status.phase === 'unavailable' ? (
                      <span className="dsRowMeta">{ipHint}</span>
                    ) : null}
                  </>
                )}
              </div>
              <div className="dsRowControls">
                <Switch
                  checked={row.checked}
                  label={row.domain}
                  disabled={busy || (!supported && !row.checked)}
                  onChange={() => onToggle(row.id, !row.checked)}
                />
                <IconButton
                  icon="edit"
                  label={t('desync.rules.edit', { value: row.domain })}
                  disabled={busy || !supported}
                  onClick={() => startEdit(row)}
                />
                <IconButton
                  icon="delete"
                  label={t('desync.custom.remove', { domain: row.domain })}
                  disabled={busy}
                  onClick={() => {
                    if (row.id === editing) reset()
                    onRemove(row.id)
                  }}
                />
              </div>
            </li>
          ))}
        </ul>
      ) : null}
      <div
        className="dsRuleForm"
        role="group"
        aria-label={t('desync.custom.title')}
      >
        <Select
          label={t('desync.rules.kindLabel')}
          value={kind}
          disabled={disabledForm}
          options={KINDS.map((k) => ({
            value: k,
            label: t(`desync.rules.kind.${k}`),
          }))}
          onChange={(next) => {
            setKind(next as DesyncRuleKind)
            onClearError()
          }}
        />
        <TextField
          label={t(
            kind === 'process'
              ? 'desync.rules.valueLabel.process'
              : 'desync.rules.valueLabel.domain',
          )}
          value={value}
          placeholder={PLACEHOLDER[kind]}
          disabled={disabledForm}
          error={error || undefined}
          hint={
            !error && kind === 'process' && shownRoute === 'desync'
              ? t('desync.rules.processHint')
              : undefined
          }
          spellCheck={false}
          autoComplete="off"
          onKeyDown={(e) => {
            if (e.key !== 'Enter') return
            e.preventDefault()
            if (!disabledForm) void submit()
          }}
          onChange={(next) => {
            setValue(next)
            onClearError()
          }}
        />
        <Select
          label={t('desync.rules.routeLabel')}
          value={shownRoute}
          disabled={disabledForm}
          options={routes.map((r) => ({
            value: r,
            label: t(`desync.rules.route.${r}`),
          }))}
          onChange={(next) => {
            setRoute(next as DesyncRuleRoute)
            onClearError()
          }}
        />
        <div className="dsRuleFormActions">
          {editedRow ? (
            <Button
              variant="text"
              disabled={busy}
              onClick={() => {
                reset()
                onClearError()
              }}
            >
              {t('desync.rules.cancel')}
            </Button>
          ) : null}
          <Button
            variant="tonal"
            icon={editedRow ? 'check' : 'add'}
            disabled={disabledForm || !value.trim()}
            onClick={() => void submit()}
          >
            {t(editedRow ? 'desync.rules.save' : 'desync.custom.add')}
          </Button>
        </div>
      </div>
      {atLimit && !error ? (
        <p className="dsMuted">{t('desync.custom.limitReached', { limit })}</p>
      ) : null}
    </>
  )
}
