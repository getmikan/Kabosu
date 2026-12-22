import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ClipboardSetText } from '../../../wailsjs/runtime/runtime'
import {
  GetDesyncDiagnosticReport,
  ReconnectDiscordUDP,
  type DesyncRuleInput,
  type DesyncSettings,
} from '../../api/desync'
import { ActivateProfile, CreateDesyncOnlyProfile } from '../../api/profile'
import { useDesyncServices } from '../../hooks/queries/useDesyncServices'
import { useDesyncStatus } from '../../hooks/queries/useDesyncStatus'
import { useDesyncDraft } from '../../hooks/useDesyncDraft'
import type { DesyncDialogView } from '../../hooks/useDesyncModal'
import '../../styles/desync.css'
import { Button, Dialog, Switch, SwitchRow, TextField } from '../../ui/M3'
import {
  DESYNC_RULE_LIMIT,
  desyncBuiltinViews,
  desyncCustomViews,
  desyncEnablePatch,
  desyncErrorText,
  desyncHasSelection,
  desyncServiceName,
  desyncServiceViews,
  type DesyncServiceView,
} from '../../utils/desyncStatus'
import { isDesyncOnlyProfile } from '../../utils/profileKind'

import { DesyncCapabilities } from './DesyncCapabilities'
import { DesyncRules } from './DesyncRules'
import { DesyncServiceRows } from './DesyncServiceList'
import { DesyncStatusChip } from './DesyncStatusChip'
import { DesyncStrategyLine } from './DesyncStrategyLine'

type CreatedProfile = { id: string; name: string; active: boolean }

/**
 * The single home of Desync. manage: the active profile's controls — the
 * master switch (not on a Desync-only profile, which is always on), Popular
 * services (YouTube, Discord and the catalog) and My rules with live status
 * and the strategy in use, what this computer can do, Check network and Copy
 * diagnostics, and on the Discord row Reconnect voice / Turn on TUN. Every
 * switch saves at once into the active profile.
 *
 * onboarding: what a new Desync-only profile unblocks; the choices stay in a
 * draft until Create profile, which creates the profile (always on) and makes
 * it the active one. Cancel creates nothing.
 *
 * Rendered only while open (App), so every opening starts fresh.
 */
export function DesyncDialog({
  view,
  connected,
  mode,
  traffic,
  profiles,
  refresh,
  onClose,
  onCreated,
  onEnableTun,
}: {
  view: DesyncDialogView
  connected: boolean
  mode: string
  traffic: string
  /** The profiles before creation: the new one is the one not among them. */
  profiles: any[] | undefined
  refresh: () => Promise<void>
  onClose: () => void
  /** A Desync-only profile was created and activated. */
  onCreated: (name: string) => void
  /**
   * Manage: switch traffic to TUN like Home's control (Discord voice needs
   * it); resolves to the error text, empty on success. Without it the Turn
   * on TUN button is not shown.
   */
  onEnableTun?: () => Promise<string | void>
}) {
  const { t } = useTranslation()
  const onboarding = view === 'onboarding'
  const ctx = { connected, mode, traffic }
  const live = useDesyncStatus(ctx)
  const { error: pollError, retry: retryAuto } = live
  // Onboarding: the choices stay here until Create profile.
  const draft = useDesyncDraft(onboarding)
  const editor = onboarding ? draft : live
  // A draft is shown with the live status' platform and core support.
  const snapshot = onboarding
    ? live.snapshot && draft.settings
      ? {
          ...live.snapshot,
          status: { ...live.snapshot.status, settings: draft.settings },
        }
      : null
    : live.snapshot
  const catalog = useDesyncServices()
  const status = snapshot?.status ?? null

  const [name, setName] = useState('')
  const [creating, setCreating] = useState(false)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [ruleError, setRuleError] = useState('')
  const [serviceError, setServiceError] = useState('')
  const [replaced, setReplaced] = useState<{
    id: string
    domains: string[]
  } | null>(null)
  const [copying, setCopying] = useState(false)
  const [copied, setCopied] = useState(false)
  const [tunBusy, setTunBusy] = useState(false)
  const [reconnecting, setReconnecting] = useState(false)
  /** Voice flows the last Reconnect voice closed; null before one. */
  const [reconnected, setReconnected] = useState<number | null>(null)
  // A profile created by an attempt whose activation then failed: a retry
  // only activates it, it never creates a second one.
  const createdRef = useRef<CreatedProfile | null>(null)
  const mountedRef = useRef(true)
  useEffect(() => {
    mountedRef.current = true
    return () => {
      mountedRef.current = false
    }
  }, [])

  const busy = saving || creating
  const enabled = status?.settings.enabled === true
  const ruleMode = mode.toLowerCase() === 'rule'
  const supported = status?.coreSupported === true
  const desyncOnly = status?.desyncOnly === true
  const hasSelection = status ? desyncHasSelection(status.settings) : false
  const serviceName = (id: string) => desyncServiceName(catalog, id)

  async function save(patch: Partial<DesyncSettings>) {
    if (!status || busy) return
    setSaving(true)
    setError('')
    try {
      await editor.save({ ...status.settings, ...patch })
    } catch (err: unknown) {
      if (mountedRef.current) setError(desyncErrorText(t, err))
    } finally {
      if (mountedRef.current) setSaving(false)
    }
  }

  /**
   * One custom-list write. A rule's validation error shows under the form
   * (worded for a process name with `forProcess`), a service switch's under
   * Popular services.
   */
  async function writeCustom(
    call: () => Promise<boolean>,
    forService = false,
    forProcess = false,
  ): Promise<boolean> {
    if (!status || busy) return false
    setSaving(true)
    setRuleError('')
    setServiceError('')
    setReplaced(null)
    try {
      return await call()
    } catch (err: unknown) {
      if (mountedRef.current) {
        const text = desyncErrorText(t, err, {
          serviceName,
          forService,
          forProcess,
        })
        if (forService) setServiceError(text)
        else setRuleError(text)
      }
      return false
    } finally {
      if (mountedRef.current) setSaving(false)
    }
  }

  /**
   * Service switch: ON adds the service the first time, then re-enables its
   * entry; OFF only disables it (the entry and its cached strategy stay).
   */
  function toggleService(row: DesyncServiceView) {
    void writeCustom(async () => {
      if (row.entryId) return editor.setCustomEnabled(row.entryId, !row.checked)
      const result = await editor.addService(row.id)
      if (result === false) return false
      if (result.length > 0 && mountedRef.current)
        setReplaced({ id: row.id, domains: result })
      return true
    }, true)
  }

  /** Add a rule, or replace rule `editing`. */
  async function submitRule(rule: DesyncRuleInput, editing: string | null) {
    const ok = await writeCustom(
      () => (editing ? editor.updateRule(editing, rule) : editor.addRule(rule)),
      false,
      rule.kind === 'process',
    )
    return ok && mountedRef.current
  }

  async function createProfile(
    selection: DesyncSettings,
  ): Promise<CreatedProfile> {
    if (createdRef.current) return createdRef.current
    const before = new Set((profiles ?? []).map((p: any) => String(p.id)))
    const st: any = await CreateDesyncOnlyProfile(
      name.trim() || t('desync.onboarding.defaultName'),
      selection,
    )
    const list: any[] = st?.profile?.profiles ?? []
    // The backend appends the new profile: the last Desync-only one that
    // was not there before (the last one at all if `profiles` was stale).
    const made =
      list.findLast(
        (p) => !before.has(String(p.id)) && isDesyncOnlyProfile(p),
      ) ?? list.findLast((p) => isDesyncOnlyProfile(p))
    if (!made) throw new Error(t('desync.onboarding.notCreated'))
    const created = {
      id: String(made.id),
      name: String(made.name ?? ''),
      // The backend activates it itself only when no profile was active.
      active: String(st?.profile?.activeProfileId ?? '') === String(made.id),
    }
    createdRef.current = created
    return created
  }

  const canCreate =
    onboarding && status !== null && supported && hasSelection && !busy

  async function create() {
    if (!status || !canCreate) return
    // Same patch as the master switch: a selected Discord gets voice.
    const selection = { ...status.settings, ...desyncEnablePatch(status) }
    setCreating(true)
    setError('')
    try {
      const created = await createProfile(selection)
      if (!created.active) {
        await ActivateProfile(created.id)
        created.active = true
      }
      await refresh()
      onCreated(created.name)
      onClose()
    } catch (err: unknown) {
      if (mountedRef.current) {
        setError(desyncErrorText(t, err))
        setCreating(false)
      }
      await refresh()
    }
  }

  async function retry() {
    setError('')
    try {
      await retryAuto()
    } catch (err: unknown) {
      if (mountedRef.current) setError(String(err))
    }
  }

  async function enableTun() {
    if (!onEnableTun) return
    setTunBusy(true)
    setError('')
    try {
      const failure = await onEnableTun()
      if (failure && mountedRef.current) setError(failure)
    } catch (err: unknown) {
      if (mountedRef.current) setError(String(err))
    } finally {
      if (mountedRef.current) setTunBusy(false)
    }
  }

  async function reconnectVoice() {
    setReconnecting(true)
    setReconnected(null)
    setError('')
    try {
      const closed = await ReconnectDiscordUDP()
      if (mountedRef.current) setReconnected(Number(closed) || 0)
    } catch (err: unknown) {
      if (mountedRef.current) setError(String(err))
    } finally {
      if (mountedRef.current) setReconnecting(false)
    }
  }

  async function copyReport() {
    setCopying(true)
    setCopied(false)
    setError('')
    try {
      const text = await GetDesyncDiagnosticReport()
      if (!(await ClipboardSetText(text)))
        throw new Error(t('desync.copyFailed'))
      if (mountedRef.current) setCopied(true)
    } catch (err: unknown) {
      if (mountedRef.current) setError(String(err))
    } finally {
      if (mountedRef.current) setCopying(false)
    }
  }

  // The provider's policy for this subscription (X-Desync). A deny keeps
  // Desync off; the older "off" is noted until the user turns it on again.
  const denied = status?.providerMode === 'deny'
  const providerNote = denied
    ? 'desync.provider.denied'
    : status?.providerMode === 'off' && !enabled
      ? 'desync.provider.turnedOff'
      : status?.providerMode === 'on'
        ? 'desync.provider.recommended'
        : null
  const rows = snapshot ? desyncBuiltinViews(snapshot, ctx) : []
  const ruleRows = snapshot ? desyncCustomViews(snapshot, ctx) : []
  const serviceRows = snapshot ? desyncServiceViews(snapshot, ctx, catalog) : []
  // The whole list's cap (desyncRuleLimit); the backend refuses a rule or a
  // service past the cap on entries through Desync with its own error.
  const atLimit = (status?.settings.custom?.length ?? 0) >= DESYNC_RULE_LIMIT
  // Without a VPN a site Desync cannot unblock stays blocked.
  const ipHint = t(
    onboarding || desyncOnly
      ? 'desync.custom.ipHintDirect'
      : 'desync.custom.ipHint',
  )
  const shownError = error || pollError

  /**
   * Under the Discord voice status: Turn on TUN while voice waits for it,
   * Reconnect voice while voice runs through Desync (connected, Rule mode,
   * TUN).
   */
  function voiceActions(phase: string, tone: string) {
    const needsTun = phase === 'needs_tun' && onEnableTun !== undefined
    const canReconnect =
      tone !== 'off' && connected && ruleMode && traffic === 'tun'
    if (!needsTun && !canReconnect) return null
    return (
      <div className="dsRowActions">
        {needsTun ? (
          <Button
            variant="tonal"
            size="extra-small"
            busy={tunBusy}
            disabled={busy}
            onClick={() => void enableTun()}
          >
            {t(tunBusy ? 'desync.enablingTun' : 'desync.enableTun')}
          </Button>
        ) : null}
        {canReconnect ? (
          <>
            <Button
              variant="text"
              size="extra-small"
              busy={reconnecting}
              disabled={busy}
              onClick={() => void reconnectVoice()}
            >
              {t(
                reconnecting ? 'desync.reconnecting' : 'desync.reconnectVoice',
              )}
            </Button>
            {reconnected !== null && !reconnecting ? (
              <span className="dsRowMeta" role="status">
                {t(
                  reconnected > 0
                    ? 'desync.reconnected'
                    : 'desync.reconnectedNone',
                )}
              </span>
            ) : null}
          </>
        ) : null}
      </div>
    )
  }

  const lead = onboarding
    ? t('desync.onboarding.lead')
    : desyncOnly
      ? t('desync.leadDesyncOnly')
      : t('desync.lead')

  const actions = onboarding ? (
    <>
      {status && !hasSelection ? (
        <span className="dsFooterLeft dsMuted">
          {t('desync.onboarding.needSelection')}
        </span>
      ) : null}
      <Button variant="text" disabled={creating} onClick={onClose}>
        {t('common.cancel')}
      </Button>
      <Button
        variant="filled"
        busy={creating}
        disabled={!canCreate}
        onClick={() => void create()}
      >
        {creating
          ? t('desync.onboarding.creating')
          : t('desync.onboarding.create')}
      </Button>
    </>
  ) : (
    <>
      <div className="dsFooterLeft">
        <Button
          variant="text"
          icon="copy"
          busy={copying}
          onClick={() => void copyReport()}
        >
          {t(copied ? 'desync.copied' : 'desync.copy')}
        </Button>
      </div>
      <Button
        variant="tonal"
        icon="networkCheck"
        disabled={!enabled || !connected || !ruleMode || busy}
        onClick={() => void retry()}
      >
        {t('desync.checkNetwork')}
      </Button>
      <Button variant="filled" onClick={onClose}>
        {t('common.close')}
      </Button>
    </>
  )

  return (
    <Dialog
      open
      className="dsDialog"
      dismissible={!creating}
      disableClose={creating}
      onClose={() => {
        if (!creating) onClose()
      }}
      title={
        <span className="dsTitle">
          {onboarding ? t('desync.onboarding.title') : t('desync.title')}
          <span className="dsBadge" title={t('desync.experimentalHint')}>
            {t('desync.experimental')}
          </span>
        </span>
      }
      actions={actions}
    >
      <p className="dsLead">{lead}</p>
      {/* A Desync-only profile is always on: no master switch. */}
      {onboarding || desyncOnly || !status ? null : (
        <SwitchRow
          label={t('desync.enabled')}
          checked={enabled}
          disabled={busy || (!supported && !enabled) || denied}
          onChange={() =>
            void save(enabled ? { enabled: false } : desyncEnablePatch(status))
          }
        />
      )}
      {status && !supported ? (
        <p className="dsError">{t('desync.unsupportedCore')}</p>
      ) : null}
      {!onboarding && !desyncOnly && providerNote ? (
        <p
          className="dsNote"
          data-kind={denied ? 'warning' : undefined}
          role="note"
        >
          {t(providerNote)}
        </p>
      ) : null}

      {status ? (
        <section className="dsSection" aria-label={t('desync.services.title')}>
          <h3 className="dsSectionTitle">{t('desync.services.title')}</h3>
          <ul className="dsList">
            {rows.map((row) => (
              <li key={row.key} className="dsRow" data-service={row.key}>
                <div className="dsRowMain">
                  <span className="dsRowName">{row.name}</span>
                  {onboarding ? (
                    <span className="dsRowMeta">
                      {t(`desync.onboarding.hint.${row.key}`)}
                    </span>
                  ) : (
                    <>
                      <DesyncStatusChip view={row.status} />
                      <DesyncStrategyLine view={row.status} />
                      {row.voice ? (
                        <>
                          <DesyncStatusChip
                            view={row.voice}
                            prefix={t('desync.voice')}
                          />
                          <DesyncStrategyLine view={row.voice} voice />
                          {voiceActions(row.voice.phase, row.voice.tone)}
                        </>
                      ) : null}
                    </>
                  )}
                </div>
                <div className="dsRowControls">
                  <Switch
                    checked={row.checked}
                    label={row.name}
                    disabled={busy || (!row.supported && !row.checked)}
                    onChange={() => void save(row.patch)}
                  />
                </div>
              </li>
            ))}
            <DesyncServiceRows
              views={serviceRows}
              onboarding={onboarding}
              busy={busy}
              supported={supported}
              ipHint={ipHint}
              replaced={replaced}
              onToggle={toggleService}
            />
          </ul>
          {serviceError ? (
            <p className="dsError" role="alert">
              {serviceError}
            </p>
          ) : null}
        </section>
      ) : (
        <p className="dsMuted">{t('desync.loading')}</p>
      )}

      {status ? (
        <section className="dsSection" aria-label={t('desync.custom.title')}>
          <h3 className="dsSectionTitle">{t('desync.custom.title')}</h3>
          <p className="dsMuted">
            {t(
              onboarding || desyncOnly
                ? 'desync.custom.hintDesyncOnly'
                : 'desync.custom.hint',
            )}
          </p>
          <DesyncRules
            rows={ruleRows}
            onboarding={onboarding}
            busy={busy}
            supported={supported}
            allowVPN={!onboarding && !desyncOnly}
            atLimit={atLimit}
            limit={DESYNC_RULE_LIMIT}
            ipHint={ipHint}
            error={ruleError}
            onSubmit={submitRule}
            onToggle={(id, on) =>
              void writeCustom(() => editor.setCustomEnabled(id, on))
            }
            onRemove={(id) => void writeCustom(() => editor.removeCustom(id))}
            onClearError={() => setRuleError('')}
          />
        </section>
      ) : null}

      {onboarding ? (
        <TextField
          label={
            <>
              {t('desync.onboarding.nameLabel')}{' '}
              <span className="optional">{t('common.optional')}</span>
            </>
          }
          value={name}
          disabled={creating}
          placeholder={t('desync.onboarding.defaultName')}
          onChange={setName}
        />
      ) : status ? (
        <DesyncCapabilities />
      ) : null}

      {shownError ? (
        <p className="dsError" role="alert">
          {shownError}
        </p>
      ) : null}
    </Dialog>
  )
}
