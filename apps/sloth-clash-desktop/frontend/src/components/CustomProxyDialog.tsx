import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { main } from '../api/models'
import { ImportProxies, SaveCustomProxy } from '../api/routes'
import { Button, Dialog, Segmented, SwitchRow, TextField } from '../ui/M3'
import {
  isLinkProxyType,
  parseProxyUrl,
  proxyTypeLabel,
  shareLinkType,
} from '../utils/proxyUrl'

type ProxyType = 'socks5' | 'http'

function errText(e: unknown): string {
  const m = (e as { message?: string })?.message
  return String(m ?? e ?? '').trim()
}

/**
 * Adds or edits one of the user's own proxies. Pasting a link is the whole job:
 * a share link of any protocol, a SOCKS5 or HTTP address, or several at once. The
 * fields are there for proxies that have no link.
 */
export function CustomProxyDialog({
  proxy,
  onClose,
  onSaved,
  onChange,
}: {
  /** The proxy to edit; undefined adds a new one. */
  proxy?: main.CustomProxy
  onClose: () => void
  onSaved: (next: main.AppRoutingSettings) => void
  /** Some of a pasted list got in; the dialog stays open for the rest. */
  onChange?: (next: main.AppRoutingSettings) => void
}) {
  const { t } = useTranslation()
  const editingLink = Boolean(proxy && isLinkProxyType(proxy.type))
  const [link, setLink] = useState('')
  const [name, setName] = useState(proxy?.name ?? '')
  const [type, setType] = useState<ProxyType>(
    proxy?.type === 'http' ? 'http' : 'socks5',
  )
  const [server, setServer] = useState(editingLink ? '' : (proxy?.server ?? ''))
  const [port, setPort] = useState(
    proxy && !editingLink ? String(proxy.port) : '',
  )
  const [username, setUsername] = useState(proxy?.username ?? '')
  const [password, setPassword] = useState('')
  const [viaVpn, setViaVpn] = useState(proxy?.viaVpn !== false)
  const [manual, setManual] = useState(Boolean(proxy && !editingLink))
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  const lines = link
    .split(/\r?\n/)
    .map((l) => l.trim())
    .filter(Boolean)
  const single = lines.length === 1 ? lines[0] : ''
  const shareType = single ? shareLinkType(single) : null
  // A share-link proxy takes a new share link, nothing else.
  const parsed =
    single && !shareType && !editingLink ? parseProxyUrl(single) : null
  const many = lines.length > 1
  // Nothing to parse by hand: the backend reads these.
  const fromLink = Boolean(shareType) || many

  const onLink = (next: string) => {
    setLink(next)
    setError('')
    const trimmed = next.trim()
    if (
      editingLink ||
      !trimmed ||
      /[\r\n]/.test(trimmed) ||
      shareLinkType(trimmed)
    ) {
      return
    }
    const read = parseProxyUrl(trimmed)
    if (!read) return
    if (read.type) setType(read.type)
    setServer(read.server)
    setPort(String(read.port))
    setUsername(read.username)
    setPassword(read.password)
    if (!name.trim()) setName(read.server)
    setManual(true)
  }

  const linkError =
    single && !shareType && !parsed
      ? t('ui.routes.proxyDialog.linkBad')
      : undefined
  const portNumber = Number(port)
  const portError =
    port.trim() &&
    !(Number.isInteger(portNumber) && portNumber >= 1 && portNumber <= 65535)
      ? t('ui.routes.proxyDialog.portBad')
      : undefined
  const manualReady = Boolean(
    name.trim() && server.trim() && port.trim() && !portError,
  )
  const canSave =
    !busy &&
    (editingLink
      ? Boolean(name.trim()) && !linkError && !many
      : fromLink || (manualReady && !many))

  const save = async () => {
    setBusy(true)
    setError('')
    try {
      if (many) {
        const result = await ImportProxies(link, viaVpn)
        if (result.skipped?.length) {
          setLink(result.skipped.join('\n'))
          setError(
            t('ui.routes.proxyDialog.skipped', {
              count: result.skipped.length,
            }),
          )
          if (result.added?.length) onChange?.(result.settings)
          return
        }
        onSaved(result.settings)
        return
      }
      if (shareType) {
        onSaved(
          await SaveCustomProxy(
            new main.CustomProxy({
              id: proxy?.id ?? '',
              name: name.trim(),
              type: 'link',
              viaVpn,
            }),
            single,
          ),
        )
        return
      }
      if (editingLink && proxy) {
        onSaved(
          await SaveCustomProxy(
            new main.CustomProxy({ ...proxy, name: name.trim(), viaVpn }),
            '',
          ),
        )
        return
      }
      onSaved(
        await SaveCustomProxy(
          new main.CustomProxy({
            id: proxy?.id ?? '',
            name: name.trim(),
            type,
            server: server.trim(),
            port: portNumber,
            username: username.trim(),
            viaVpn,
          }),
          username.trim() ? password : '',
        ),
      )
    } catch (e) {
      setError(errText(e) || t('ui.routes.saveFailed'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Dialog
      open
      onClose={onClose}
      disableClose={busy}
      title={
        proxy
          ? t('ui.routes.proxyDialog.titleEdit')
          : t('ui.routes.proxyDialog.titleAdd')
      }
      actions={
        <>
          <Button variant="text" disabled={busy} onClick={onClose}>
            {t('common.cancel')}
          </Button>
          <Button busy={busy} disabled={!canSave} onClick={() => void save()}>
            {t('common.save')}
          </Button>
        </>
      }
    >
      <div className="rtForm">
        <TextField
          multiline={!proxy}
          rows={3}
          label={
            editingLink
              ? t('ui.routes.proxyDialog.linkReplace')
              : t('ui.routes.proxyDialog.link')
          }
          placeholder={
            proxy ? undefined : 'vless://… socks5://user:pass@host:1080'
          }
          hint={
            editingLink
              ? t('ui.routes.proxyDialog.linkKeep')
              : t('ui.routes.proxyDialog.linkHint')
          }
          error={linkError}
          value={link}
          onChange={onLink}
          spellCheck={false}
          mono
          autoFocus={!proxy}
        />
        {many ? (
          <p className="rtNote" role="status">
            {t('ui.routes.proxyDialog.many', { count: lines.length })}
          </p>
        ) : (
          <TextField
            label={t('ui.routes.proxyDialog.name')}
            placeholder={
              shareType ? t('ui.routes.proxyDialog.fromLink') : undefined
            }
            value={name}
            onChange={setName}
          />
        )}
        {shareType ? (
          <p className="rtNote" role="status">
            {shareType}
          </p>
        ) : null}
        {editingLink && proxy && !shareType ? (
          <p className="rtNote">
            {proxyTypeLabel(proxy.type)} · {proxy.server}:{proxy.port}
          </p>
        ) : null}
        {!manual && !fromLink && !editingLink ? (
          <Button
            variant="text"
            className="rtManual"
            onClick={() => setManual(true)}
          >
            {t('ui.routes.proxyDialog.manual')}
          </Button>
        ) : null}
        {manual && !fromLink && !editingLink ? (
          <>
            <div className="rtField">
              <span className="rtFieldLabel">
                {t('ui.routes.proxyDialog.type')}
              </span>
              <Segmented<ProxyType>
                ariaLabel={t('ui.routes.proxyDialog.type')}
                value={type}
                onChange={setType}
                options={[
                  { value: 'socks5', label: 'SOCKS5', disabled: busy },
                  { value: 'http', label: 'HTTP', disabled: busy },
                ]}
              />
            </div>
            <div className="rtFormRow">
              <TextField
                className="rtGrow"
                label={t('ui.routes.proxyDialog.server')}
                value={server}
                onChange={setServer}
                spellCheck={false}
                mono
              />
              <TextField
                className="rtPort"
                label={t('ui.routes.proxyDialog.port')}
                value={port}
                onChange={(v) => setPort(v.replace(/\D/g, '').slice(0, 5))}
                error={portError}
                mono
              />
            </div>
            <div className="rtFormRow">
              <TextField
                className="rtGrow"
                label={t('ui.routes.proxyDialog.username')}
                value={username}
                onChange={setUsername}
                spellCheck={false}
                autoComplete="off"
              />
              <TextField
                className="rtGrow"
                type="password"
                label={t('ui.routes.proxyDialog.password')}
                hint={
                  proxy?.username
                    ? t('ui.routes.proxyDialog.passwordKeep')
                    : undefined
                }
                value={password}
                onChange={setPassword}
                disabled={!username.trim()}
                autoComplete="new-password"
              />
            </div>
            {type === 'http' ? (
              <p className="rtNote">{t('ui.routes.proxyDialog.httpNoUdp')}</p>
            ) : null}
          </>
        ) : null}
        <SwitchRow
          label={t('ui.routes.proxyDialog.viaVpn')}
          description={t('ui.routes.proxyDialog.viaVpnHint')}
          checked={viaVpn}
          disabled={busy}
          onChange={setViaVpn}
        />
        {error ? (
          <p className="rtFormError" role="alert">
            {error}
          </p>
        ) : null}
      </div>
    </Dialog>
  )
}
