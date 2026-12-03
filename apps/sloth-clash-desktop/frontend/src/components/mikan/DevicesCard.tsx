import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { main, mikanapi } from '../../api/models'
import '../../styles/account.css'
import { Button, Dialog, IconButton } from '../../ui/M3'
import { formatBytesSmart, formatProfileAgo } from '../../utils/format'
import {
  deviceTitle,
  formatPause,
  mikanCodeText,
  panelTime,
  unbindBlock,
  unbindRulesText,
} from '../../utils/mikanAccount'
import { MaterialSymbol } from '../MaterialSymbol'

/** What the last unbind came to. */
type UnbindMessage = { ok: boolean; text: string }

/**
 * The subscription's bound devices on its mikan panel and the subscriber's
 * rules of unbinding them (state.devices). Unbinding asks first; onUnbind
 * makes the call and gives the screen the account read again.
 */
export function DevicesCard({
  devices,
  hwidOff,
  onUnbind,
}: {
  devices: mikanapi.Devices
  hwidOff?: boolean
  onUnbind: (id: number) => Promise<main.MikanActionResult>
}) {
  const { t, i18n } = useTranslation()
  const lang = i18n.language
  const [asking, setAsking] = useState<mikanapi.Device | null>(null)
  const [busy, setBusy] = useState(false)
  const [message, setMessage] = useState<UnbindMessage | null>(null)
  const list = devices.list ?? []
  const block = unbindBlock(devices.unbind)

  const unbindMessage = (res: main.MikanActionResult): UnbindMessage => {
    if (res.ok) return { ok: true, text: t('mikanAccount.unbind.done') }
    // not_supported: the device was gone already; onUnbind showed the list as it is.
    if (res.code === 'not_supported')
      return { ok: false, text: t('mikanAccount.unbind.gone') }
    return { ok: false, text: mikanCodeText(t, res.code ?? '', lang, res) }
  }

  const unbind = async (device: mikanapi.Device) => {
    setBusy(true)
    setMessage(null)
    try {
      setMessage(unbindMessage(await onUnbind(device.id)))
    } catch {
      // The call itself failed (the app is going away): nothing was unbound.
      setMessage({ ok: false, text: t('mikanAccount.errors.failed') })
    } finally {
      setBusy(false)
      setAsking(null)
    }
  }

  return (
    <section className="acCard" aria-labelledby="acDevicesTitle">
      <header className="acCardHead">
        <h3 id="acDevicesTitle">{t('mikanAccount.devices.title')}</h3>
        <span className="acCount">
          {devices.limit > 0
            ? devices.mode === 'online'
              ? t('mikanAccount.devices.online', { limit: devices.limit })
              : t('mikanAccount.devices.count', {
                  used: list.length,
                  limit: devices.limit,
                })
            : t('mikanAccount.devices.total', { count: list.length })}
        </span>
      </header>
      {message ? (
        <p
          className={message.ok ? 'acNotice' : 'inlineError'}
          role={message.ok ? 'status' : 'alert'}
        >
          {message.text}
        </p>
      ) : null}
      {list.length === 0 ? (
        <p className="acMuted">{t('mikanAccount.devices.empty')}</p>
      ) : (
        <ul className="acDeviceList">
          {list.map((d) => (
            <DeviceRow
              key={d.id}
              device={d}
              lang={lang}
              unbindDisabled={block !== null || busy}
              onUnbind={() => setAsking(d)}
            />
          ))}
        </ul>
      )}
      <ul className="acRules">
        {unbindRulesText(t, devices.unbind, lang).map((line) => (
          <li key={line}>{line}</li>
        ))}
        {hwidOff ? <li>{t('mikanAccount.devices.hwidOff')}</li> : null}
      </ul>
      {asking ? (
        <UnbindConfirm
          device={asking}
          returnHours={devices.unbind?.return_hours ?? 0}
          busy={busy}
          onConfirm={() => void unbind(asking)}
          onClose={() => setAsking(null)}
        />
      ) : null}
    </section>
  )
}

function DeviceRow({
  device,
  lang,
  unbindDisabled,
  onUnbind,
}: {
  device: mikanapi.Device
  lang: string
  unbindDisabled: boolean
  onUnbind: () => void
}) {
  const { t } = useTranslation()
  const name =
    deviceTitle(device) || t('mikanAccount.devices.unnamed', { id: device.id })
  const seen = panelTime(device.last_seen)
  const meta = [
    device.app?.trim() ?? '',
    seen !== null
      ? t('mikanAccount.devices.seen', {
          ago:
            formatProfileAgo(Math.floor(seen / 1000), lang) ||
            new Date(seen).toLocaleDateString(lang),
        })
      : '',
    device.used
      ? t('mikanAccount.devices.used', { value: formatBytesSmart(device.used) })
      : '',
  ].filter(Boolean)
  return (
    <li className="acDevice" data-this={device.this || undefined}>
      <span className="acDeviceIcon">
        <MaterialSymbol name="devices" />
      </span>
      <div className="acDeviceText">
        <span className="acDeviceName">
          <span>{name}</span>
          {device.this ? (
            <span className="acChip">{t('mikanAccount.devices.this')}</span>
          ) : null}
        </span>
        {meta.length > 0 ? (
          <span className="acDeviceMeta">{meta.join(' · ')}</span>
        ) : null}
        {device.shared ? (
          <span className="acDeviceMeta">
            {t('mikanAccount.devices.shared')}
          </span>
        ) : null}
      </div>
      <IconButton
        icon="linkOff"
        label={t('mikanAccount.unbind.label', { name })}
        disabled={unbindDisabled}
        onClick={onUnbind}
      />
    </li>
  )
}

/**
 * Asks before a device is unbound: it disconnects at once, and this device
 * loses the subscription here until it may bind again.
 */
export function UnbindConfirm({
  device,
  returnHours,
  busy,
  onConfirm,
  onClose,
}: {
  device: mikanapi.Device
  returnHours: number
  busy: boolean
  onConfirm: () => void
  onClose: () => void
}) {
  const { t } = useTranslation()
  const name =
    deviceTitle(device) || t('mikanAccount.devices.unnamed', { id: device.id })
  const back =
    returnHours === 0 || device.shared
      ? ''
      : returnHours < 0
        ? t('mikanAccount.unbind.warnNever')
        : t('mikanAccount.unbind.warnReturn', {
            pause: formatPause(t, returnHours),
          })
  return (
    <Dialog
      open
      onClose={onClose}
      disableClose={busy}
      title={t('mikanAccount.unbind.title', { name })}
      actions={
        <>
          <Button variant="text" disabled={busy} onClick={onClose}>
            {t('mikanAccount.unbind.cancel')}
          </Button>
          <Button variant="filled" busy={busy} onClick={onConfirm}>
            {t('mikanAccount.unbind.confirm')}
          </Button>
        </>
      }
    >
      <p className={device.this ? 'inlineWarning' : 'acDialogText'}>
        {device.this
          ? t('mikanAccount.unbind.thisText')
          : device.shared
            ? t('mikanAccount.unbind.sharedText')
            : t('mikanAccount.unbind.text')}
      </p>
      {back ? <p className="acDialogText">{back}</p> : null}
    </Dialog>
  )
}
