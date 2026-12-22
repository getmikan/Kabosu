export namespace companion {
  export class ActionView {
    id: string
    label: string

    static createFrom(source: any = {}) {
      return new ActionView(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.id = source['id']
      this.label = source['label']
    }
  }
  export class AgentInfo {
    deviceId: string
    name: string
    app: string
    ver: number
    fp: string
    host: string
    port: number
    paired: boolean
    reachable: boolean
    supported: boolean

    static createFrom(source: any = {}) {
      return new AgentInfo(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.deviceId = source['deviceId']
      this.name = source['name']
      this.app = source['app']
      this.ver = source['ver']
      this.fp = source['fp']
      this.host = source['host']
      this.port = source['port']
      this.paired = source['paired']
      this.reachable = source['reachable']
      this.supported = source['supported']
    }
  }
  export class ConnectionView {
    id: string
    host: string
    network: string
    process: string
    rule: string
    chains: string[]
    upload: number
    download: number
    start: number

    static createFrom(source: any = {}) {
      return new ConnectionView(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.id = source['id']
      this.host = source['host']
      this.network = source['network']
      this.process = source['process']
      this.rule = source['rule']
      this.chains = source['chains']
      this.upload = source['upload']
      this.download = source['download']
      this.start = source['start']
    }
  }
  export class ConnectionsView {
    uploadTotal: number
    downloadTotal: number
    connections: ConnectionView[]

    static createFrom(source: any = {}) {
      return new ConnectionsView(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.uploadTotal = source['uploadTotal']
      this.downloadTotal = source['downloadTotal']
      this.connections = this.convertValues(
        source['connections'],
        ConnectionView,
      )
    }

    convertValues(a: any, classs: any, asMap: boolean = false): any {
      if (!a) {
        return a
      }
      if (a.slice && a.map) {
        return (a as any[]).map((elem) => this.convertValues(elem, classs))
      } else if ('object' === typeof a) {
        if (asMap) {
          for (const key of Object.keys(a)) {
            a[key] = new classs(a[key])
          }
          return a
        }
        return new classs(a)
      }
      return a
    }
  }
  export class DelayView {
    name: string
    delay: number

    static createFrom(source: any = {}) {
      return new DelayView(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.name = source['name']
      this.delay = source['delay']
    }
  }
  export class LogLineView {
    time: number
    level: string
    msg: string

    static createFrom(source: any = {}) {
      return new LogLineView(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.time = source['time']
      this.level = source['level']
      this.msg = source['msg']
    }
  }
  export class ModeView {
    mode: string
    modes: string[]

    static createFrom(source: any = {}) {
      return new ModeView(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.mode = source['mode']
      this.modes = source['modes']
    }
  }
  export class PowerResult {
    ok: boolean
    power: string

    static createFrom(source: any = {}) {
      return new PowerResult(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.ok = source['ok']
      this.power = source['power']
    }
  }
  export class UsageView {
    upload: number
    download: number
    total: number
    expire: number

    static createFrom(source: any = {}) {
      return new UsageView(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.upload = source['upload']
      this.download = source['download']
      this.total = source['total']
      this.expire = source['expire']
    }
  }
  export class ProfileView {
    id: string
    name: string
    type: string
    updatedAt: number
    usage?: UsageView

    static createFrom(source: any = {}) {
      return new ProfileView(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.id = source['id']
      this.name = source['name']
      this.type = source['type']
      this.updatedAt = source['updatedAt']
      this.usage = this.convertValues(source['usage'], UsageView)
    }

    convertValues(a: any, classs: any, asMap: boolean = false): any {
      if (!a) {
        return a
      }
      if (a.slice && a.map) {
        return (a as any[]).map((elem) => this.convertValues(elem, classs))
      } else if ('object' === typeof a) {
        if (asMap) {
          for (const key of Object.keys(a)) {
            a[key] = new classs(a[key])
          }
          return a
        }
        return new classs(a)
      }
      return a
    }
  }
  export class ProfilesView {
    active: string
    profiles: ProfileView[]

    static createFrom(source: any = {}) {
      return new ProfilesView(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.active = source['active']
      this.profiles = this.convertValues(source['profiles'], ProfileView)
    }

    convertValues(a: any, classs: any, asMap: boolean = false): any {
      if (!a) {
        return a
      }
      if (a.slice && a.map) {
        return (a as any[]).map((elem) => this.convertValues(elem, classs))
      } else if ('object' === typeof a) {
        if (asMap) {
          for (const key of Object.keys(a)) {
            a[key] = new classs(a[key])
          }
          return a
        }
        return new classs(a)
      }
      return a
    }
  }
  export class ProviderView {
    name: string
    kind: string
    vehicle: string
    count: number
    updatedAt: number
    usage?: UsageView

    static createFrom(source: any = {}) {
      return new ProviderView(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.name = source['name']
      this.kind = source['kind']
      this.vehicle = source['vehicle']
      this.count = source['count']
      this.updatedAt = source['updatedAt']
      this.usage = this.convertValues(source['usage'], UsageView)
    }

    convertValues(a: any, classs: any, asMap: boolean = false): any {
      if (!a) {
        return a
      }
      if (a.slice && a.map) {
        return (a as any[]).map((elem) => this.convertValues(elem, classs))
      } else if ('object' === typeof a) {
        if (asMap) {
          for (const key of Object.keys(a)) {
            a[key] = new classs(a[key])
          }
          return a
        }
        return new classs(a)
      }
      return a
    }
  }
  export class ProxyNodeView {
    name: string
    type: string
    delay: number

    static createFrom(source: any = {}) {
      return new ProxyNodeView(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.name = source['name']
      this.type = source['type']
      this.delay = source['delay']
    }
  }
  export class ProxyGroupView {
    name: string
    type: string
    now: string
    fixed: string
    selectable: boolean
    nodes: ProxyNodeView[]

    static createFrom(source: any = {}) {
      return new ProxyGroupView(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.name = source['name']
      this.type = source['type']
      this.now = source['now']
      this.fixed = source['fixed']
      this.selectable = source['selectable']
      this.nodes = this.convertValues(source['nodes'], ProxyNodeView)
    }

    convertValues(a: any, classs: any, asMap: boolean = false): any {
      if (!a) {
        return a
      }
      if (a.slice && a.map) {
        return (a as any[]).map((elem) => this.convertValues(elem, classs))
      } else if ('object' === typeof a) {
        if (asMap) {
          for (const key of Object.keys(a)) {
            a[key] = new classs(a[key])
          }
          return a
        }
        return new classs(a)
      }
      return a
    }
  }

  export class SelectResult {
    group: string
    now: string

    static createFrom(source: any = {}) {
      return new SelectResult(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.group = source['group']
      this.now = source['now']
    }
  }
  export class SettingView {
    key: string
    type: string
    value: any
    options: string[]
    label: string

    static createFrom(source: any = {}) {
      return new SettingView(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.key = source['key']
      this.type = source['type']
      this.value = source['value']
      this.options = source['options']
      this.label = source['label']
    }
  }
  export class SummaryView {
    mode: string
    profile: string
    proxy: string
    appVersion: string
    coreVersion: string

    static createFrom(source: any = {}) {
      return new SummaryView(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.mode = source['mode']
      this.profile = source['profile']
      this.proxy = source['proxy']
      this.appVersion = source['appVersion']
      this.coreVersion = source['coreVersion']
    }
  }
  export class StatusView {
    deviceId: string
    name: string
    app: string
    ver: number
    power: string
    capabilities: string[]
    summary?: SummaryView

    static createFrom(source: any = {}) {
      return new StatusView(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.deviceId = source['deviceId']
      this.name = source['name']
      this.app = source['app']
      this.ver = source['ver']
      this.power = source['power']
      this.capabilities = source['capabilities']
      this.summary = this.convertValues(source['summary'], SummaryView)
    }

    convertValues(a: any, classs: any, asMap: boolean = false): any {
      if (!a) {
        return a
      }
      if (a.slice && a.map) {
        return (a as any[]).map((elem) => this.convertValues(elem, classs))
      } else if ('object' === typeof a) {
        if (asMap) {
          for (const key of Object.keys(a)) {
            a[key] = new classs(a[key])
          }
          return a
        }
        return new classs(a)
      }
      return a
    }
  }

  export class TrafficView {
    up: number
    down: number
    upTotal: number
    downTotal: number

    static createFrom(source: any = {}) {
      return new TrafficView(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.up = source['up']
      this.down = source['down']
      this.upTotal = source['upTotal']
      this.downTotal = source['downTotal']
    }
  }
}

export namespace main {
  export class BrandManifest {
    showOperatorTab?: boolean
    hideRouting?: boolean
    lockConfigScript?: boolean
    primaryProxyGroup?: string
    proxyGroupLayout?: string
    enabled: boolean
    name?: string
    tagline?: string
    logoUrl?: string
    logoLightUrl?: string
    accentColor?: string
    websiteUrl?: string
    supportUrl?: string
    telegramUrl?: string
    botUrl?: string
    privacyUrl?: string
    termsUrl?: string
    helpUrl?: string
    statusUrl?: string
    renewUrl?: string
    cabinetUrl?: string
    userDisplayName?: string
    greeting?: string
    devicesUsed?: number
    devicesLimit?: number
    hideGlobalMode?: boolean
    hideProxyMode?: boolean
    hideLocalConfigs?: boolean
    hideAdvanced?: boolean

    static createFrom(source: any = {}) {
      return new BrandManifest(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.showOperatorTab = source['showOperatorTab']
      this.hideRouting = source['hideRouting']
      this.lockConfigScript = source['lockConfigScript']
      this.primaryProxyGroup = source['primaryProxyGroup']
      this.proxyGroupLayout = source['proxyGroupLayout']
      this.enabled = source['enabled']
      this.name = source['name']
      this.tagline = source['tagline']
      this.logoUrl = source['logoUrl']
      this.logoLightUrl = source['logoLightUrl']
      this.accentColor = source['accentColor']
      this.websiteUrl = source['websiteUrl']
      this.supportUrl = source['supportUrl']
      this.telegramUrl = source['telegramUrl']
      this.botUrl = source['botUrl']
      this.privacyUrl = source['privacyUrl']
      this.termsUrl = source['termsUrl']
      this.helpUrl = source['helpUrl']
      this.statusUrl = source['statusUrl']
      this.renewUrl = source['renewUrl']
      this.cabinetUrl = source['cabinetUrl']
      this.userDisplayName = source['userDisplayName']
      this.greeting = source['greeting']
      this.devicesUsed = source['devicesUsed']
      this.devicesLimit = source['devicesLimit']
      this.hideGlobalMode = source['hideGlobalMode']
      this.hideProxyMode = source['hideProxyMode']
      this.hideLocalConfigs = source['hideLocalConfigs']
      this.hideAdvanced = source['hideAdvanced']
    }
  }
  export class ActiveBranding {
    manifest?: BrandManifest
    logoDataUri?: string
    logoLightDataUri?: string

    static createFrom(source: any = {}) {
      return new ActiveBranding(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.manifest = this.convertValues(source['manifest'], BrandManifest)
      this.logoDataUri = source['logoDataUri']
      this.logoLightDataUri = source['logoLightDataUri']
    }

    convertValues(a: any, classs: any, asMap: boolean = false): any {
      if (!a) {
        return a
      }
      if (a.slice && a.map) {
        return (a as any[]).map((elem) => this.convertValues(elem, classs))
      } else if ('object' === typeof a) {
        if (asMap) {
          for (const key of Object.keys(a)) {
            a[key] = new classs(a[key])
          }
          return a
        }
        return new classs(a)
      }
      return a
    }
  }
  export class AdvancedGeoStatus {
    geoIpPath: string
    geoIpSize: number
    geoIpModified: number
    geoSitePath: string
    geoSiteSize: number
    geoSiteModified: number

    static createFrom(source: any = {}) {
      return new AdvancedGeoStatus(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.geoIpPath = source['geoIpPath']
      this.geoIpSize = source['geoIpSize']
      this.geoIpModified = source['geoIpModified']
      this.geoSitePath = source['geoSitePath']
      this.geoSiteSize = source['geoSiteSize']
      this.geoSiteModified = source['geoSiteModified']
    }
  }
  export class AdvancedPaths {
    dataRoot: string
    runtimeDir: string
    profilesJson: string
    prefsJson: string
    debugLog: string
    serviceLog: string
    geoDir: string
    activeConfig: string

    static createFrom(source: any = {}) {
      return new AdvancedPaths(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.dataRoot = source['dataRoot']
      this.runtimeDir = source['runtimeDir']
      this.profilesJson = source['profilesJson']
      this.prefsJson = source['prefsJson']
      this.debugLog = source['debugLog']
      this.serviceLog = source['serviceLog']
      this.geoDir = source['geoDir']
      this.activeConfig = source['activeConfig']
    }
  }
  export class AgeKeyPair {
    publicKey: string
    secretKey: string

    static createFrom(source: any = {}) {
      return new AgeKeyPair(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.publicKey = source['publicKey']
      this.secretKey = source['secretKey']
    }
  }
  export class AppRoutingIssue {
    kind: string
    proxy?: string
    routeId?: string
    route?: string
    server?: string
    site?: string

    static createFrom(source: any = {}) {
      return new AppRoutingIssue(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.kind = source['kind']
      this.proxy = source['proxy']
      this.routeId = source['routeId']
      this.route = source['route']
      this.server = source['server']
      this.site = source['site']
    }
  }
  export class AppRoutingProxyDown {
    id: string
    name: string
    error: string
    routes?: string[]

    static createFrom(source: any = {}) {
      return new AppRoutingProxyDown(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.id = source['id']
      this.name = source['name']
      this.error = source['error']
      this.routes = source['routes']
    }
  }
  export class Route {
    id: string
    apps?: string[]
    sites?: string[]
    sitesInApps?: boolean
    disabled?: boolean
    target: string

    static createFrom(source: any = {}) {
      return new Route(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.id = source['id']
      this.apps = source['apps']
      this.sites = source['sites']
      this.sitesInApps = source['sitesInApps']
      this.disabled = source['disabled']
      this.target = source['target']
    }
  }
  export class CustomProxy {
    id: string
    name: string
    type: string
    server: string
    port: number
    username?: string
    viaVpn?: boolean

    static createFrom(source: any = {}) {
      return new CustomProxy(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.id = source['id']
      this.name = source['name']
      this.type = source['type']
      this.server = source['server']
      this.port = source['port']
      this.username = source['username']
      this.viaVpn = source['viaVpn']
    }
  }
  export class AppRoutingSettings {
    proxies?: CustomProxy[]
    routes?: Route[]

    static createFrom(source: any = {}) {
      return new AppRoutingSettings(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.proxies = this.convertValues(source['proxies'], CustomProxy)
      this.routes = this.convertValues(source['routes'], Route)
    }

    convertValues(a: any, classs: any, asMap: boolean = false): any {
      if (!a) {
        return a
      }
      if (a.slice && a.map) {
        return (a as any[]).map((elem) => this.convertValues(elem, classs))
      } else if ('object' === typeof a) {
        if (asMap) {
          for (const key of Object.keys(a)) {
            a[key] = new classs(a[key])
          }
          return a
        }
        return new classs(a)
      }
      return a
    }
  }
  export class AppRoutingState {
    issues?: AppRoutingIssue[]
    down?: AppRoutingProxyDown[]
    delays?: Record<string, number>

    static createFrom(source: any = {}) {
      return new AppRoutingState(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.issues = this.convertValues(source['issues'], AppRoutingIssue)
      this.down = this.convertValues(source['down'], AppRoutingProxyDown)
      this.delays = source['delays']
    }

    convertValues(a: any, classs: any, asMap: boolean = false): any {
      if (!a) {
        return a
      }
      if (a.slice && a.map) {
        return (a as any[]).map((elem) => this.convertValues(elem, classs))
      } else if ('object' === typeof a) {
        if (asMap) {
          for (const key of Object.keys(a)) {
            a[key] = new classs(a[key])
          }
          return a
        }
        return new classs(a)
      }
      return a
    }
  }
  export class UIState {
    isLoading: boolean
    activeModal?: string
    activeScreen: string

    static createFrom(source: any = {}) {
      return new UIState(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.isLoading = source['isLoading']
      this.activeModal = source['activeModal']
      this.activeScreen = source['activeScreen']
    }
  }
  export class EgressGuardState {
    active: boolean
    interface?: string
    turnedOff?: string[]
    gaveUp?: string[]
    error?: string

    static createFrom(source: any = {}) {
      return new EgressGuardState(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.active = source['active']
      this.interface = source['interface']
      this.turnedOff = source['turnedOff']
      this.gaveUp = source['gaveUp']
      this.error = source['error']
    }
  }
  export class KillSwitchState {
    active: boolean
    tunBound?: boolean
    error?: string

    static createFrom(source: any = {}) {
      return new KillSwitchState(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.active = source['active']
      this.tunBound = source['tunBound']
      this.error = source['error']
    }
  }
  export class HomeInsight {
    nodeLatencyMs: number
    latencyError?: string
    exitIp?: string
    exitLine?: string
    exitFlagIso2?: string
    directIp?: string
    directFlagIso2?: string
    directError?: string
    lastError?: string
    uploadKbps: number
    downloadKbps: number
    trafficError?: string
    updatedAt?: number

    static createFrom(source: any = {}) {
      return new HomeInsight(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.nodeLatencyMs = source['nodeLatencyMs']
      this.latencyError = source['latencyError']
      this.exitIp = source['exitIp']
      this.exitLine = source['exitLine']
      this.exitFlagIso2 = source['exitFlagIso2']
      this.directIp = source['directIp']
      this.directFlagIso2 = source['directFlagIso2']
      this.directError = source['directError']
      this.lastError = source['lastError']
      this.uploadKbps = source['uploadKbps']
      this.downloadKbps = source['downloadKbps']
      this.trafficError = source['trafficError']
      this.updatedAt = source['updatedAt']
    }
  }
  export class CoreState {
    running: boolean
    lifecycle?: string
    version?: string
    controllerAddr?: string
    mixedPort?: number
    lastError?: string

    static createFrom(source: any = {}) {
      return new CoreState(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.running = source['running']
      this.lifecycle = source['lifecycle']
      this.version = source['version']
      this.controllerAddr = source['controllerAddr']
      this.mixedPort = source['mixedPort']
      this.lastError = source['lastError']
    }
  }
  export class ServiceState {
    installed: boolean
    running: boolean
    lastError?: string
    corePinMismatch?: boolean
    unreachable?: boolean

    static createFrom(source: any = {}) {
      return new ServiceState(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.installed = source['installed']
      this.running = source['running']
      this.lastError = source['lastError']
      this.corePinMismatch = source['corePinMismatch']
      this.unreachable = source['unreachable']
    }
  }
  export class ProxyGroup {
    name: string
    type: string
    proxies: string[]
    selected?: string
    hidden?: boolean
    icon?: string
    chainAlive?: boolean
    failedHop?: string
    chainError?: string

    static createFrom(source: any = {}) {
      return new ProxyGroup(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.name = source['name']
      this.type = source['type']
      this.proxies = source['proxies']
      this.selected = source['selected']
      this.hidden = source['hidden']
      this.icon = source['icon']
      this.chainAlive = source['chainAlive']
      this.failedHop = source['failedHop']
      this.chainError = source['chainError']
    }
  }
  export class ProxyState {
    groups: ProxyGroup[]
    activeGroup?: string
    lastGoodGroup?: string

    static createFrom(source: any = {}) {
      return new ProxyState(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.groups = this.convertValues(source['groups'], ProxyGroup)
      this.activeGroup = source['activeGroup']
      this.lastGoodGroup = source['lastGoodGroup']
    }

    convertValues(a: any, classs: any, asMap: boolean = false): any {
      if (!a) {
        return a
      }
      if (a.slice && a.map) {
        return (a as any[]).map((elem) => this.convertValues(elem, classs))
      } else if ('object' === typeof a) {
        if (asMap) {
          for (const key of Object.keys(a)) {
            a[key] = new classs(a[key])
          }
          return a
        }
        return new classs(a)
      }
      return a
    }
  }
  export class DesyncCustomEntry {
    id: string
    domain: string
    process?: string
    kind?: string
    route?: string
    service?: string
    enabled: boolean

    static createFrom(source: any = {}) {
      return new DesyncCustomEntry(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.id = source['id']
      this.domain = source['domain']
      this.process = source['process']
      this.kind = source['kind']
      this.route = source['route']
      this.service = source['service']
      this.enabled = source['enabled']
    }
  }
  export class DesyncSettings {
    enabled: boolean
    youtube: boolean
    discord: boolean
    discordUDP: boolean
    custom?: DesyncCustomEntry[]

    static createFrom(source: any = {}) {
      return new DesyncSettings(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.enabled = source['enabled']
      this.youtube = source['youtube']
      this.discord = source['discord']
      this.discordUDP = source['discordUDP']
      this.custom = this.convertValues(source['custom'], DesyncCustomEntry)
    }

    convertValues(a: any, classs: any, asMap: boolean = false): any {
      if (!a) {
        return a
      }
      if (a.slice && a.map) {
        return (a as any[]).map((elem) => this.convertValues(elem, classs))
      } else if ('object' === typeof a) {
        if (asMap) {
          for (const key of Object.keys(a)) {
            a[key] = new classs(a[key])
          }
          return a
        }
        return new classs(a)
      }
      return a
    }
  }
  export class MikanSection {
    id: number
    name: string
    group?: string
    proxies?: string[]

    static createFrom(source: any = {}) {
      return new MikanSection(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.id = source['id']
      this.name = source['name']
      this.group = source['group']
      this.proxies = source['proxies']
    }
  }
  export class MikanSections {
    main?: string
    sections: MikanSection[]

    static createFrom(source: any = {}) {
      return new MikanSections(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.main = source['main']
      this.sections = this.convertValues(source['sections'], MikanSection)
    }

    convertValues(a: any, classs: any, asMap: boolean = false): any {
      if (!a) {
        return a
      }
      if (a.slice && a.map) {
        return (a as any[]).map((elem) => this.convertValues(elem, classs))
      } else if ('object' === typeof a) {
        if (asMap) {
          for (const key of Object.keys(a)) {
            a[key] = new classs(a[key])
          }
          return a
        }
        return new classs(a)
      }
      return a
    }
  }
  export class MikanServerGroup {
    id: number
    name: string
    mode: string
    used: number
    limit?: number
    extra: number
    left?: number
    exhausted: boolean
    proxies?: string[]

    static createFrom(source: any = {}) {
      return new MikanServerGroup(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.id = source['id']
      this.name = source['name']
      this.mode = source['mode']
      this.used = source['used']
      this.limit = source['limit']
      this.extra = source['extra']
      this.left = source['left']
      this.exhausted = source['exhausted']
      this.proxies = source['proxies']
    }
  }
  export class MikanGroups {
    resetsAt?: number
    groups: MikanServerGroup[]

    static createFrom(source: any = {}) {
      return new MikanGroups(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.resetsAt = source['resetsAt']
      this.groups = this.convertValues(source['groups'], MikanServerGroup)
    }

    convertValues(a: any, classs: any, asMap: boolean = false): any {
      if (!a) {
        return a
      }
      if (a.slice && a.map) {
        return (a as any[]).map((elem) => this.convertValues(elem, classs))
      } else if ('object' === typeof a) {
        if (asMap) {
          for (const key of Object.keys(a)) {
            a[key] = new classs(a[key])
          }
          return a
        }
        return new classs(a)
      }
      return a
    }
  }
  export class SubscriptionPanel {
    webPageUrl?: string
    announcementUrl?: string
    updateIntervalMinutes?: number
    shareLinksLocked?: boolean
    networkStack?: string
    hwidActive?: boolean
    hwidNotSupported?: boolean
    hwidMaxDevicesReached?: boolean
    hwidLimit?: boolean
    groups?: MikanGroups
    sections?: MikanSections
    brand?: BrandManifest
    mikan?: boolean
    mikanConn?: string
    moveTo?: string
    fallbackUrl?: string
    autoConnect?: string

    static createFrom(source: any = {}) {
      return new SubscriptionPanel(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.webPageUrl = source['webPageUrl']
      this.announcementUrl = source['announcementUrl']
      this.updateIntervalMinutes = source['updateIntervalMinutes']
      this.shareLinksLocked = source['shareLinksLocked']
      this.networkStack = source['networkStack']
      this.hwidActive = source['hwidActive']
      this.hwidNotSupported = source['hwidNotSupported']
      this.hwidMaxDevicesReached = source['hwidMaxDevicesReached']
      this.hwidLimit = source['hwidLimit']
      this.groups = this.convertValues(source['groups'], MikanGroups)
      this.sections = this.convertValues(source['sections'], MikanSections)
      this.brand = this.convertValues(source['brand'], BrandManifest)
      this.mikan = source['mikan']
      this.mikanConn = source['mikanConn']
      this.moveTo = source['moveTo']
      this.fallbackUrl = source['fallbackUrl']
      this.autoConnect = source['autoConnect']
    }

    convertValues(a: any, classs: any, asMap: boolean = false): any {
      if (!a) {
        return a
      }
      if (a.slice && a.map) {
        return (a as any[]).map((elem) => this.convertValues(elem, classs))
      } else if ('object' === typeof a) {
        if (asMap) {
          for (const key of Object.keys(a)) {
            a[key] = new classs(a[key])
          }
          return a
        }
        return new classs(a)
      }
      return a
    }
  }
  export class Profile {
    panel?: SubscriptionPanel
    id: string
    name: string
    type: string
    kind?: string
    url?: string
    ageSecretKey?: string
    subscriptionInfo?: string
    subscriptionSupportUrl?: string
    subscriptionAnnouncement?: string
    lastUpdated?: number
    lastUpdateAttempt?: number
    lastUpdateError?: string
    lastUpdateErrorTransient?: boolean
    autoUpdateEnabled?: boolean
    autoUpdateIntervalMinutes?: number
    mergeTemplate?: string
    rulesTemplate?: string
    proxyTemplate?: string
    scriptOverride?: string
    scriptError?: string
    scriptErrorLine?: number
    scriptErrorColumn?: number
    scriptConsole?: string[]
    scriptConsoleTruncated?: boolean
    scriptLastDurationMs?: number
    skipAutoConfig?: boolean
    lastGoodGroup?: string
    desync?: DesyncSettings
    desyncProviderMode?: string

    static createFrom(source: any = {}) {
      return new Profile(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.panel = this.convertValues(source['panel'], SubscriptionPanel)
      this.id = source['id']
      this.name = source['name']
      this.type = source['type']
      this.kind = source['kind']
      this.url = source['url']
      this.ageSecretKey = source['ageSecretKey']
      this.subscriptionInfo = source['subscriptionInfo']
      this.subscriptionSupportUrl = source['subscriptionSupportUrl']
      this.subscriptionAnnouncement = source['subscriptionAnnouncement']
      this.lastUpdated = source['lastUpdated']
      this.lastUpdateAttempt = source['lastUpdateAttempt']
      this.lastUpdateError = source['lastUpdateError']
      this.lastUpdateErrorTransient = source['lastUpdateErrorTransient']
      this.autoUpdateEnabled = source['autoUpdateEnabled']
      this.autoUpdateIntervalMinutes = source['autoUpdateIntervalMinutes']
      this.mergeTemplate = source['mergeTemplate']
      this.rulesTemplate = source['rulesTemplate']
      this.proxyTemplate = source['proxyTemplate']
      this.scriptOverride = source['scriptOverride']
      this.scriptError = source['scriptError']
      this.scriptErrorLine = source['scriptErrorLine']
      this.scriptErrorColumn = source['scriptErrorColumn']
      this.scriptConsole = source['scriptConsole']
      this.scriptConsoleTruncated = source['scriptConsoleTruncated']
      this.scriptLastDurationMs = source['scriptLastDurationMs']
      this.skipAutoConfig = source['skipAutoConfig']
      this.lastGoodGroup = source['lastGoodGroup']
      this.desync = this.convertValues(source['desync'], DesyncSettings)
      this.desyncProviderMode = source['desyncProviderMode']
    }

    convertValues(a: any, classs: any, asMap: boolean = false): any {
      if (!a) {
        return a
      }
      if (a.slice && a.map) {
        return (a as any[]).map((elem) => this.convertValues(elem, classs))
      } else if ('object' === typeof a) {
        if (asMap) {
          for (const key of Object.keys(a)) {
            a[key] = new classs(a[key])
          }
          return a
        }
        return new classs(a)
      }
      return a
    }
  }
  export class ProfileState {
    activeProfileId?: string
    profiles: Profile[]

    static createFrom(source: any = {}) {
      return new ProfileState(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.activeProfileId = source['activeProfileId']
      this.profiles = this.convertValues(source['profiles'], Profile)
    }

    convertValues(a: any, classs: any, asMap: boolean = false): any {
      if (!a) {
        return a
      }
      if (a.slice && a.map) {
        return (a as any[]).map((elem) => this.convertValues(elem, classs))
      } else if ('object' === typeof a) {
        if (asMap) {
          for (const key of Object.keys(a)) {
            a[key] = new classs(a[key])
          }
          return a
        }
        return new classs(a)
      }
      return a
    }
  }
  export class ModeState {
    current: string
    lastNonDirectMode?: string

    static createFrom(source: any = {}) {
      return new ModeState(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.current = source['current']
      this.lastNonDirectMode = source['lastNonDirectMode']
    }
  }
  export class ConnectionState {
    status: string
    health?: string
    lastError?: string
    lastWarning?: string
    since?: number

    static createFrom(source: any = {}) {
      return new ConnectionState(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.status = source['status']
      this.health = source['health']
      this.lastError = source['lastError']
      this.lastWarning = source['lastWarning']
      this.since = source['since']
    }
  }
  export class AppState {
    connection: ConnectionState
    mode: ModeState
    traffic: string
    profile: ProfileState
    proxy: ProxyState
    service: ServiceState
    core: CoreState
    insight: HomeInsight
    killSwitch: KillSwitchState
    egressGuard: EgressGuardState
    appRouting: AppRoutingState
    ui: UIState
    updatedAt: number

    static createFrom(source: any = {}) {
      return new AppState(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.connection = this.convertValues(
        source['connection'],
        ConnectionState,
      )
      this.mode = this.convertValues(source['mode'], ModeState)
      this.traffic = source['traffic']
      this.profile = this.convertValues(source['profile'], ProfileState)
      this.proxy = this.convertValues(source['proxy'], ProxyState)
      this.service = this.convertValues(source['service'], ServiceState)
      this.core = this.convertValues(source['core'], CoreState)
      this.insight = this.convertValues(source['insight'], HomeInsight)
      this.killSwitch = this.convertValues(
        source['killSwitch'],
        KillSwitchState,
      )
      this.egressGuard = this.convertValues(
        source['egressGuard'],
        EgressGuardState,
      )
      this.appRouting = this.convertValues(
        source['appRouting'],
        AppRoutingState,
      )
      this.ui = this.convertValues(source['ui'], UIState)
      this.updatedAt = source['updatedAt']
    }

    convertValues(a: any, classs: any, asMap: boolean = false): any {
      if (!a) {
        return a
      }
      if (a.slice && a.map) {
        return (a as any[]).map((elem) => this.convertValues(elem, classs))
      } else if ('object' === typeof a) {
        if (asMap) {
          for (const key of Object.keys(a)) {
            a[key] = new classs(a[key])
          }
          return a
        }
        return new classs(a)
      }
      return a
    }
  }
  export class AppUpdateSettings {
    autoCheckEnabled?: boolean
    channel?: string

    static createFrom(source: any = {}) {
      return new AppUpdateSettings(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.autoCheckEnabled = source['autoCheckEnabled']
      this.channel = source['channel']
    }
  }

  export class ConnectionMeta {
    network?: string
    type?: string
    host?: string
    sourceIP?: string
    sourcePort?: string
    destinationIP?: string
    destinationPort?: string
    process?: string

    static createFrom(source: any = {}) {
      return new ConnectionMeta(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.network = source['network']
      this.type = source['type']
      this.host = source['host']
      this.sourceIP = source['sourceIP']
      this.sourcePort = source['sourcePort']
      this.destinationIP = source['destinationIP']
      this.destinationPort = source['destinationPort']
      this.process = source['process']
    }
  }
  export class ConnectionItem {
    id: string
    metadata: ConnectionMeta
    upload: number
    download: number
    start?: string
    rule?: string
    rulePayload?: string
    chains?: string[]

    static createFrom(source: any = {}) {
      return new ConnectionItem(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.id = source['id']
      this.metadata = this.convertValues(source['metadata'], ConnectionMeta)
      this.upload = source['upload']
      this.download = source['download']
      this.start = source['start']
      this.rule = source['rule']
      this.rulePayload = source['rulePayload']
      this.chains = source['chains']
    }

    convertValues(a: any, classs: any, asMap: boolean = false): any {
      if (!a) {
        return a
      }
      if (a.slice && a.map) {
        return (a as any[]).map((elem) => this.convertValues(elem, classs))
      } else if ('object' === typeof a) {
        if (asMap) {
          for (const key of Object.keys(a)) {
            a[key] = new classs(a[key])
          }
          return a
        }
        return new classs(a)
      }
      return a
    }
  }

  export class ConnectionSettings {
    allowLan?: boolean
    dnsIpv6?: boolean
    smartDns?: boolean
    mixedPort?: number

    static createFrom(source: any = {}) {
      return new ConnectionSettings(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.allowLan = source['allowLan']
      this.dnsIpv6 = source['dnsIpv6']
      this.smartDns = source['smartDns']
      this.mixedPort = source['mixedPort']
    }
  }

  export class ConnectionsOverview {
    controller: string
    reachable: boolean
    lastError?: string
    uploadTotal: number
    downloadTotal: number
    connections: ConnectionItem[]

    static createFrom(source: any = {}) {
      return new ConnectionsOverview(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.controller = source['controller']
      this.reachable = source['reachable']
      this.lastError = source['lastError']
      this.uploadTotal = source['uploadTotal']
      this.downloadTotal = source['downloadTotal']
      this.connections = this.convertValues(
        source['connections'],
        ConnectionItem,
      )
    }

    convertValues(a: any, classs: any, asMap: boolean = false): any {
      if (!a) {
        return a
      }
      if (a.slice && a.map) {
        return (a as any[]).map((elem) => this.convertValues(elem, classs))
      } else if ('object' === typeof a) {
        if (asMap) {
          for (const key of Object.keys(a)) {
            a[key] = new classs(a[key])
          }
          return a
        }
        return new classs(a)
      }
      return a
    }
  }
  export class CoreBuildInfo {
    version: string
    source: string
    ref?: string
    patches: string[]
    patchesUrl: string
    docUrl: string

    static createFrom(source: any = {}) {
      return new CoreBuildInfo(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.version = source['version']
      this.source = source['source']
      this.ref = source['ref']
      this.patches = source['patches']
      this.patchesUrl = source['patchesUrl']
      this.docUrl = source['docUrl']
    }
  }

  export class CorpVpnCertInfo {
    host: string
    subject: string
    issuer: string
    notBefore: string
    notAfter: string
    sha256Fingerprint: string
    spkiPin: string
    chainTrusted: boolean
    chainError?: string
    hostnameMatches: boolean
    hostnameError?: string
    expired: boolean
    matchesReported: boolean
    probeError?: string

    static createFrom(source: any = {}) {
      return new CorpVpnCertInfo(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.host = source['host']
      this.subject = source['subject']
      this.issuer = source['issuer']
      this.notBefore = source['notBefore']
      this.notAfter = source['notAfter']
      this.sha256Fingerprint = source['sha256Fingerprint']
      this.spkiPin = source['spkiPin']
      this.chainTrusted = source['chainTrusted']
      this.chainError = source['chainError']
      this.hostnameMatches = source['hostnameMatches']
      this.hostnameError = source['hostnameError']
      this.expired = source['expired']
      this.matchesReported = source['matchesReported']
      this.probeError = source['probeError']
    }
  }
  export class CorpVpnCredentials {
    gateway?: string
    username?: string
    servercert?: string

    static createFrom(source: any = {}) {
      return new CorpVpnCredentials(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.gateway = source['gateway']
      this.username = source['username']
      this.servercert = source['servercert']
    }
  }
  export class CorpVpnStatus {
    connected: boolean
    needsCertTrust: boolean
    servercertSha256: string
    routes: string[]
    dnsServers: string[]
    dnsDomains: string[]
    fullTunnel: boolean
    tundev: string
    gatewayIp: string
    logTail: string[]
    supported: boolean
    certError?: string
    certReason?: string
    previousServercert?: string
    certificate?: CorpVpnCertInfo

    static createFrom(source: any = {}) {
      return new CorpVpnStatus(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.connected = source['connected']
      this.needsCertTrust = source['needsCertTrust']
      this.servercertSha256 = source['servercertSha256']
      this.routes = source['routes']
      this.dnsServers = source['dnsServers']
      this.dnsDomains = source['dnsDomains']
      this.fullTunnel = source['fullTunnel']
      this.tundev = source['tundev']
      this.gatewayIp = source['gatewayIp']
      this.logTail = source['logTail']
      this.supported = source['supported']
      this.certError = source['certError']
      this.certReason = source['certReason']
      this.previousServercert = source['previousServercert']
      this.certificate = this.convertValues(
        source['certificate'],
        CorpVpnCertInfo,
      )
    }

    convertValues(a: any, classs: any, asMap: boolean = false): any {
      if (!a) {
        return a
      }
      if (a.slice && a.map) {
        return (a as any[]).map((elem) => this.convertValues(elem, classs))
      } else if ('object' === typeof a) {
        if (asMap) {
          for (const key of Object.keys(a)) {
            a[key] = new classs(a[key])
          }
          return a
        }
        return new classs(a)
      }
      return a
    }
  }

  export class UISettings {
    startMinimized?: boolean
    autoConnectOnStartup?: boolean
    closeToTray?: boolean
    autoConnectChosen?: boolean

    static createFrom(source: any = {}) {
      return new UISettings(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.startMinimized = source['startMinimized']
      this.autoConnectOnStartup = source['autoConnectOnStartup']
      this.closeToTray = source['closeToTray']
      this.autoConnectChosen = source['autoConnectChosen']
    }
  }
  export class TraySettings {
    iconStyle?: string

    static createFrom(source: any = {}) {
      return new TraySettings(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.iconStyle = source['iconStyle']
    }
  }
  export class ExperimentalSettings {
    corpVpnEnabled?: boolean

    static createFrom(source: any = {}) {
      return new ExperimentalSettings(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.corpVpnEnabled = source['corpVpnEnabled']
    }
  }
  export class PrivacySettings {
    hwidEnabled?: boolean
    onlineLookupsEnabled?: boolean
    onlineLookupsInstaller?: boolean
    killSwitch?: boolean
    killSwitchAllowLan?: boolean
    reachReports?: boolean

    static createFrom(source: any = {}) {
      return new PrivacySettings(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.hwidEnabled = source['hwidEnabled']
      this.onlineLookupsEnabled = source['onlineLookupsEnabled']
      this.onlineLookupsInstaller = source['onlineLookupsInstaller']
      this.killSwitch = source['killSwitch']
      this.killSwitchAllowLan = source['killSwitchAllowLan']
      this.reachReports = source['reachReports']
    }
  }
  export class DesyncNetworkCache {
    network: string
    youtube?: string
    discord?: string
    voice?: string
    custom?: Record<string, string>
    updated: number

    static createFrom(source: any = {}) {
      return new DesyncNetworkCache(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.network = source['network']
      this.youtube = source['youtube']
      this.discord = source['discord']
      this.voice = source['voice']
      this.custom = source['custom']
      this.updated = source['updated']
    }
  }
  export class RealitySettings {
    mlkem?: string
    clientVersion?: string

    static createFrom(source: any = {}) {
      return new RealitySettings(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.mlkem = source['mlkem']
      this.clientVersion = source['clientVersion']
    }
  }
  export class TrafficSettings {
    snifferEnabled?: boolean
    findProcessMode?: string

    static createFrom(source: any = {}) {
      return new TrafficSettings(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.snifferEnabled = source['snifferEnabled']
      this.findProcessMode = source['findProcessMode']
    }
  }
  export class TunSettings {
    stack?: string
    autoRoute?: boolean
    autoDetectInterface?: boolean
    strictRoute?: boolean
    dnsHijack?: string[]
    mtu?: number
    device?: string
    forwardingGuard?: boolean

    static createFrom(source: any = {}) {
      return new TunSettings(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.stack = source['stack']
      this.autoRoute = source['autoRoute']
      this.autoDetectInterface = source['autoDetectInterface']
      this.strictRoute = source['strictRoute']
      this.dnsHijack = source['dnsHijack']
      this.mtu = source['mtu']
      this.device = source['device']
      this.forwardingGuard = source['forwardingGuard']
    }
  }
  export class DesktopPrefs {
    tun: TunSettings
    traffic: TrafficSettings
    connection: ConnectionSettings
    reality: RealitySettings
    desyncCache?: DesyncNetworkCache[]
    privacy: PrivacySettings
    appUpdate: AppUpdateSettings
    experimental: ExperimentalSettings
    corpVpn: CorpVpnCredentials
    tray: TraySettings
    ui: UISettings
    appRouting: AppRoutingSettings
    lang?: string

    static createFrom(source: any = {}) {
      return new DesktopPrefs(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.tun = this.convertValues(source['tun'], TunSettings)
      this.traffic = this.convertValues(source['traffic'], TrafficSettings)
      this.connection = this.convertValues(
        source['connection'],
        ConnectionSettings,
      )
      this.reality = this.convertValues(source['reality'], RealitySettings)
      this.desyncCache = this.convertValues(
        source['desyncCache'],
        DesyncNetworkCache,
      )
      this.privacy = this.convertValues(source['privacy'], PrivacySettings)
      this.appUpdate = this.convertValues(
        source['appUpdate'],
        AppUpdateSettings,
      )
      this.experimental = this.convertValues(
        source['experimental'],
        ExperimentalSettings,
      )
      this.corpVpn = this.convertValues(source['corpVpn'], CorpVpnCredentials)
      this.tray = this.convertValues(source['tray'], TraySettings)
      this.ui = this.convertValues(source['ui'], UISettings)
      this.appRouting = this.convertValues(
        source['appRouting'],
        AppRoutingSettings,
      )
      this.lang = source['lang']
    }

    convertValues(a: any, classs: any, asMap: boolean = false): any {
      if (!a) {
        return a
      }
      if (a.slice && a.map) {
        return (a as any[]).map((elem) => this.convertValues(elem, classs))
      } else if ('object' === typeof a) {
        if (asMap) {
          for (const key of Object.keys(a)) {
            a[key] = new classs(a[key])
          }
          return a
        }
        return new classs(a)
      }
      return a
    }
  }
  export class DesyncAutoAttempt {
    at: number
    network?: string
    service: string
    candidate: string
    target?: string
    preset?: string
    ok: boolean
    code?: string
    durationMS: number
    sent?: number
    received?: number

    static createFrom(source: any = {}) {
      return new DesyncAutoAttempt(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.at = source['at']
      this.network = source['network']
      this.service = source['service']
      this.candidate = source['candidate']
      this.target = source['target']
      this.preset = source['preset']
      this.ok = source['ok']
      this.code = source['code']
      this.durationMS = source['durationMS']
      this.sent = source['sent']
      this.received = source['received']
    }
  }
  export class DesyncAutoService {
    route?: string
    phase: string
    candidate?: string
    attempt: number
    total: number
    code?: string
    updated: number

    static createFrom(source: any = {}) {
      return new DesyncAutoService(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.route = source['route']
      this.phase = source['phase']
      this.candidate = source['candidate']
      this.attempt = source['attempt']
      this.total = source['total']
      this.code = source['code']
      this.updated = source['updated']
    }
  }
  export class DesyncAutoStatus {
    running: boolean
    network?: string
    youtube: DesyncAutoService
    discord: DesyncAutoService
    voice: DesyncAutoService
    custom?: Record<string, DesyncAutoService>
    attempts: DesyncAutoAttempt[]

    static createFrom(source: any = {}) {
      return new DesyncAutoStatus(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.running = source['running']
      this.network = source['network']
      this.youtube = this.convertValues(source['youtube'], DesyncAutoService)
      this.discord = this.convertValues(source['discord'], DesyncAutoService)
      this.voice = this.convertValues(source['voice'], DesyncAutoService)
      this.custom = this.convertValues(
        source['custom'],
        DesyncAutoService,
        true,
      )
      this.attempts = this.convertValues(source['attempts'], DesyncAutoAttempt)
    }

    convertValues(a: any, classs: any, asMap: boolean = false): any {
      if (!a) {
        return a
      }
      if (a.slice && a.map) {
        return (a as any[]).map((elem) => this.convertValues(elem, classs))
      } else if ('object' === typeof a) {
        if (asMap) {
          for (const key of Object.keys(a)) {
            a[key] = new classs(a[key])
          }
          return a
        }
        return new classs(a)
      }
      return a
    }
  }
  export class DesyncCapability {
    method: string
    supported: boolean
    reason?: string
    inferred?: boolean
    conditional?: boolean

    static createFrom(source: any = {}) {
      return new DesyncCapability(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.method = source['method']
      this.supported = source['supported']
      this.reason = source['reason']
      this.inferred = source['inferred']
      this.conditional = source['conditional']
    }
  }
  export class DesyncStrategy {
    id: string
    name: string
    protocol: string
    kind: string
    variant: number
    description: string
    available: boolean
    reason?: string
    tried: boolean

    static createFrom(source: any = {}) {
      return new DesyncStrategy(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.id = source['id']
      this.name = source['name']
      this.protocol = source['protocol']
      this.kind = source['kind']
      this.variant = source['variant']
      this.description = source['description']
      this.available = source['available']
      this.reason = source['reason']
      this.tried = source['tried']
    }
  }
  export class DesyncCapabilityReport {
    os: string
    methods: DesyncCapability[]
    strategies: DesyncStrategy[]

    static createFrom(source: any = {}) {
      return new DesyncCapabilityReport(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.os = source['os']
      this.methods = this.convertValues(source['methods'], DesyncCapability)
      this.strategies = this.convertValues(source['strategies'], DesyncStrategy)
    }

    convertValues(a: any, classs: any, asMap: boolean = false): any {
      if (!a) {
        return a
      }
      if (a.slice && a.map) {
        return (a as any[]).map((elem) => this.convertValues(elem, classs))
      } else if ('object' === typeof a) {
        if (asMap) {
          for (const key of Object.keys(a)) {
            a[key] = new classs(a[key])
          }
          return a
        }
        return new classs(a)
      }
      return a
    }
  }

  export class DesyncRuleInput {
    kind: string
    value: string
    route: string

    static createFrom(source: any = {}) {
      return new DesyncRuleInput(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.kind = source['kind']
      this.value = source['value']
      this.route = source['route']
    }
  }
  export class DesyncService {
    id: string
    name: string
    domains: string[]

    static createFrom(source: any = {}) {
      return new DesyncService(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.id = source['id']
      this.name = source['name']
      this.domains = source['domains']
    }
  }

  export class DesyncStatus {
    settings: DesyncSettings
    platform: string
    coreSupported: boolean
    udpCoreSupported: boolean
    connected: boolean
    mode: string
    traffic: string
    desyncOnly: boolean
    providerMode: string

    static createFrom(source: any = {}) {
      return new DesyncStatus(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.settings = this.convertValues(source['settings'], DesyncSettings)
      this.platform = source['platform']
      this.coreSupported = source['coreSupported']
      this.udpCoreSupported = source['udpCoreSupported']
      this.connected = source['connected']
      this.mode = source['mode']
      this.traffic = source['traffic']
      this.desyncOnly = source['desyncOnly']
      this.providerMode = source['providerMode']
    }

    convertValues(a: any, classs: any, asMap: boolean = false): any {
      if (!a) {
        return a
      }
      if (a.slice && a.map) {
        return (a as any[]).map((elem) => this.convertValues(elem, classs))
      } else if ('object' === typeof a) {
        if (asMap) {
          for (const key of Object.keys(a)) {
            a[key] = new classs(a[key])
          }
          return a
        }
        return new classs(a)
      }
      return a
    }
  }

  export class MikanAccount {
    profileId?: string
    mikan: boolean
    available: boolean
    state?: mikanapi.State
    fetchedAt?: number
    hwidOff?: boolean
    error?: string
    retryAfter?: number

    static createFrom(source: any = {}) {
      return new MikanAccount(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.profileId = source['profileId']
      this.mikan = source['mikan']
      this.available = source['available']
      this.state = this.convertValues(source['state'], mikanapi.State)
      this.fetchedAt = source['fetchedAt']
      this.hwidOff = source['hwidOff']
      this.error = source['error']
      this.retryAfter = source['retryAfter']
    }

    convertValues(a: any, classs: any, asMap: boolean = false): any {
      if (!a) {
        return a
      }
      if (a.slice && a.map) {
        return (a as any[]).map((elem) => this.convertValues(elem, classs))
      } else if ('object' === typeof a) {
        if (asMap) {
          for (const key of Object.keys(a)) {
            a[key] = new classs(a[key])
          }
          return a
        }
        return new classs(a)
      }
      return a
    }
  }
  export class MikanActionResult {
    ok: boolean
    code?: string
    retryAfter?: number
    after?: number
    reportId?: number
    account?: MikanAccount

    static createFrom(source: any = {}) {
      return new MikanActionResult(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.ok = source['ok']
      this.code = source['code']
      this.retryAfter = source['retryAfter']
      this.after = source['after']
      this.reportId = source['reportId']
      this.account = this.convertValues(source['account'], MikanAccount)
    }

    convertValues(a: any, classs: any, asMap: boolean = false): any {
      if (!a) {
        return a
      }
      if (a.slice && a.map) {
        return (a as any[]).map((elem) => this.convertValues(elem, classs))
      } else if ('object' === typeof a) {
        if (asMap) {
          for (const key of Object.keys(a)) {
            a[key] = new classs(a[key])
          }
          return a
        }
        return new classs(a)
      }
      return a
    }
  }

  export class MikanReportPreview {
    logs: string
    bytes: number
    cut?: boolean

    static createFrom(source: any = {}) {
      return new MikanReportPreview(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.logs = source['logs']
      this.bytes = source['bytes']
      this.cut = source['cut']
    }
  }

  export class ProfileConfigPeek {
    path: string
    body: string
    lastError?: string

    static createFrom(source: any = {}) {
      return new ProfileConfigPeek(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.path = source['path']
      this.body = source['body']
      this.lastError = source['lastError']
    }
  }
  export class ProfilePaths {
    dataDir: string
    configPath: string

    static createFrom(source: any = {}) {
      return new ProfilePaths(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.dataDir = source['dataDir']
      this.configPath = source['configPath']
    }
  }
  export class ProfileProxyGroupsBaseline {
    groups: any[]
    isFullProfile: boolean
    lastError?: string

    static createFrom(source: any = {}) {
      return new ProfileProxyGroupsBaseline(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.groups = source['groups']
      this.isFullProfile = source['isFullProfile']
      this.lastError = source['lastError']
    }
  }
  export class ProfileRulesBaseline {
    rules: string[]
    isFullProfile: boolean
    lastError?: string

    static createFrom(source: any = {}) {
      return new ProfileRulesBaseline(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.rules = source['rules']
      this.isFullProfile = source['isFullProfile']
      this.lastError = source['lastError']
    }
  }
  export class scriptResult {
    ran: boolean
    applied: boolean
    error?: string
    line?: number
    column?: number
    console?: string[]
    consoleTruncated?: boolean
    durationMs?: number

    static createFrom(source: any = {}) {
      return new scriptResult(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.ran = source['ran']
      this.applied = source['applied']
      this.error = source['error']
      this.line = source['line']
      this.column = source['column']
      this.console = source['console']
      this.consoleTruncated = source['consoleTruncated']
      this.durationMs = source['durationMs']
    }
  }
  export class ProfileScriptPreview {
    withScript: string
    withoutScript: string
    changed: boolean
    result: scriptResult

    static createFrom(source: any = {}) {
      return new ProfileScriptPreview(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.withScript = source['withScript']
      this.withoutScript = source['withoutScript']
      this.changed = source['changed']
      this.result = this.convertValues(source['result'], scriptResult)
    }

    convertValues(a: any, classs: any, asMap: boolean = false): any {
      if (!a) {
        return a
      }
      if (a.slice && a.map) {
        return (a as any[]).map((elem) => this.convertValues(elem, classs))
      } else if ('object' === typeof a) {
        if (asMap) {
          for (const key of Object.keys(a)) {
            a[key] = new classs(a[key])
          }
          return a
        }
        return new classs(a)
      }
      return a
    }
  }

  export class ProxyImport {
    settings: AppRoutingSettings
    added?: string[]
    skipped?: string[]

    static createFrom(source: any = {}) {
      return new ProxyImport(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.settings = this.convertValues(source['settings'], AppRoutingSettings)
      this.added = source['added']
      this.skipped = source['skipped']
    }

    convertValues(a: any, classs: any, asMap: boolean = false): any {
      if (!a) {
        return a
      }
      if (a.slice && a.map) {
        return (a as any[]).map((elem) => this.convertValues(elem, classs))
      } else if ('object' === typeof a) {
        if (asMap) {
          for (const key of Object.keys(a)) {
            a[key] = new classs(a[key])
          }
          return a
        }
        return new classs(a)
      }
      return a
    }
  }

  export class RouteCatalog {
    geosite: string[]
    geoip: string[]

    static createFrom(source: any = {}) {
      return new RouteCatalog(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.geosite = source['geosite']
      this.geoip = source['geoip']
    }
  }
  export class RulesOverview {
    controller: string
    reachable: boolean
    lastError?: string
    rulesBody?: string
    ruleProvidersBody?: string

    static createFrom(source: any = {}) {
      return new RulesOverview(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.controller = source['controller']
      this.reachable = source['reachable']
      this.lastError = source['lastError']
      this.rulesBody = source['rulesBody']
      this.ruleProvidersBody = source['ruleProvidersBody']
    }
  }
  export class RunningApp {
    name: string
    path: string

    static createFrom(source: any = {}) {
      return new RunningApp(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.name = source['name']
      this.path = source['path']
    }
  }
  export class RuntimeDiagEvent {
    ts: number
    category: string
    message?: string

    static createFrom(source: any = {}) {
      return new RuntimeDiagEvent(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.ts = source['ts']
      this.category = source['category']
      this.message = source['message']
    }
  }
  export class ServiceLogPeek {
    path: string
    text: string
    truncated: boolean
    lastError?: string

    static createFrom(source: any = {}) {
      return new ServiceLogPeek(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.path = source['path']
      this.text = source['text']
      this.truncated = source['truncated']
      this.lastError = source['lastError']
    }
  }
  export class ServiceRuntimeInfo {
    installed: boolean
    running: boolean
    reachable: boolean
    version?: string
    expectedVersion: string
    updateRequired: boolean
    corePinMismatch: boolean
    unreachable: boolean

    static createFrom(source: any = {}) {
      return new ServiceRuntimeInfo(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.installed = source['installed']
      this.running = source['running']
      this.reachable = source['reachable']
      this.version = source['version']
      this.expectedVersion = source['expectedVersion']
      this.updateRequired = source['updateRequired']
      this.corePinMismatch = source['corePinMismatch']
      this.unreachable = source['unreachable']
    }
  }

  export class SubscriptionDeviceIdentityPublic {
    hwid: string
    deviceOs: string
    osVersion: string
    deviceModel: string
    appVersion: string

    static createFrom(source: any = {}) {
      return new SubscriptionDeviceIdentityPublic(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.hwid = source['hwid']
      this.deviceOs = source['deviceOs']
      this.osVersion = source['osVersion']
      this.deviceModel = source['deviceModel']
      this.appVersion = source['appVersion']
    }
  }

  export class SubscriptionPeek {
    panel?: SubscriptionPanel
    url: string
    suggestedName: string
    profileTitleRaw?: string
    httpStatus?: number
    lastError?: string
    subscriptionInfo?: string
    subscriptionSupportUrl?: string
    subscriptionAnnouncement?: string
    desyncProviderMode?: string

    static createFrom(source: any = {}) {
      return new SubscriptionPeek(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.panel = this.convertValues(source['panel'], SubscriptionPanel)
      this.url = source['url']
      this.suggestedName = source['suggestedName']
      this.profileTitleRaw = source['profileTitleRaw']
      this.httpStatus = source['httpStatus']
      this.lastError = source['lastError']
      this.subscriptionInfo = source['subscriptionInfo']
      this.subscriptionSupportUrl = source['subscriptionSupportUrl']
      this.subscriptionAnnouncement = source['subscriptionAnnouncement']
      this.desyncProviderMode = source['desyncProviderMode']
    }

    convertValues(a: any, classs: any, asMap: boolean = false): any {
      if (!a) {
        return a
      }
      if (a.slice && a.map) {
        return (a as any[]).map((elem) => this.convertValues(elem, classs))
      } else if ('object' === typeof a) {
        if (asMap) {
          for (const key of Object.keys(a)) {
            a[key] = new classs(a[key])
          }
          return a
        }
        return new classs(a)
      }
      return a
    }
  }

  export class TunSetupResult {
    success: boolean
    message: string
    installAction: boolean

    static createFrom(source: any = {}) {
      return new TunSetupResult(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.success = source['success']
      this.message = source['message']
      this.installAction = source['installAction']
    }
  }

  export class UpdateState {
    channel: string
    hasUpdate: boolean
    lastCheckedAt?: number
    currentVersion?: string
    latestVersion?: string
    latestTag?: string
    releaseUrl?: string
    releaseNotes?: string
    assetName?: string
    assetDownloadUrl?: string
    lastError?: string

    static createFrom(source: any = {}) {
      return new UpdateState(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.channel = source['channel']
      this.hasUpdate = source['hasUpdate']
      this.lastCheckedAt = source['lastCheckedAt']
      this.currentVersion = source['currentVersion']
      this.latestVersion = source['latestVersion']
      this.latestTag = source['latestTag']
      this.releaseUrl = source['releaseUrl']
      this.releaseNotes = source['releaseNotes']
      this.assetName = source['assetName']
      this.assetDownloadUrl = source['assetDownloadUrl']
      this.lastError = source['lastError']
    }
  }
}

export namespace mikanapi {
  export class Balance {
    amount: number
    currency: string

    static createFrom(source: any = {}) {
      return new Balance(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.amount = source['amount']
      this.currency = source['currency']
    }
  }
  export class Device {
    id: number
    name: string
    os: string
    os_version: string
    model: string
    app: string
    shared: boolean
    // Go type: time
    created_at: any
    // Go type: time
    last_seen: any
    used?: number
    this?: boolean

    static createFrom(source: any = {}) {
      return new Device(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.id = source['id']
      this.name = source['name']
      this.os = source['os']
      this.os_version = source['os_version']
      this.model = source['model']
      this.app = source['app']
      this.shared = source['shared']
      this.created_at = this.convertValues(source['created_at'], null)
      this.last_seen = this.convertValues(source['last_seen'], null)
      this.used = source['used']
      this.this = source['this']
    }

    convertValues(a: any, classs: any, asMap: boolean = false): any {
      if (!a) {
        return a
      }
      if (a.slice && a.map) {
        return (a as any[]).map((elem) => this.convertValues(elem, classs))
      } else if ('object' === typeof a) {
        if (asMap) {
          for (const key of Object.keys(a)) {
            a[key] = new classs(a[key])
          }
          return a
        }
        return new classs(a)
      }
      return a
    }
  }
  export class Unbind {
    off?: boolean
    limit: number
    days: number
    left: number
    // Go type: time
    after?: any
    return_hours: number

    static createFrom(source: any = {}) {
      return new Unbind(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.off = source['off']
      this.limit = source['limit']
      this.days = source['days']
      this.left = source['left']
      this.after = this.convertValues(source['after'], null)
      this.return_hours = source['return_hours']
    }

    convertValues(a: any, classs: any, asMap: boolean = false): any {
      if (!a) {
        return a
      }
      if (a.slice && a.map) {
        return (a as any[]).map((elem) => this.convertValues(elem, classs))
      } else if ('object' === typeof a) {
        if (asMap) {
          for (const key of Object.keys(a)) {
            a[key] = new classs(a[key])
          }
          return a
        }
        return new classs(a)
      }
      return a
    }
  }
  export class Devices {
    binding: boolean
    limit: number
    mode: string
    list: Device[]
    unbind: Unbind

    static createFrom(source: any = {}) {
      return new Devices(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.binding = source['binding']
      this.limit = source['limit']
      this.mode = source['mode']
      this.list = this.convertValues(source['list'], Device)
      this.unbind = this.convertValues(source['unbind'], Unbind)
    }

    convertValues(a: any, classs: any, asMap: boolean = false): any {
      if (!a) {
        return a
      }
      if (a.slice && a.map) {
        return (a as any[]).map((elem) => this.convertValues(elem, classs))
      } else if ('object' === typeof a) {
        if (asMap) {
          for (const key of Object.keys(a)) {
            a[key] = new classs(a[key])
          }
          return a
        }
        return new classs(a)
      }
      return a
    }
  }
  export class PaymentAccess {
    // Go type: time
    until: any
    left: number

    static createFrom(source: any = {}) {
      return new PaymentAccess(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.until = this.convertValues(source['until'], null)
      this.left = source['left']
    }

    convertValues(a: any, classs: any, asMap: boolean = false): any {
      if (!a) {
        return a
      }
      if (a.slice && a.map) {
        return (a as any[]).map((elem) => this.convertValues(elem, classs))
      } else if ('object' === typeof a) {
        if (asMap) {
          for (const key of Object.keys(a)) {
            a[key] = new classs(a[key])
          }
          return a
        }
        return new classs(a)
      }
      return a
    }
  }
  export class Plan {
    id: number
    name: string

    static createFrom(source: any = {}) {
      return new Plan(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.id = source['id']
      this.name = source['name']
    }
  }
  export class Renew {
    via: string
    url: string

    static createFrom(source: any = {}) {
      return new Renew(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.via = source['via']
      this.url = source['url']
    }
  }
  export class Traffic {
    up: number
    down: number
    limit?: number
    extra?: number
    left: number

    static createFrom(source: any = {}) {
      return new Traffic(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.up = source['up']
      this.down = source['down']
      this.limit = source['limit']
      this.extra = source['extra']
      this.left = source['left']
    }
  }
  export class State {
    name: string
    brand: string
    support_url?: string
    state: string
    // Go type: time
    expires_at?: any
    // Go type: time
    resets_at?: any
    traffic: Traffic
    plan?: Plan
    speed_limit?: number
    devices: Devices
    balance?: Balance
    renew?: Renew
    payment_access?: PaymentAccess
    reports: boolean

    static createFrom(source: any = {}) {
      return new State(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.name = source['name']
      this.brand = source['brand']
      this.support_url = source['support_url']
      this.state = source['state']
      this.expires_at = this.convertValues(source['expires_at'], null)
      this.resets_at = this.convertValues(source['resets_at'], null)
      this.traffic = this.convertValues(source['traffic'], Traffic)
      this.plan = this.convertValues(source['plan'], Plan)
      this.speed_limit = source['speed_limit']
      this.devices = this.convertValues(source['devices'], Devices)
      this.balance = this.convertValues(source['balance'], Balance)
      this.renew = this.convertValues(source['renew'], Renew)
      this.payment_access = this.convertValues(
        source['payment_access'],
        PaymentAccess,
      )
      this.reports = source['reports']
    }

    convertValues(a: any, classs: any, asMap: boolean = false): any {
      if (!a) {
        return a
      }
      if (a.slice && a.map) {
        return (a as any[]).map((elem) => this.convertValues(elem, classs))
      } else if ('object' === typeof a) {
        if (asMap) {
          for (const key of Object.keys(a)) {
            a[key] = new classs(a[key])
          }
          return a
        }
        return new classs(a)
      }
      return a
    }
  }
}

export namespace options {
  export class SecondInstanceData {
    Args: string[]
    WorkingDirectory: string

    static createFrom(source: any = {}) {
      return new SecondInstanceData(source)
    }

    constructor(source: any = {}) {
      if ('string' === typeof source) source = JSON.parse(source)
      this.Args = source['Args']
      this.WorkingDirectory = source['WorkingDirectory']
    }
  }
}
