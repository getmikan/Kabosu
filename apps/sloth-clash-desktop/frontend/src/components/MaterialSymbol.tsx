import Account from '@material-symbols/svg-400/rounded/account_circle.svg?react'
import Add from '@material-symbols/svg-400/rounded/add.svg?react'
import AltRoute from '@material-symbols/svg-400/rounded/alt_route.svg?react'
import Apps from '@material-symbols/svg-400/rounded/apps.svg?react'
import ArrowDown from '@material-symbols/svg-400/rounded/arrow_downward.svg?react'
import ArrowForward from '@material-symbols/svg-400/rounded/arrow_forward.svg?react'
import ArrowUp from '@material-symbols/svg-400/rounded/arrow_upward.svg?react'
import BugReport from '@material-symbols/svg-400/rounded/bug_report.svg?react'
import Corp from '@material-symbols/svg-400/rounded/business_center.svg?react'
import Category from '@material-symbols/svg-400/rounded/category.svg?react'
import Check from '@material-symbols/svg-400/rounded/check.svg?react'
import Chevron from '@material-symbols/svg-400/rounded/chevron_left.svg?react'
import Next from '@material-symbols/svg-400/rounded/chevron_right.svg?react'
import Close from '@material-symbols/svg-400/rounded/close.svg?react'
import Copy from '@material-symbols/svg-400/rounded/content_copy.svg?react'
import Maximize from '@material-symbols/svg-400/rounded/crop_square.svg?react'
import Moon from '@material-symbols/svg-400/rounded/dark_mode.svg?react'
import Data from '@material-symbols/svg-400/rounded/database.svg?react'
import Delete from '@material-symbols/svg-400/rounded/delete.svg?react'
import Devices from '@material-symbols/svg-400/rounded/devices.svg?react'
import Dns from '@material-symbols/svg-400/rounded/dns.svg?react'
import Download from '@material-symbols/svg-400/rounded/download.svg?react'
import Edit from '@material-symbols/svg-400/rounded/edit.svg?react'
import Error from '@material-symbols/svg-400/rounded/error.svg?react'
import Folder from '@material-symbols/svg-400/rounded/folder_open.svg?react'
import Help from '@material-symbols/svg-400/rounded/help.svg?react'
import Home from '@material-symbols/svg-400/rounded/home.svg?react'
import Connections from '@material-symbols/svg-400/rounded/hub.svg?react'
import Info from '@material-symbols/svg-400/rounded/info.svg?react'
import Key from '@material-symbols/svg-400/rounded/key.svg?react'
import Lan from '@material-symbols/svg-400/rounded/lan.svg?react'
import Proxies from '@material-symbols/svg-400/rounded/language.svg?react'
import Sun from '@material-symbols/svg-400/rounded/light_mode.svg?react'
import LinkOff from '@material-symbols/svg-400/rounded/link_off.svg?react'
import Unlock from '@material-symbols/svg-400/rounded/lock_open.svg?react'
import More from '@material-symbols/svg-400/rounded/more_vert.svg?react'
import NetworkCheck from '@material-symbols/svg-400/rounded/network_check.svg?react'
import OpenInNew from '@material-symbols/svg-400/rounded/open_in_new.svg?react'
import Palette from '@material-symbols/svg-400/rounded/palette.svg?react'
import Pause from '@material-symbols/svg-400/rounded/pause.svg?react'
import Payments from '@material-symbols/svg-400/rounded/payments.svg?react'
import Power from '@material-symbols/svg-400/rounded/power_settings_new.svg?react'
import Public from '@material-symbols/svg-400/rounded/public.svg?react'
import Refresh from '@material-symbols/svg-400/rounded/refresh.svg?react'
import Minimize from '@material-symbols/svg-400/rounded/remove.svg?react'
import Rules from '@material-symbols/svg-400/rounded/route.svg?react'
import Search from '@material-symbols/svg-400/rounded/search.svg?react'
import Settings from '@material-symbols/svg-400/rounded/settings.svg?react'
import Shield from '@material-symbols/svg-400/rounded/shield.svg?react'
import Speed from '@material-symbols/svg-400/rounded/speed.svg?react'
import Profiles from '@material-symbols/svg-400/rounded/subscriptions.svg?react'
import Logs from '@material-symbols/svg-400/rounded/terminal.svg?react'
import TextFields from '@material-symbols/svg-400/rounded/text_fields.svg?react'
import Advanced from '@material-symbols/svg-400/rounded/tune.svg?react'
import Upload from '@material-symbols/svg-400/rounded/upload.svg?react'
import type { SVGProps } from 'react'

const icons = {
  home: Home,
  profiles: Profiles,
  proxies: Proxies,
  rules: Rules,
  connections: Connections,
  logs: Logs,
  devices: Devices,
  corp: Corp,
  settings: Settings,
  advanced: Advanced,
  chevron: Chevron,
  next: Next,
  add: Add,
  power: Power,
  shield: Shield,
  moon: Moon,
  sun: Sun,
  download: Download,
  upload: Upload,
  speed: Speed,
  check: Check,
  close: Close,
  refresh: Refresh,
  error: Error,
  pause: Pause,
  help: Help,
  minimize: Minimize,
  maximize: Maximize,
  more: More,
  search: Search,
  edit: Edit,
  apps: Apps,
  delete: Delete,
  folder: Folder,
  data: Data,
  info: Info,
  key: Key,
  lan: Lan,
  palette: Palette,
  altRoute: AltRoute,
  arrowDown: ArrowDown,
  arrowForward: ArrowForward,
  arrowUp: ArrowUp,
  category: Category,
  dns: Dns,
  public: Public,
  textFields: TextFields,
  account: Account,
  bugReport: BugReport,
  linkOff: LinkOff,
  openInNew: OpenInNew,
  payments: Payments,
  copy: Copy,
  unlock: Unlock,
  networkCheck: NetworkCheck,
}

export type MaterialSymbolName = keyof typeof icons

export function MaterialSymbol({
  name,
  ...props
}: SVGProps<SVGSVGElement> & { name: MaterialSymbolName }) {
  const Icon = icons[name]
  return (
    <Icon
      width={24}
      height={24}
      fill="currentColor"
      aria-hidden="true"
      focusable="false"
      {...props}
    />
  )
}
