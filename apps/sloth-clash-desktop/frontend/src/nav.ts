import type { ComponentType, SVGProps } from 'react'

import {
  IconAccount,
  IconAdvanced,
  IconConnections,
  IconCorp,
  IconDevices,
  IconHome,
  IconLogs,
  IconProfiles,
  IconProxies,
  IconRoutes,
  IconRules,
  IconSettings,
} from './navIcons'
import type { Screen } from './types/app'

export const NAV_DEFS: {
  id: Screen
  labelKey: string
  Icon: ComponentType<SVGProps<SVGSVGElement>>
}[] = [
  { id: 'home', labelKey: 'nav.home', Icon: IconHome },
  { id: 'account', labelKey: 'nav.account', Icon: IconAccount },
  { id: 'operator', labelKey: 'settings.operator', Icon: IconCorp },
  { id: 'profiles', labelKey: 'nav.profiles', Icon: IconProfiles },
  { id: 'proxies', labelKey: 'nav.proxies', Icon: IconProxies },
  { id: 'connections', labelKey: 'nav.connections', Icon: IconConnections },
  { id: 'rules', labelKey: 'nav.rules', Icon: IconRules },
  { id: 'routes', labelKey: 'nav.routes', Icon: IconRoutes },
  { id: 'logs', labelKey: 'nav.logs', Icon: IconLogs },
  { id: 'devices', labelKey: 'nav.devices', Icon: IconDevices },
  { id: 'corp', labelKey: 'nav.corp', Icon: IconCorp },
  { id: 'advanced', labelKey: 'nav.advanced', Icon: IconAdvanced },
  { id: 'settings', labelKey: 'nav.settings', Icon: IconSettings },
]
