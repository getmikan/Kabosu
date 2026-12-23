import { motion, MotionConfig } from 'motion/react'
import {
  lazy,
  Suspense,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from 'react'
import { createPortal } from 'react-dom'
import { useTranslation } from 'react-i18next'

import './styles/m3.css'

// Same asset Wails uses from build/appicon.png (single source of truth for the window chrome).
import {
  Connect,
  Disconnect,
  EnsureTunReady,
  GetTunStatus,
  SetMode,
  SetTrafficMode,
  SetTrafficSettings,
  SetConnectionSettings,
  SetRealitySettings,
  SetTunSettings,
  ShouldResumeSession,
} from './api/core'
import { GetCorpVpnStatus } from './api/corp'
import { GetDesyncStatus } from './api/desync'
import {
  GetRuntimeDiagEvents,
  OpenPathInExplorer,
  ReadServiceLatestLog,
  ReExtractBundledResources,
  ResetSubscriptionCache,
  RestartCore,
} from './api/diagnostics'
import { main } from './api/models'
import {
  GetDesktopPrefs,
  GetLaunchOnStartupPreference,
  GetPreferredLanguage,
  GetTrayAvailability,
  OnWindowBecameVisible,
  SetAppAutoUpdateEnabled,
  SetCloseToTrayPreference,
  SetExperimentalSettings,
  SetHwidEnabled,
  SetLaunchOnStartupPreference,
  SetOnlineLookupsEnabled,
  SetTraySettings,
  SetUISettings,
  SetUiLanguage,
} from './api/prefs'
import {
  ActivateProfile,
  ConfirmInstallConfigFromLink,
  DeleteProfile,
  DeriveAgePublicKey,
  GenerateAgeKeyPair,
  GetProfilePaths,
  ImportProfileFromText,
  ImportProfileFromURLWithDesync,
  PeekSubscriptionFromURL,
  ReadProfileConfig,
  RefreshProfileSubscription,
  SetProfileAgeSecretKey,
  SetProfileAutoUpdate,
  SetProfileMergeTemplate,
  UpdateProfileInfo,
  WriteProfileConfig,
} from './api/profile'
import { RefreshProxies, SelectProxyGroup, SetProxyNode } from './api/proxy'
import { UpdateRuleProvider } from './api/rules'
import { BrowserOpenURL, EventsOn } from './api/runtime'
import {
  GetServiceInfo,
  InstallService,
  IsBootSettled,
  RefreshSlothServiceStatus,
} from './api/service'
import { GetAppState, RefreshHomeInsight } from './api/state'
import { GetSubscriptionDeviceIdentity } from './api/subscription'
import { ApplyUpdate, SetUpdateChannel } from './api/update'
import { AppChrome } from './components/AppChrome'
import { Backdrop } from './components/Backdrop'
import { DeleteProfileModal } from './components/DeleteProfileModal'
import { DesyncDialog } from './components/desync/DesyncDialog'
import { ErrorBoundary } from './components/ErrorBoundary'
import {
  ImportProfileModal,
  type ImportMode,
} from './components/ImportProfileModal'
import type { InstallConfigRequest } from './components/InstallConfigConfirmModal'
import { InstallConfigConfirmModal } from './components/InstallConfigConfirmModal'
import { MaterialSymbol } from './components/MaterialSymbol'
import { ReportProblemButton } from './components/mikan/ReportProblemButton'
import { OperatorModal } from './components/OperatorModal'
import { PageSkeleton } from './components/PageSkeleton'
import { ProfileContextMenu } from './components/ProfileContextMenu'
import { ProfileEditInfoModal } from './components/ProfileEditInfoModal'
import { ProfileFileModal } from './components/ProfileFileModal'
import { ProfileMergeModal } from './components/ProfileMergeModal'
import { ProfileProxyModal } from './components/ProfileProxyModal'
import { ProfileRulesModal } from './components/ProfileRulesModal'
import { ProfileScriptModal } from './components/ProfileScriptModal'
import { SettingsResetModal } from './components/SettingsResetModal'
import { type NavUpdate, SidebarNav } from './components/SidebarNav'
import { ToastHub } from './components/ToastHub'
import { TunSettingsModal } from './components/TunSettingsModal'
import {
  LS_ACCENT,
  LS_NAV_COLLAPSED,
  LS_SETTINGS,
  LS_SPOTLIGHT,
  LS_THEME,
} from './constants'
import { useAdvancedInfo } from './hooks/queries/useAdvancedInfo'
import { useBranding } from './hooks/queries/useBranding'
import { useConnectionsOverview } from './hooks/queries/useConnectionsOverview'
import { useDesyncServices } from './hooks/queries/useDesyncServices'
import { useDesyncStatus } from './hooks/queries/useDesyncStatus'
import { useMikanAccount } from './hooks/queries/useMikanAccount'
import { useRulesOverview } from './hooks/queries/useRulesOverview'
import { useRuntimeDiag } from './hooks/queries/useRuntimeDiag'
import { useServiceLog } from './hooks/queries/useServiceLog'
import { useUpdateState } from './hooks/queries/useUpdateState'
import { useConnectivityChecks } from './hooks/useConnectivityChecks'
import { useDesyncModal } from './hooks/useDesyncModal'
import { useDialogFocus } from './hooks/useDialogFocus'
import { useOfflineProxyGroups } from './hooks/useOfflineProxyGroups'
import { OnlineLookupsContext } from './hooks/useOnlineLookups'
import { useProxyDelay } from './hooks/useProxyDelay'
import { useRuleToggles } from './hooks/useRuleToggles'
import { useToasts } from './hooks/useToasts'
import i18n, { LS_LANG, readStoredLang } from './i18n'
import {
  DEFAULT_MERGE_TEMPLATE,
  mergeTemplateFromProfile,
} from './mergeTemplate'
import { preloadMonaco } from './monaco/load'
import { HomePage } from './pages/Home'
import { ProfilesPage } from './pages/Profiles'
import { ProxiesPage } from './pages/Proxies'
// Heavy / rarely opened screens load lazily so the initial bundle stays
// focused on Home + Proxies + Profiles (the path 90% of users follow).
const AccountPage = lazy(() =>
  import('./pages/Account').then((m) => ({ default: m.AccountPage })),
)
const AdvancedPage = lazy(() =>
  import('./pages/Advanced').then((m) => ({ default: m.AdvancedPage })),
)
const RoutesPage = lazy(() =>
  import('./pages/Routes').then((m) => ({ default: m.RoutesPage })),
)
const ConnectionsPage = lazy(() =>
  import('./pages/Connections').then((m) => ({ default: m.ConnectionsPage })),
)
const DevicesPage = lazy(() =>
  import('./pages/Devices').then((m) => ({ default: m.DevicesPage })),
)
const CorpVpnPage = lazy(() =>
  import('./pages/CorpVpn').then((m) => ({ default: m.CorpVpnPage })),
)
const LogsPage = lazy(() =>
  import('./pages/Logs').then((m) => ({ default: m.LogsPage })),
)
const RulesPage = lazy(() =>
  import('./pages/Rules').then((m) => ({ default: m.RulesPage })),
)
const SettingsPage = lazy(() =>
  import('./pages/Settings').then((m) => ({ default: m.SettingsPage })),
)
import { parseMihomoRulesJson, parseRuleProvidersJson } from './rulesTable'
import { SpotlightTour } from './SpotlightTour'
import { SPOTLIGHT_TOUR_STEP_COUNT } from './spotlightTourConfig'
import type { CompactSettings, ImportModalReason, Screen } from './types/app'
import { Button, IconButton, Segmented } from './ui/M3'
import { normalizeHex, resolveAccent } from './utils/accent'
import { activeNodeOf } from './utils/activeNode'
import { homeDesyncSummary } from './utils/desyncHomeSummary'
import { isDesyncOnlyProfile } from './utils/profileKind'
import {
  decodeUnicodeEscapes,
  extractNodeFlagIso,
  isInternalDesyncName,
} from './utils/proxyNames'
import { picksFor, sectionView, sendPicks } from './utils/sections'
import { serialJobs } from './utils/serial'
import {
  applyUiScale,
  DEFAULT_SETTINGS,
  loadCompactSettings,
} from './utils/settings'
import { friendlyErrorMessage, yamlValidationError } from './utils/yaml'

// Kabosu citrus green; seeds the Material color scheme when neither the user
// nor the panel brand picked an accent.
const DEFAULT_SEED = '#9dc843'

function App() {
  useDialogFocus()
  // Warm the editor chunk while idle so YAML editors open instantly.
  useEffect(() => {
    const id = window.setTimeout(preloadMonaco, 4000)
    return () => window.clearTimeout(id)
  }, [])
  const { t } = useTranslation()
  const shellRef = useRef<HTMLDivElement>(null)
  const [screen, setScreen] = useState<Screen>('home')
  // Server-state queries. Each one drives a single screen's view, polls itself
  // while that screen is open, and exposes a `refresh()` for manual triggers
  // (rule-providers bulk update, the "Refresh" buttons in headers).
  const {
    overview: rulesOverview,
    busy: rulesBusy,
    refresh: refreshRules,
  } = useRulesOverview(screen === 'rules')
  const {
    overview: connectionsOverview,
    busy: connectionsBusy,
    refresh: refreshConnections,
    closeAll: closeAllConnections,
    closeByIds: closeConnectionsByIds,
  } = useConnectionsOverview(screen === 'connections')
  const { log: serviceLog, refresh: refreshRuntimeLog } = useServiceLog(
    screen === 'logs',
  )
  const { events: runtimeDiagEvents } = useRuntimeDiag(screen === 'advanced')
  const {
    paths: advancedPaths,
    geo: advancedGeo,
    refresh: refreshAdvancedInfo,
  } = useAdvancedInfo(screen === 'advanced')
  const [toolsBusy, setToolsBusy] = useState<string | null>(null)
  const { toasts, push: pushToast, dismiss: dismissToast } = useToasts()
  const {
    snap: updateSnap,
    runCheck: runUpdateCheck,
    invalidate: invalidateUpdateState,
    setSnap: setUpdateSnap,
  } = useUpdateState()
  const [updateChannelBusy, setUpdateChannelBusy] = useState(false)
  const [state, setState] = useState<any>(null)
  const [service, setService] = useState<any>(null)
  const [error, setError] = useState('')
  const [linkToast, setLinkToast] = useState('')
  const [tunBanner, setTunBanner] = useState('')
  // Status line, not a permanent notice: it used to stay on screen forever with
  // no way to close it (and a stale "Service installed …" text made the app look
  // like it had a pending problem). Auto-retire it; Settings also renders a
  // dismiss button.
  useEffect(() => {
    if (!tunBanner.trim()) return
    const id = window.setTimeout(() => setTunBanner(''), 12_000)
    return () => window.clearTimeout(id)
  }, [tunBanner])
  const [profilePaths, setProfilePaths] = useState<main.ProfilePaths | null>(
    null,
  )
  const {
    busy: connectivityBusy,
    results: connectivityResults,
    check: runConnectivityCheck,
  } = useConnectivityChecks()
  const [deviceIdentity, setDeviceIdentity] =
    useState<main.SubscriptionDeviceIdentityPublic | null>(null)
  const [importName, setImportName] = useState('')
  const [importUrl, setImportUrl] = useState('')
  const [importMode, setImportMode] = useState<ImportMode>('url')
  const [importContent, setImportContent] = useState('')
  const [importModalOpen, setImportModalOpen] = useState(false)
  const [importModalReason, setImportModalReason] =
    useState<ImportModalReason>('manual')
  const [importBusy, setImportBusy] = useState(false)
  // "Connect Desync" in the import dialog: the user's choice, whether the
  // provider denies it (asked when the box is checked) and whether this build
  // can run Desync at all (no choice then).
  const [importDesync, setImportDesync] = useState(false)
  const [importDesyncDenied, setImportDesyncDenied] = useState(false)
  const [importDesyncChecking, setImportDesyncChecking] = useState(false)
  const [desyncAvailable, setDesyncAvailable] = useState(false)
  // The Desync dialog: the controls (manage) or the Desync-only onboarding.
  const desyncModal = useDesyncModal()
  const [connectionsSearch, setConnectionsSearch] = useState('')
  const [ruleProviderBusyMap, setRuleProviderBusyMap] = useState<
    Record<string, boolean>
  >({})
  const [ruleProviderErrMap, setRuleProviderErrMap] = useState<
    Record<string, string>
  >({})
  const [ruleProvidersBulkBusy, setRuleProvidersBulkBusy] = useState(false)
  const [profileMenu, setProfileMenu] = useState<{
    id: string
    name: string
    x: number
    y: number
  } | null>(null)
  const [profileMergeModal, setProfileMergeModal] = useState<{
    id: string
    name: string
  } | null>(null)
  const [mergeTemplateDraft, setMergeTemplateDraft] = useState('')
  const [mergeTemplateYamlErr, setMergeTemplateYamlErr] = useState<
    string | null
  >(null)
  const [profileFileModal, setProfileFileModal] = useState<{
    id: string
    name: string
  } | null>(null)
  const [profileFileText, setProfileFileText] = useState('')
  const [profileFileYamlErr, setProfileFileYamlErr] = useState<string | null>(
    null,
  )
  const [profileFilePath, setProfileFilePath] = useState('')
  const [profileFileLoadErr, setProfileFileLoadErr] = useState('')
  const [profileProxyModal, setProfileProxyModal] = useState<{
    id: string
    name: string
  } | null>(null)
  // Proxy / Rules edit drafts now live inside ProfileProxyModal / ProfileRulesModal.
  const [profileRulesModal, setProfileRulesModal] = useState<{
    id: string
    name: string
  } | null>(null)
  const [profileScriptModal, setProfileScriptModal] = useState<{
    id: string
    name: string
  } | null>(null)
  const [profileEditInfo, setProfileEditInfo] = useState<{
    id: string
    name: string
    url: string
  } | null>(null)
  const [profileEditName, setProfileEditName] = useState('')
  const [profileEditUrl, setProfileEditUrl] = useState('')
  const [profileEditAutoEnabled, setProfileEditAutoEnabled] = useState(true)
  const [profileEditAutoInterval, setProfileEditAutoInterval] = useState('360')
  const [profileEditAgeKey, setProfileEditAgeKey] = useState('')
  const isAnyEditorModalOpen = Boolean(
    profileMergeModal ||
      profileFileModal ||
      profileProxyModal ||
      profileRulesModal,
  )
  const [deleteProfileModal, setDeleteProfileModal] = useState<{
    id: string
    name: string
  } | null>(null)
  const [installConfigRequest, setInstallConfigRequest] =
    useState<InstallConfigRequest | null>(null)
  const [installConfigBusy, setInstallConfigBusy] = useState(false)
  const [serviceInfo, setServiceInfo] =
    useState<main.ServiceRuntimeInfo | null>(null)
  // Session-dismiss for the app-wide "update the helper service" banner. It
  // reappears next launch while the service is still outdated.
  const [serviceBannerDismissed, setServiceBannerDismissed] = useState(false)
  const [settings, setSettings] = useState<CompactSettings>(() =>
    loadCompactSettings(),
  )
  // Whether the user has set Auto-connect on startup (prefs.json); until then
  // the active subscription's X-Auto-Connect sets its default.
  const [autoConnectChosen, setAutoConnectChosen] = useState(false)
  const [settingsBusy, setSettingsBusy] = useState(false)
  const [trayAvailable, setTrayAvailable] = useState(false)
  const [showBuiltinProxyGroups, setShowBuiltinProxyGroups] = useState(false)
  const [tunPrefs, setTunPrefs] = useState<main.TunSettings>(
    () => new main.TunSettings({}),
  )
  const [trafficPrefs, setTrafficPrefs] = useState<main.TrafficSettings>(
    () => new main.TrafficSettings({}),
  )
  // Backend-owned (prefs.json), not localStorage: allow-lan changes what the
  // core binds to, so the Go side must be the source of truth.
  const [connectionPrefs, setConnectionPrefs] =
    useState<main.ConnectionSettings>(() => new main.ConnectionSettings({}))
  // Backend-owned (prefs.json): REALITY key-share mode + client version, written
  // into the core config (core patch series).
  const [realityPrefs, setRealityPrefs] = useState<main.RealitySettings>(
    () => new main.RealitySettings({}),
  )
  // HWID is enabled by default; the prefs.json field uses an optional bool so
  // a fresh install (or any pre-0.4.1 prefs file lacking `privacy`) lands on
  // `true` here. Setting this to false omits the x-hwid header on subscription
  // import / refresh — other identity headers remain.
  const [hwidEnabled, setHwidEnabled] = useState<boolean>(true)
  // Exit IP and flag lookups (ipify, ipwho.is, flagcdn); null until prefs.json
  // is loaded, and nothing is requested before the saved choice is known.
  const [onlineLookups, setOnlineLookups] = useState<boolean | null>(null)
  const [appUpdateEnabled, setAppUpdateEnabled] = useState<boolean>(true)
  // Experimental: Corporate VPN (OpenConnect) tab is opt-in, hidden by default.
  const [corpVpnEnabled, setCorpVpnEnabled] = useState<boolean>(false)
  // Live corp-VPN connection state, for the nav dot + Home indicator.
  const [corpConnected, setCorpConnected] = useState<boolean>(false)
  const [updateProgress, setUpdateProgress] = useState<{
    downloaded: number
    total: number
    pct: number
  } | null>(null)
  const [hwidSaving, setHwidSaving] = useState(false)
  // Tray icon look, backend-owned (prefs.json): '' = platform default,
  // 'colorful' | 'mono'. The native tray reads it directly; we only mirror it.
  const [trayIconStyle, setTrayIconStyle] = useState<string>('')
  const [tunDnsHijackDraft, setTunDnsHijackDraft] = useState<string>('')
  const [tunMtuDraft, setTunMtuDraft] = useState<string>('')
  const [tunDeviceDraft, setTunDeviceDraft] = useState<string>('')
  const [tunPrefsSaving, setTunPrefsSaving] = useState(false)
  const [showTunModal, setShowTunModal] = useState(false)
  const [settingsResetModal, setSettingsResetModal] = useState<
    'keep_profiles' | 'with_profiles' | null
  >(null)
  const [profileRefreshBusyId, setProfileRefreshBusyId] = useState<
    string | null
  >(null)
  const [effectiveTheme, setEffectiveTheme] = useState<'dark' | 'light'>(
    'light',
  )
  const [theme, setTheme] = useState<'dark' | 'light' | 'system'>(() => {
    const v = localStorage.getItem(LS_THEME) as
      | 'dark'
      | 'light'
      | 'system'
      | null
    if (v === 'light' || v === 'dark' || v === 'system') return v
    return 'light'
  })
  // Raw user-picked hex; per-theme contrast adjustment happens at apply time.
  const [customAccent, setCustomAccent] = useState<string | null>(() =>
    normalizeHex(localStorage.getItem(LS_ACCENT)),
  )
  const [lang, setLang] = useState<'en' | 'ru' | 'zh'>(() => readStoredLang())
  const [spotlightOpen, setSpotlightOpen] = useState(
    () => localStorage.getItem(LS_SPOTLIGHT) !== '1',
  )
  const [spotlightStep, setSpotlightStep] = useState(0)
  const [connectBusy, setConnectBusy] = useState(false)
  const [optimisticMode, setOptimisticMode] = useState<string | null>(null)
  const [optimisticTraffic, setOptimisticTraffic] = useState<string | null>(
    null,
  )
  const [navCollapsed, setNavCollapsed] = useState(
    () => localStorage.getItem(LS_NAV_COLLAPSED) !== '0',
  )
  const {
    busy: proxyDelayBusy,
    delays: proxyDelayMap,
    errors: proxyDelayErr,
    pingAll: runProxyDelayTestAll,
  } = useProxyDelay()
  const branding = useBranding()
  const brandManifest = branding?.manifest ?? null
  const brandIdentity = Boolean(
    brandManifest?.enabled &&
      (brandManifest.name ||
        brandManifest.accentColor ||
        brandManifest.logoUrl ||
        brandManifest.logoLightUrl),
  )
  const operatorAvailable =
    brandIdentity && Boolean(brandManifest?.showOperatorTab)
  const [operatorModalOpen, setOperatorModalOpen] = useState(false)
  useEffect(() => {
    if (
      (screen === 'operator' && !operatorAvailable) ||
      (screen === 'rules' && brandIdentity && brandManifest?.hideRouting)
    )
      setScreen('home')
  }, [screen, operatorAvailable, brandIdentity, brandManifest?.hideRouting])
  const [ruleSearch, setRuleSearch] = useState('')
  const [ruleTypeFilter, setRuleTypeFilter] = useState('all')
  const [rulePolicyFilter, setRulePolicyFilter] = useState('all')
  const refreshInFlightRef = useRef<Promise<void> | null>(null)
  const refreshQueuedRef = useRef(false)
  const stateEventTimerRef = useRef<number | null>(null)
  const connectBusySinceRef = useRef<number | null>(null)
  // sawConnectingRef gates the connectBusy auto-clear effect so it can only
  // fire on a *transition* into a terminal state, not on the stale
  // "disconnected" snapshot the local React state still holds in the same
  // render where the user just pressed Connect. Without this, the connect
  // button briefly flips back to "Connect" between "Connecting" and
  // "Connected" because the auto-clear's 360 ms timer fires against the
  // initial-disconnected state before the backend's "connecting" emit lands.
  const sawConnectingRef = useRef(false)
  const clearConnectBusySmooth = useCallback(() => {
    const since = connectBusySinceRef.current
    const minMs = 360
    if (since === null) {
      setConnectBusy(false)
      return
    }
    const elapsed = performance.now() - since
    if (elapsed >= minMs) {
      setConnectBusy(false)
      return
    }
    window.setTimeout(() => setConnectBusy(false), Math.max(0, minMs - elapsed))
  }, [])

  const refresh = useCallback(async () => {
    if (refreshInFlightRef.current) {
      refreshQueuedRef.current = true
      return refreshInFlightRef.current
    }
    const run = async () => {
      do {
        refreshQueuedRef.current = false
        const current = await GetAppState()
        setState(current)
        // Do not block visual state updates on Windows service polling (`sc query`).
        void GetTunStatus()
          .then(setService)
          .catch(() => {})
      } while (refreshQueuedRef.current)
    }
    const p = run().finally(() => {
      refreshInFlightRef.current = null
    })
    refreshInFlightRef.current = p
    return p
  }, [])

  useEffect(() => {
    refresh()
  }, [refresh])

  // Upstream-style: re-check service + Windows HKCU proxy when returning to the window.
  useEffect(() => {
    let timer: number | null = null
    const schedule = () => {
      if (document.visibilityState !== 'visible') return
      if (timer !== null) window.clearTimeout(timer)
      timer = window.setTimeout(() => {
        timer = null
        void (async () => {
          try {
            await OnWindowBecameVisible()
          } catch {
            /* ignore */
          }
          await refresh()
        })()
      }, 260)
    }
    document.addEventListener('visibilitychange', schedule)
    window.addEventListener('focus', schedule)
    return () => {
      document.removeEventListener('visibilitychange', schedule)
      window.removeEventListener('focus', schedule)
      if (timer !== null) window.clearTimeout(timer)
    }
  }, [refresh])

  useEffect(() => {
    setMergeTemplateYamlErr(yamlValidationError(mergeTemplateDraft, true))
  }, [mergeTemplateDraft])

  useEffect(() => {
    setProfileFileYamlErr(yamlValidationError(profileFileText, true))
  }, [profileFileText])

  // Sync the persisted autostart state with the OS-level registry on mount.
  // "Start minimized" is honoured natively by Go (StartHidden from prefs.json)
  // before the window exists — the old WindowHide() here fired after the window
  // had already flashed, and depended on localStorage having survived.
  useEffect(() => {
    void (async () => {
      try {
        const actual = await GetLaunchOnStartupPreference()
        setSetting('launchOnStartup', Boolean(actual))
      } catch {
        /* ignore: registry not available (non-Windows / permission denied) */
      }
      try {
        const prefs = await GetDesktopPrefs()
        // Startup / window toggles are backend-owned (prefs.json). A build that
        // never wrote the section reports every field null: migrate the
        // localStorage values once, after which prefs.json is the only source
        // and localStorage is just a stale cache.
        const ui = (prefs as any)?.ui
        const uiIsSet =
          ui &&
          (ui.startMinimized != null ||
            ui.autoConnectOnStartup != null ||
            ui.closeToTray != null)
        if (uiIsSet) {
          applyUiPrefs(ui)
        } else {
          try {
            const migrated = await SetUISettings(
              new main.UISettings({
                startMinimized: settings.startMinimized,
                autoConnectOnStartup: settings.autoConnectOnStartup,
                closeToTray: settings.closeToTray,
              }),
            )
            applyUiPrefs((migrated as any)?.ui)
          } catch {
            /* keep the localStorage values for this session; retried next launch */
          }
        }
        const nextTun = new main.TunSettings(prefs?.tun ?? {})
        const nextTraffic = new main.TrafficSettings(prefs?.traffic ?? {})
        setTunPrefs(nextTun)
        setTrafficPrefs(nextTraffic)
        setConnectionPrefs(new main.ConnectionSettings(prefs?.connection ?? {}))
        setRealityPrefs(new main.RealitySettings(prefs?.reality ?? {}))
        setTunDnsHijackDraft((nextTun.dnsHijack ?? []).join(', '))
        setTunMtuDraft(nextTun.mtu ? String(nextTun.mtu) : '')
        setTunDeviceDraft(nextTun.device ?? '')
        // Privacy.hwidEnabled is *bool on the Go side: undefined/null on the
        // wire means "default → on". Only an explicit `false` should flip the
        // toggle off.
        const rawHwid = prefs?.privacy?.hwidEnabled
        setHwidEnabled(rawHwid === false ? false : true)
        // *bool as well: undefined/null → default on.
        setOnlineLookups(prefs?.privacy?.onlineLookupsEnabled !== false)
        setTrayIconStyle(String((prefs as any)?.tray?.iconStyle ?? ''))
        // AppUpdate.autoCheckEnabled is *bool too: undefined/null → default on.
        const rawAppUpd = (prefs as any)?.appUpdate?.autoCheckEnabled
        setAppUpdateEnabled(rawAppUpd === false ? false : true)
        // Experimental.corpVpnEnabled is opt-in: only an explicit true shows it.
        const rawCorp = (prefs as any)?.experimental?.corpVpnEnabled
        const corpOn = rawCorp === true
        setCorpVpnEnabled(corpOn)
        // If it was disabled while the tab was open, fall back to Home so the
        // user isn't stranded on a now-hidden screen.
        if (!corpOn) setScreen((s) => (s === 'corp' ? 'home' : s))
      } catch {
        /* ignore: prefs API unavailable */
      }
    })()
  }, [])

  // Poll corp-VPN status (only when the feature is on) to drive the nav dot and
  // the Home indicator. Cheap: one call every few seconds, and nothing at all
  // for the 95% of users who never enable it.
  useEffect(() => {
    if (!corpVpnEnabled) {
      setCorpConnected(false)
      return
    }
    let alive = true
    const tick = () => {
      GetCorpVpnStatus()
        .then((s) => {
          if (alive) setCorpConnected(!!s?.connected)
        })
        .catch(() => {})
    }
    tick()
    const id = window.setInterval(tick, 5000)
    return () => {
      alive = false
      window.clearInterval(id)
    }
  }, [corpVpnEnabled])

  useEffect(() => {
    const off = EventsOn('app:state', () => {
      if (isAnyEditorModalOpen) return
      if (stateEventTimerRef.current !== null) return
      stateEventTimerRef.current = window.setTimeout(() => {
        stateEventTimerRef.current = null
        void refresh()
      }, 120)
    })
    return () => {
      off()
      if (stateEventTimerRef.current !== null) {
        window.clearTimeout(stateEventTimerRef.current)
        stateEventTimerRef.current = null
      }
    }
  }, [refresh, isAnyEditorModalOpen])

  useEffect(() => {
    const off = EventsOn('app:update', () => {
      invalidateUpdateState()
    })
    return () => off()
  }, [invalidateUpdateState])

  useEffect(() => {
    const off = EventsOn('app:update:progress', (payload: unknown) => {
      const p = payload as
        | { downloaded?: number; total?: number; pct?: number }
        | undefined
      if (!p) return
      setUpdateProgress({
        downloaded: Number(p.downloaded ?? 0),
        total: Number(p.total ?? 0),
        pct: Number(p.pct ?? -1),
      })
    })
    return () => off()
  }, [])

  useEffect(() => {
    if (!spotlightOpen) return
    setScreen('home')
  }, [spotlightOpen])

  useEffect(() => {
    const off = EventsOn('app:navigate', (payload: unknown) => {
      const p = payload as { screen?: string } | undefined
      const id = String(p?.screen ?? '').trim() as Screen
      const allowed: Screen[] = [
        'home',
        'proxies',
        'profiles',
        'rules',
        'advanced',
        'settings',
      ]
      if (!allowed.includes(id)) return
      setScreen(id)
      void refresh()
    })
    return () => off()
  }, [refresh])

  // A deep link never imports silently: the backend asks first (audit SEC1).
  useEffect(() => {
    const off = EventsOn('app:install-config-request', (payload: unknown) => {
      const p = payload as { name?: string; url?: string; host?: string }
      if (!p?.url) return
      setInstallConfigRequest({
        name: String(p.name ?? ''),
        url: String(p.url),
        host: String(p.host ?? p.url),
      })
    })
    return () => off()
  }, [])

  const confirmInstallConfig = useCallback(
    async (req: InstallConfigRequest) => {
      setInstallConfigBusy(true)
      try {
        await ConfirmInstallConfigFromLink(req.name, req.url)
      } catch (e) {
        pushToast({
          kind: 'error',
          message: friendlyErrorMessage(String(e)),
          durationMs: 0,
        })
      } finally {
        setInstallConfigBusy(false)
        setInstallConfigRequest(null)
      }
    },
    [pushToast],
  )

  // The operator moved a subscription (X-Subscription-Url or its spare
  // address): the profile now uses the new address. Only the host is shown.
  useEffect(() => {
    const off = EventsOn('subscription:moved', (payload: unknown) => {
      const p = payload as { name?: string; host?: string }
      if (!p?.host) return
      pushToast({
        kind: 'info',
        message: t('ui.toasts.subscriptionMoved', {
          name: String(p.name ?? ''),
          host: String(p.host),
        }),
      })
    })
    return () => off()
  }, [pushToast])

  useEffect(() => {
    const off = EventsOn('app:install-config', (payload: unknown) => {
      void refresh()
      setScreen('home')
      const p = payload as {
        success?: boolean
        message?: string
        profileName?: string
      }
      if (p?.success) {
        setError('')
        const n = p.profileName
          ? t('ui.toasts.profileAddedFromLink', { name: p.profileName })
          : t('ui.toasts.subAddedFromLink')
        pushToast({ kind: 'success', message: n })
      } else {
        pushToast({
          kind: 'error',
          message: String(p?.message ?? t('ui.toasts.subAddFromLinkFailed')),
          durationMs: 0,
        })
      }
    })
    return () => off()
  }, [refresh, pushToast])

  // Background event surfacing: when Mihomo dies and the auto-restart loop
  // walks its backoffs, the user sees "reconnecting" toasts and a clear
  // "recovered" message when it succeeds. Without this they'd have to spot
  // the status flicker on the Home screen mid-recovery.
  // A user proxy that fails its check blocks its routes (they have no
  // fallback): say so once when it goes down and once when it is back. A proxy
  // no route uses blocks nothing, so it only shows on the Routes screen.
  const downProxiesRef = useRef<Map<string, string>>(new Map())
  useEffect(() => {
    const prev = downProxiesRef.current
    const next = new Map<string, string>()
    for (const d of (state?.appRouting?.down ??
      []) as main.AppRoutingProxyDown[]) {
      if (!d.routes?.length) continue
      next.set(d.id, d.name)
      if (!prev.has(d.id)) {
        pushToast({
          kind: 'error',
          message: t('ui.toasts.routeProxyDown', {
            name: d.name,
            routes: d.routes.join(', '),
          }),
        })
      }
    }
    for (const [id, name] of prev) {
      if (!next.has(id))
        pushToast({
          kind: 'success',
          message: t('ui.toasts.routeProxyBack', { name }),
        })
    }
    downProxiesRef.current = next
  }, [state?.appRouting?.down, pushToast, t])

  const prevConnStatusRef = useRef<string>('')
  useEffect(() => {
    const cur = String(state?.connection?.status ?? '')
    const prev = prevConnStatusRef.current
    if (cur === prev) return
    prevConnStatusRef.current = cur
    if (cur === 'reconnecting') {
      const detail = String(state?.connection?.lastError ?? '').trim()
      pushToast({
        kind: 'warn',
        message: detail || t('ui.toasts.coreRestarting'),
      })
    } else if (prev === 'reconnecting' && cur === 'connected') {
      pushToast({ kind: 'success', message: t('ui.toasts.connRecovered') })
    } else if (prev === 'reconnecting' && cur === 'error') {
      pushToast({
        kind: 'error',
        message:
          String(state?.connection?.lastError ?? '') ||
          t('ui.toasts.coreNoRecover'),
        actionLabel: t('ui.toasts.retry'),
        onAction: () => {
          void run(() => Connect())
        },
        durationMs: 0,
      })
    } else if (prev === 'connecting' && cur === 'error') {
      // Async connect job failed (most common cause: invalid profile YAML
      // after subscription refresh). Surface a toast so the user sees the
      // issue even if they switched screens after kicking off Connect.
      pushToast({
        kind: 'error',
        message:
          String(state?.connection?.lastError ?? '') ||
          t('ui.toasts.connectFailed'),
        actionLabel: t('ui.toasts.logs'),
        onAction: () => setScreen('advanced'),
        durationMs: 0,
      })
    }
  }, [state?.connection?.status, state?.connection?.lastError, pushToast])

  // The service turned off IP forwarding on the adapter the core's traffic
  // leaves through (connection sharing made TUN loop into itself): say so
  // once per finding, and loudly when it could not keep it off.
  const egressGuardSeenRef = useRef(new Set<string>())
  useEffect(() => {
    const guard = state?.egressGuard
    const seen = egressGuardSeenRef.current
    for (const what of guard?.turnedOff ?? []) {
      if (seen.has(what)) continue
      seen.add(what)
      pushToast({
        kind: 'warn',
        message: t('ui.toasts.forwardingGuardTurnedOff', { what }),
      })
    }
    for (const what of guard?.gaveUp ?? []) {
      const key = `gaveUp:${what}`
      if (seen.has(key)) continue
      seen.add(key)
      pushToast({
        kind: 'error',
        message: t('ui.toasts.forwardingGuardGaveUp', { what }),
        durationMs: 0,
      })
    }
  }, [state?.egressGuard, pushToast, t])

  useEffect(() => {
    if (!connectBusy) return
    const st = state?.connection?.status
    if (st === 'connecting') {
      sawConnectingRef.current = true
      return
    }
    // Auto-clear only AFTER we have witnessed a 'connecting' tick — otherwise
    // the stale 'disconnected' snapshot present in this render cycle (the
    // user just pressed Connect; the backend's `connecting` emit has not yet
    // round-tripped) would immediately trip clearConnectBusySmooth and make
    // the button flicker through "Connect" between "Connecting" and
    // "Connected". 'connected' is allowed through without that gate because
    // an already-connected core (idempotent re-press) is a legitimate
    // terminal state to clear on.
    if (st === 'connected') {
      sawConnectingRef.current = false
      clearConnectBusySmooth()
      return
    }
    if (!sawConnectingRef.current) return
    if (st === 'error' || st === 'disconnected' || st === 'reconnecting') {
      sawConnectingRef.current = false
      clearConnectBusySmooth()
    }
  }, [state?.connection?.status, connectBusy, clearConnectBusySmooth])

  // Safety net: if Connect drags on, poll state explicitly every 2s instead
  // of waiting for the app:state event to fire. We have seen sessions where
  // the IPC service path stalls between "ipc start finished" and the actual
  // status transition; without this poll the user is stuck on "Connecting"
  // forever even though mihomo is fully up and routing traffic.
  useEffect(() => {
    if (!connectBusy) return
    const id = window.setInterval(() => {
      void refresh()
    }, 2_000)
    // Final guardrail: force-clear after 90s no matter what so the user can
    // try again rather than restart the app.
    const giveUp = window.setTimeout(() => {
      pushToast({
        kind: 'warn',
        message: t('ui.toasts.connectTooLong'),
        durationMs: 8_000,
      })
      setConnectBusy(false)
    }, 90_000)
    return () => {
      window.clearInterval(id)
      window.clearTimeout(giveUp)
    }
  }, [connectBusy, refresh, pushToast])

  useEffect(() => {
    if (state?.connection?.status !== 'connected') {
      setOptimisticMode(null)
      setOptimisticTraffic(null)
      return
    }
    // Prevent stale fatal messages from previous failed attempts lingering after recovery.
    setError('')
  }, [state?.connection?.status])

  // Warmup nudge: only fire while /proxies is still returning an empty
  // group list right after Connect. An empty activeGroup is a VALID
  // steady state now — we removed the auto-picker, so on first-ever
  // connects the Proxies screen legitimately shows "—" until the user
  // clicks a group. Polling on empty activeGroup there would spin
  // refresh() for 8.4s every connect and was the main driver of the
  // "подлагивает, по 5 реконнектов" behaviour reported in the logs.
  useEffect(() => {
    if (isAnyEditorModalOpen) return
    if (state?.connection?.status !== 'connected') return
    const hasGroups = (state?.proxy?.groups?.length ?? 0) > 0
    if (hasGroups) return
    let i = 0
    const id = setInterval(() => {
      i++
      void refresh()
      if (i >= 24) clearInterval(id)
    }, 350)
    return () => clearInterval(id)
  }, [
    isAnyEditorModalOpen,
    state?.connection?.status,
    state?.proxy?.groups?.length,
    refresh,
  ])

  useEffect(() => {
    localStorage.setItem(LS_NAV_COLLAPSED, navCollapsed ? '1' : '0')
  }, [navCollapsed])

  useEffect(() => {
    if (isAnyEditorModalOpen) return
    if (screen !== 'proxies') return
    if (state?.connection?.status !== 'connected') return
    let cancelled = false
    void (async () => {
      setError('')
      try {
        const next = await RefreshProxies()
        if (!cancelled && next) {
          setState(next as main.AppState)
        }
      } catch (e: any) {
        if (!cancelled) setError(String(e))
      }
    })()
    return () => {
      cancelled = true
    }
  }, [screen, state?.connection?.status, isAnyEditorModalOpen])

  // Same as Proxies: Home reads proxy state — refresh when opening Home while connected
  // so Active group / node match the core without visiting Proxies first.
  useEffect(() => {
    if (isAnyEditorModalOpen) return
    if (screen !== 'home') return
    if (state?.connection?.status !== 'connected') return
    let cancelled = false
    void (async () => {
      try {
        const next = await RefreshProxies()
        if (!cancelled && next) {
          setState(next as main.AppState)
        }
      } catch {
        /* non-fatal */
      }
    })()
    return () => {
      cancelled = true
    }
  }, [screen, state?.connection?.status, isAnyEditorModalOpen])

  useEffect(() => {
    if (isAnyEditorModalOpen) return
    if (screen !== 'home') return
    if (state?.connection?.status !== 'connected') return
    let cancelled = false
    void (async () => {
      try {
        const next = await RefreshHomeInsight()
        if (!cancelled && next) {
          setState(next as main.AppState)
        }
      } catch {
        /* non-fatal */
      }
    })()
    const id = setInterval(() => {
      void (async () => {
        try {
          const next = await RefreshHomeInsight()
          if (!cancelled && next) {
            setState(next as main.AppState)
          }
        } catch {
          /* */
        }
      })()
    }, 45000)
    return () => {
      cancelled = true
      clearInterval(id)
    }
  }, [
    screen,
    state?.connection?.status,
    state?.mode?.current,
    isAnyEditorModalOpen,
  ])

  useEffect(() => {
    if (screen !== 'settings') return
    invalidateUpdateState()
  }, [screen, invalidateUpdateState])

  useEffect(() => {
    localStorage.setItem(LS_THEME, theme)
    if (customAccent) localStorage.setItem(LS_ACCENT, customAccent)
    else localStorage.removeItem(LS_ACCENT)
    const apply = () => {
      if (theme === 'system') {
        const dark = window.matchMedia('(prefers-color-scheme: dark)').matches
        setEffectiveTheme(dark ? 'dark' : 'light')
      } else {
        setEffectiveTheme(theme)
      }
    }
    apply()
    if (theme !== 'system') return
    const mq = window.matchMedia('(prefers-color-scheme: dark)')
    mq.addEventListener('change', apply)
    return () => mq.removeEventListener('change', apply)
  }, [theme, customAccent])
  // <m3e-theme> derives every color role from this seed; the brand accent
  // (panel-provided) sits below the user's own pick.
  const themeSeed =
    resolveAccent({
      userHex: customAccent,
      brandHex: brandManifest?.accentColor,
    }) ?? DEFAULT_SEED

  useEffect(() => {
    let cancelled = false
    void (async () => {
      try {
        const hasStored = Boolean(localStorage.getItem(LS_LANG))
        if (hasStored) return
        const preferred = await GetPreferredLanguage()
        if (cancelled) return
        if (preferred === 'ru' || preferred === 'zh' || preferred === 'en') {
          setLang(preferred)
        }
      } catch {
        // ignore and keep system detector fallback
      }
    })()
    return () => {
      cancelled = true
    }
  }, [])

  useEffect(() => {
    localStorage.setItem(LS_LANG, lang)
    void i18n.changeLanguage(lang)
    // Push the language to the backend so the native tray menu (built from
    // Go before the webview attaches) can localize its labels. Fire-and-
    // forget — the tray rebuilds the popup on every right-click anyway.
    void SetUiLanguage(lang).catch(() => {})
  }, [lang])

  useEffect(() => {
    localStorage.setItem(LS_SETTINGS, JSON.stringify(settings))
  }, [settings])

  useEffect(() => {
    applyUiScale(settings.uiScale)
  }, [settings.uiScale])

  useEffect(() => {
    let cancelled = false
    let ticks = 0
    const refreshTray = async () => {
      try {
        const ok = await GetTrayAvailability()
        if (!cancelled) setTrayAvailable(Boolean(ok))
      } catch {
        if (!cancelled) setTrayAvailable(false)
      }
    }
    void (async () => {
      await refreshTray()
    })()
    const id = window.setInterval(() => {
      ticks += 1
      void refreshTray()
      if (ticks >= 20) window.clearInterval(id)
    }, 500)
    return () => {
      cancelled = true
      window.clearInterval(id)
    }
  }, [])

  useEffect(() => {
    void SetCloseToTrayPreference(
      Boolean(settings.closeToTray && trayAvailable),
    )
  }, [settings.closeToTray, trayAvailable])

  useEffect(() => {
    if (!profileMenu) return
    const close = (e: MouseEvent) => {
      const el = e.target as HTMLElement | null
      if (el?.closest?.('.ctxMenu')) return
      setProfileMenu(null)
    }
    document.addEventListener('mousedown', close)
    return () => document.removeEventListener('mousedown', close)
  }, [profileMenu])

  useEffect(() => {
    if (!profileMergeModal) return
    const raw = mergeTemplateFromProfile(
      state?.profile?.profiles,
      profileMergeModal.id,
    )
    setMergeTemplateDraft(raw.trim() ? raw : DEFAULT_MERGE_TEMPLATE)
    // Intentionally only when opening the modal — avoid overwriting edits on refresh.
  }, [profileMergeModal])

  useEffect(() => {
    if (!profileEditInfo) return
    setProfileEditName(profileEditInfo.name)
    setProfileEditUrl(profileEditInfo.url)
    setProfileEditAgeKey(
      String(
        state?.profile?.profiles?.find((x: any) => x.id === profileEditInfo.id)
          ?.ageSecretKey ?? '',
      ),
    )
    const p = state?.profile?.profiles?.find(
      (x: any) => x.id === profileEditInfo.id,
    )
    const interval = Number(p?.autoUpdateIntervalMinutes ?? 360)
    setProfileEditAutoEnabled(p?.autoUpdateEnabled === false ? false : true)
    setProfileEditAutoInterval(
      String(Number.isFinite(interval) && interval > 0 ? interval : 360),
    )
  }, [profileEditInfo])

  useEffect(() => {
    if (!profileFileModal) return
    let cancelled = false
    void (async () => {
      setProfileFileLoadErr('')
      setProfileFilePath('')
      setProfileFileText('')
      try {
        const peek = await ReadProfileConfig(profileFileModal.id)
        if (cancelled) return
        setProfileFilePath(peek.path ?? '')
        if (peek.lastError) {
          setProfileFileLoadErr(peek.lastError)
          setProfileFileText(
            `# config.yaml not found yet (${peek.lastError}).\n# Connect once to generate, then open again — or paste a full profile below.\n`,
          )
        } else {
          setProfileFileText(peek.body ?? '')
        }
      } catch (e: any) {
        if (cancelled) return
        setProfileFileLoadErr(String(e))
        setProfileFileText(
          '# Could not load current config.yaml. Paste YAML below to overwrite.\n',
        )
      }
    })()
    return () => {
      cancelled = true
    }
  }, [profileFileModal])

  const run = async (action: () => Promise<any>) => {
    setError('')
    try {
      await action()
    } catch (e: any) {
      setError(String(e))
    }
    await refresh()
  }

  const setSetting = <K extends keyof CompactSettings>(
    key: K,
    value: CompactSettings[K],
  ) => {
    setSettings((prev) => ({ ...prev, [key]: value }))
  }

  // Mirror the backend-owned startup/window toggles into `settings` so every
  // consumer (auto-connect effect, close-to-tray push, Settings page) keeps
  // reading one object. Go normalizes nulls to defaults on write, so a
  // missing field here only happens before migration.
  const applyUiPrefs = (ui: any) => {
    if (!ui) return
    setSettings((prev) => ({
      ...prev,
      startMinimized: ui.startMinimized === true,
      autoConnectOnStartup: ui.autoConnectOnStartup === true,
      closeToTray: ui.closeToTray !== false,
    }))
    setAutoConnectChosen(
      ui.autoConnectChosen === true || ui.autoConnectOnStartup === true,
    )
  }

  // Toggle one of the backend-owned startup/window prefs: optimistic flip,
  // then the backend's echo is authoritative; rolled back with a toast on
  // error. The write is atomic on the Go side, which is the whole point —
  // localStorage could silently lose these on an abrupt shutdown.
  const setUiPref = (
    key: 'startMinimized' | 'autoConnectOnStartup' | 'closeToTray',
    value: boolean,
  ) => {
    const prevValue = settings[key]
    const prevChosen = autoConnectChosen
    // Flipping Auto-connect makes it the user's choice, over the provider's.
    const chosen = prevChosen || key === 'autoConnectOnStartup'
    setSetting(key, value)
    setAutoConnectChosen(chosen)
    const next = {
      startMinimized: settings.startMinimized,
      autoConnectOnStartup: settings.autoConnectOnStartup,
      closeToTray: settings.closeToTray,
      autoConnectChosen: chosen,
      [key]: value,
    }
    void SetUISettings(new main.UISettings(next))
      .then((prefs) => applyUiPrefs((prefs as any)?.ui))
      .catch((e) => {
        setSetting(key, prevValue)
        setAutoConnectChosen(prevChosen)
        pushToast({ kind: 'error', message: String(e) })
      })
  }

  const commitTunPrefs = async (
    patch: Partial<main.TunSettings>,
    drafts?: {
      dnsHijack?: string
      mtu?: string
      device?: string
    },
  ) => {
    if (tunPrefsSaving) return
    setTunPrefsSaving(true)
    try {
      const dnsHijackRaw = drafts?.dnsHijack ?? tunDnsHijackDraft
      const dnsHijack = dnsHijackRaw
        .split(/[,\n;\r]+/)
        .map((s) => s.trim())
        .filter(Boolean)
      const mtuRaw = drafts?.mtu ?? tunMtuDraft
      const mtu = mtuRaw.trim() === '' ? 0 : Math.max(0, Number(mtuRaw) || 0)
      const device = (drafts?.device ?? tunDeviceDraft).trim()
      const next: main.TunSettings = new main.TunSettings({
        ...tunPrefs,
        ...patch,
        dnsHijack: dnsHijack.length > 0 ? dnsHijack : undefined,
        mtu: mtu > 0 ? mtu : undefined,
        device: device !== '' ? device : undefined,
      })
      const updated = await SetTunSettings(next)
      const updatedTun = new main.TunSettings(updated?.tun ?? {})
      setTunPrefs(updatedTun)
      setTunDnsHijackDraft((updatedTun.dnsHijack ?? []).join(', '))
      setTunMtuDraft(updatedTun.mtu ? String(updatedTun.mtu) : '')
      setTunDeviceDraft(updatedTun.device ?? '')
    } catch (e: any) {
      setError(String(e))
    } finally {
      setTunPrefsSaving(false)
    }
  }

  const commitConnectionPrefs = async (
    patch: Partial<main.ConnectionSettings>,
  ) => {
    if (tunPrefsSaving) return
    setTunPrefsSaving(true)
    try {
      const next: main.ConnectionSettings = new main.ConnectionSettings({
        ...connectionPrefs,
        ...patch,
      })
      const updated = await SetConnectionSettings(next)
      setConnectionPrefs(new main.ConnectionSettings(updated?.connection ?? {}))
    } catch (e: any) {
      setError(String(e))
    } finally {
      setTunPrefsSaving(false)
    }
  }

  // Invalid input is rejected by Go (the card validates first); on error the
  // card resyncs to the last saved value.
  const commitRealityPrefs = async (patch: Partial<main.RealitySettings>) => {
    try {
      const updated = await SetRealitySettings(
        new main.RealitySettings({ ...realityPrefs, ...patch }),
      )
      setRealityPrefs(new main.RealitySettings(updated?.reality ?? {}))
    } catch (e: any) {
      pushToast({ kind: 'error', message: String(e) })
    }
  }

  const commitTrafficPrefs = async (patch: Partial<main.TrafficSettings>) => {
    if (tunPrefsSaving) return
    setTunPrefsSaving(true)
    try {
      const next: main.TrafficSettings = new main.TrafficSettings({
        ...trafficPrefs,
        ...patch,
      })
      const updated = await SetTrafficSettings(next)
      setTrafficPrefs(new main.TrafficSettings(updated?.traffic ?? {}))
    } catch (e: any) {
      setError(String(e))
    } finally {
      setTunPrefsSaving(false)
    }
  }

  // Tun stack / sniffer summary value still consumed by SettingsPage card.
  const tunStackValue: string =
    state?.profile?.profiles?.find(
      (p: any) => p.id === state?.profile?.activeProfileId,
    )?.panel?.networkStack ||
    tunPrefs.stack ||
    ''

  const refreshAllSubscriptions = async () => {
    if (settingsBusy) return
    const profiles = state?.profile?.profiles ?? []
    const subs = profiles.filter((p: any) => String(p?.url ?? '').trim())
    if (subs.length === 0) {
      setTunBanner(t('ui.toasts.noSubsToRefresh'))
      return
    }
    setSettingsBusy(true)
    setError('')
    try {
      for (const p of subs) {
        await RefreshProfileSubscription(String(p.id))
      }
      setTunBanner(t('ui.toasts.refreshedSubs', { count: subs.length }))
    } catch (e: any) {
      setError(String(e))
    } finally {
      setSettingsBusy(false)
      await refresh()
    }
  }

  const applyDefaultAutoUpdateToProfiles = async () => {
    if (settingsBusy) return
    const profiles = state?.profile?.profiles ?? []
    if (profiles.length === 0) {
      setTunBanner(t('ui.toasts.noProfilesYet'))
      return
    }
    const interval = Math.max(
      5,
      Number(settings.defaultAutoUpdateMinutes) || 360,
    )
    setSettingsBusy(true)
    setError('')
    try {
      for (const p of profiles) {
        await SetProfileAutoUpdate(
          String(p.id),
          Boolean(p?.autoUpdateEnabled ?? true),
          interval,
        )
      }
      setTunBanner(
        `Applied ${interval} min auto-update interval to all profiles.`,
      )
    } catch (e: any) {
      setError(String(e))
    } finally {
      setSettingsBusy(false)
      await refresh()
    }
  }

  const exportDiagnosticsBundle = async () => {
    if (settingsBusy) return
    setSettingsBusy(true)
    setError('')
    try {
      const log = await ReadServiceLatestLog(180000)
      const runtimeEvents = await GetRuntimeDiagEvents()
      const payload = {
        exportedAt: new Date().toISOString(),
        appVersion:
          (import.meta.env.VITE_APP_VERSION as string | undefined) ?? 'dev',
        coreVersion: String(state?.core?.version ?? ''),
        update: updateSnap,
        settings,
        appState: state,
        serviceLog: log,
        runtimeEvents,
      }
      const blob = new Blob([JSON.stringify(payload, null, 2)], {
        type: 'application/json',
      })
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      const stamp = new Date().toISOString().replaceAll(':', '-')
      a.href = url
      a.download = `kabosu-diagnostics-${stamp}.json`
      a.click()
      URL.revokeObjectURL(url)
      setTunBanner(t('ui.toasts.diagExported'))
    } catch (e: any) {
      setError(String(e))
    } finally {
      setSettingsBusy(false)
    }
  }

  const clearTempUiState = () => {
    localStorage.removeItem(LS_SPOTLIGHT)
    setSpotlightStep(0)
    setSpotlightOpen(true)
    setScreen('home')
    setTunBanner(t('ui.toasts.uiCacheCleared'))
  }

  const resetAppSettings = async (withProfiles: boolean) => {
    if (settingsBusy) return
    setSettingsResetModal(null)
    setSettingsBusy(true)
    setError('')
    try {
      setTheme('system')
      setCustomAccent(null)
      setLang('en')
      setSettings(DEFAULT_SETTINGS)
      setAutoConnectChosen(false)
      // Backend-owned toggles reset too, otherwise the next launch would
      // restore them from prefs.json over the defaults shown here.
      try {
        await SetUISettings(
          new main.UISettings({
            startMinimized: DEFAULT_SETTINGS.startMinimized,
            autoConnectOnStartup: DEFAULT_SETTINGS.autoConnectOnStartup,
            closeToTray: DEFAULT_SETTINGS.closeToTray,
          }),
        )
      } catch {
        /* non-fatal: the localStorage reset below still applies */
      }
      localStorage.removeItem(LS_THEME)
      localStorage.removeItem(LS_ACCENT)
      localStorage.removeItem(LS_LANG)
      localStorage.removeItem(LS_SETTINGS)
      localStorage.removeItem(LS_NAV_COLLAPSED)
      localStorage.removeItem(LS_SPOTLIGHT)
      if (withProfiles) {
        const profiles = state?.profile?.profiles ?? []
        for (const p of profiles) {
          await DeleteProfile(String(p.id))
        }
      }
      setTunBanner(
        withProfiles ? t('ui.toasts.resetRemoved') : t('ui.toasts.resetKept'),
      )
    } catch (e: any) {
      setError(String(e))
    } finally {
      setSettingsBusy(false)
      await refresh()
    }
  }

  const hasAnyProfile = useMemo(
    () => (state?.profile?.profiles?.length ?? 0) > 0,
    [state],
  )

  const hasActiveProfile = useMemo(
    () => Boolean(state?.profile?.activeProfileId),
    [state],
  )

  const activeProfile = useMemo(() => {
    const id = state?.profile?.activeProfileId
    return state?.profile?.profiles?.find((p: any) => p.id === id)
  }, [state])

  // X-Auto-Connect of the active subscription (boot, open, both or none) sets
  // the default of Auto-connect on startup until the user flips the switch.
  // Kabosu has one switch for starting with the system and opening by hand,
  // so any of them turns it on.
  const providerAutoConnect = String(activeProfile?.panel?.autoConnect ?? '')
  const autoConnectFromProvider =
    !autoConnectChosen && providerAutoConnect !== ''
  const autoConnectOnStartup = autoConnectFromProvider
    ? providerAutoConnect !== 'none'
    : settings.autoConnectOnStartup === true

  // The Account screen of a mikan panel's subscription (mikan #303): its item
  // shows only while the panel answers the app endpoints. The revision moves
  // when the subscription was fetched again, so a profile that became (or
  // stopped being) a mikan panel's is asked again.
  const mikanProfileId =
    activeProfile?.type === 'subscription' ? activeProfile?.id : undefined
  const mikanRevision = `${activeProfile?.lastUpdated ?? 0}:${activeProfile?.panel?.mikan ? 1 : 0}`
  const mikanAccount = useMikanAccount(mikanProfileId, mikanRevision)
  const accountAvailable = Boolean(
    mikanAccount.account?.mikan && mikanAccount.account?.available,
  )
  useEffect(() => {
    if (screen === 'account' && !accountAvailable && !mikanAccount.busy)
      setScreen('home')
  }, [screen, accountAvailable, mikanAccount.busy])

  const displayMode = optimisticMode ?? String(state?.mode?.current ?? 'rule')
  const displayTraffic = optimisticTraffic ?? String(state?.traffic ?? 'proxy')

  // A Desync-only profile: no subscription and no servers, Rule mode only.
  const activeDesyncOnly = isDesyncOnlyProfile(activeProfile)
  // Desync for Home: the same shared poll as the Desync dialog, active only
  // while Home is shown (the Settings card and the dialog keep it alive
  // themselves). Settings are per profile: another active profile, others.
  const desyncContext = {
    connected: state?.connection?.status === 'connected',
    mode: String(state?.mode?.current ?? ''),
    traffic: String(state?.traffic ?? ''),
  }
  const { snapshot: desyncSnapshot } = useDesyncStatus({
    ...desyncContext,
    enabled: screen === 'home',
    profileId: String(state?.profile?.activeProfileId ?? ''),
  })
  const desyncServices = useDesyncServices()
  const desyncSummary = homeDesyncSummary(
    t,
    desyncSnapshot,
    desyncServices,
    desyncContext,
  )

  const connectionLabel = useMemo(() => {
    const s = state?.connection?.status
    const health = String(state?.connection?.health ?? '').trim()
    if (connectBusy || s === 'connecting') return t('ui.home.connecting')
    if (s === 'connected') {
      // Only "broken" is shown as a problem; warming/degraded are still connected for users.
      if (health === 'broken') return t('ui.home.brokenConnection')
      return t('ui.home.protected')
    }
    if (s === 'disconnecting') return t('ui.home.disconnecting')
    if (s === 'error') return t('ui.home.problem')
    return t('ui.home.notConnected')
  }, [state, connectBusy, t])

  const connectVisual = useMemo(() => {
    if (connectBusy) return 'connecting'
    const s = state?.connection?.status
    const health = String(state?.connection?.health ?? '').trim()
    if (s === 'error') return 'error'
    if (s === 'connected') {
      if (health === 'broken') return 'broken'
      return 'connected'
    }
    return 'idle'
  }, [connectBusy, state?.connection?.status, state?.connection?.health])

  const showProtectedBadge = useMemo(() => {
    const health = String(state?.connection?.health ?? '').trim()
    return state?.connection?.status === 'connected' && health !== 'broken'
  }, [state?.connection?.status, state?.connection?.health])

  const homeTrafficHealthSubtitle = useMemo(() => {
    if (state?.connection?.status !== 'connected') return ''
    const tr = displayTraffic === 'tun' ? 'TUN' : t('ui.common.proxy')
    const h = String(state?.connection?.health ?? '').trim()
    const hk =
      h === 'broken' ? t('ui.home.healthBroken') : t('ui.home.healthReady')
    return t('ui.home.trafficHealthLine', { traffic: tr, health: hk })
  }, [state?.connection?.status, state?.connection?.health, displayTraffic, t])

  // Devices is a tab inside Advanced; only when a brand hides Advanced does it
  // get its own navigation item back.
  const devicesInNav = Boolean(brandManifest?.hideAdvanced)
  const liveConnected = state?.connection?.status === 'connected'
  const liveGroups = useMemo(
    () => (state?.proxy?.groups ?? []) as any[],
    [state?.proxy?.groups],
  )
  const onOfflinePicksApplied = useCallback(() => void refresh(), [refresh])
  // Picks reach the core one job after another: a pick in a section moves the
  // main group as a second step, which a quicker pick must not cut into.
  const [proxyJobs] = useState(() => serialJobs())
  const offlineProxy = useOfflineProxyGroups({
    profileId: String(state?.profile?.activeProfileId ?? ''),
    coreRunning: liveConnected,
    liveGroups,
    onApplied: onOfflinePicksApplied,
    enqueue: proxyJobs,
  })
  // Live groups while connected; the profile's own groups before Connect, so
  // servers can be browsed and picked without a running core.
  const proxyGroups = liveGroups.length > 0 ? liveGroups : offlineProxy.groups
  // The group the Home picker works on: the user's pick, else the profile's
  // first selectable group, so a fresh profile needs no trip to Proxies.
  const pickerGroupName = useMemo(() => {
    const preferred = String(
      brandManifest?.primaryProxyGroup ||
        state?.proxy?.activeGroup ||
        state?.proxy?.lastGoodGroup ||
        '',
    ).trim()
    if (
      preferred &&
      !isInternalDesyncName(preferred) &&
      proxyGroups.some((g: any) => g?.name === preferred)
    )
      return preferred
    const firstSelector = proxyGroups.find(
      (g: any) =>
        String(g?.type ?? '') === 'Selector' &&
        String(g?.name ?? '').toUpperCase() !== 'GLOBAL' &&
        !isInternalDesyncName(String(g?.name ?? '')),
    )
    return String(
      firstSelector?.name ?? (isInternalDesyncName(preferred) ? '' : preferred),
    )
  }, [
    brandManifest?.primaryProxyGroup,
    state?.proxy?.activeGroup,
    state?.proxy?.lastGoodGroup,
    proxyGroups,
  ])
  // The sections of a mikan panel's subscription the groups have (#347).
  const sections = useMemo(
    () => sectionView(activeProfile?.panel?.sections, proxyGroups),
    [activeProfile?.panel?.sections, proxyGroups],
  )
  const { rememberPicks } = offlineProxy
  const selectNode = useCallback(
    (group: string, node: string) => {
      // A server inside a section also points the main group at the section.
      const picks = picksFor(sections, proxyGroups, group, node)
      // Offline the picks wait for Connect.
      if (!liveConnected) {
        rememberPicks(picks)
        return
      }
      // Live, every pick is sent, even one the groups show as made already:
      // they may lag behind the picks still in line, and a pick sent twice
      // changes nothing. Each is remembered once the core took it, so a
      // refused one is not pushed again at the next Connect.
      void proxyJobs(() =>
        run(() => sendPicks(picks, SetProxyNode, rememberPicks)),
      )
    },

    [liveConnected, rememberPicks, sections, proxyGroups, proxyJobs],
  )

  const activeNode = useMemo(
    () => activeNodeOf(proxyGroups, pickerGroupName, sections),
    [pickerGroupName, proxyGroups, sections],
  )

  const activeNodeVisual = useMemo(() => {
    const raw = decodeUnicodeEscapes(String(activeNode ?? '')).trim()
    if (!raw) return { iso: '', text: '' as string }
    const tail = raw.includes(' -> ')
      ? (raw.split(' -> ').pop() ?? '').trim()
      : raw
    const piece = tail || raw
    return {
      iso: extractNodeFlagIso(piece),
      text: piece,
    }
  }, [activeNode])

  /** Group whose `proxies` list we let the user change from Home (GLOBAL → nested group). */
  const nodePickerGroup = useMemo(() => {
    const groups = proxyGroups
    const activeGroup = pickerGroupName
    if (!activeGroup || groups.length === 0) return null
    const g = groups.find((x) => String(x?.name ?? '') === activeGroup)
    if (!g) return null
    if (activeGroup === 'GLOBAL') {
      const subName = String(g?.selected ?? '').trim()
      if (!subName) return null
      const sub = groups.find((x) => String(x?.name ?? '') === subName)
      if (
        !sub ||
        !Array.isArray(sub.proxies) ||
        (sub.proxies as string[]).length === 0
      ) {
        return null
      }
      return sub
    }
    if (!Array.isArray(g.proxies) || (g.proxies as string[]).length === 0) {
      return null
    }
    return g
  }, [pickerGroupName, proxyGroups])

  const homeAlertTooltip = useMemo(() => {
    const parts: string[] = []
    // tunBanner is a general status line ("URL copied", "service installed",
    // "cache cleared" …) — informational, not an alert. Feeding it here made
    // routine successes raise the warning badge on Home, which read as
    // "something is wrong". Only genuine connection problems belong below.
    if (state?.connection?.status === 'connected') {
      const health = String(state?.connection?.health ?? '').trim()
      if (health === 'degraded') {
        parts.push(t('ui.home.healthDegradedHint'))
      }
      if (health === 'broken') {
        parts.push(t('ui.home.healthBrokenHint'))
      }
      if (state?.connection?.lastWarning) {
        parts.push(String(state.connection.lastWarning).trim())
      }
    }
    return parts.join('\n\n')
  }, [
    t,
    state?.connection?.status,
    state?.connection?.health,
    state?.connection?.lastWarning,
  ])

  const homeUpdateTooltip = useMemo(() => {
    if (!updateSnap?.hasUpdate) return ''
    const version = String(updateSnap?.latestVersion ?? '').trim()
    return version
      ? t('ui.home.updateAvailableVersion', { version })
      : t('ui.home.updateAvailable')
  }, [t, updateSnap?.hasUpdate, updateSnap?.latestVersion])

  const handleOpenUpdate = useCallback(async () => {
    const assetURL = String(updateSnap?.assetDownloadUrl ?? '').trim()
    const releaseURL = String(updateSnap?.releaseUrl ?? '').trim()
    const target = assetURL || releaseURL
    if (!target) return
    try {
      await BrowserOpenURL(target)
    } catch (e: any) {
      setError(String(e))
    }
  }, [updateSnap?.assetDownloadUrl, updateSnap?.releaseUrl])

  // Download, verify and launch the installer (Windows); the backend exits the
  // process once the installer takes over. `confirm` asks first (Settings); the
  // nav button is already an explicit "update now".
  const handleApplyUpdate = useCallback(
    async (confirm: boolean) => {
      setError('')
      if (
        confirm &&
        !window.confirm(
          'The update will download, then the installer starts and Kabosu restarts to apply it. Continue?',
        )
      ) {
        return
      }
      try {
        setUpdateProgress({ downloaded: 0, total: 0, pct: 0 })
        await ApplyUpdate()
        // Backend exits the process after handing off to the installer.
        return
      } catch (e: any) {
        setUpdateProgress(null)
        setError(String(e))
      }
      await refresh()
      invalidateUpdateState()
    },
    [refresh, invalidateUpdateState],
  )

  const navUpdate = useMemo<NavUpdate | null>(() => {
    if (!updateSnap?.hasUpdate) return null
    const installable = Boolean(
      String(updateSnap?.assetDownloadUrl ?? '').trim(),
    )
    return {
      version: String(updateSnap?.latestVersion ?? '').trim(),
      installable,
      progress: updateProgress ? updateProgress.pct : null,
      onClick: installable
        ? () => void handleApplyUpdate(false)
        : () => {
            const releaseURL = String(updateSnap?.releaseUrl ?? '').trim()
            if (releaseURL) BrowserOpenURL(releaseURL)
          },
    }
  }, [
    updateSnap?.hasUpdate,
    updateSnap?.assetDownloadUrl,
    updateSnap?.latestVersion,
    updateSnap?.releaseUrl,
    updateProgress,
    handleApplyUpdate,
  ])

  const handleToggleBetaUpdates = useCallback(
    async (next: boolean) => {
      setUpdateChannelBusy(true)
      try {
        setUpdateSnap(await SetUpdateChannel(next ? 'beta' : 'stable'))
      } catch (e) {
        setError(String(e))
      } finally {
        setUpdateChannelBusy(false)
      }
    },
    [setUpdateSnap],
  )

  useEffect(() => {
    if (screen !== 'advanced') return
    const activeID = String(state?.profile?.activeProfileId ?? '').trim()
    if (!activeID) {
      setProfilePaths(null)
      return
    }
    let cancelled = false
    void (async () => {
      try {
        const p = await GetProfilePaths(activeID)
        if (!cancelled) setProfilePaths(p as main.ProfilePaths)
      } catch {
        if (!cancelled) setProfilePaths(null)
      }
    })()
    return () => {
      cancelled = true
    }
  }, [screen, state?.profile?.activeProfileId])

  useEffect(() => {
    if (screen !== 'advanced' && !operatorModalOpen) return
    let cancelled = false
    void GetSubscriptionDeviceIdentity()
      .then((d) => {
        if (!cancelled)
          setDeviceIdentity(d as main.SubscriptionDeviceIdentityPublic)
      })
      .catch(() => {
        if (!cancelled) setDeviceIdentity(null)
      })
    return () => {
      cancelled = true
    }
  }, [screen, operatorModalOpen])

  const rulesRows = useMemo(
    () => parseMihomoRulesJson(rulesOverview?.rulesBody),
    [rulesOverview?.rulesBody],
  )
  const ruleProvidersRows = useMemo(
    () => parseRuleProvidersJson(rulesOverview?.ruleProvidersBody),
    [rulesOverview?.ruleProvidersBody],
  )
  const ruleTypeFilterOptions = useMemo(() => {
    const set = new Set<string>()
    for (const r of rulesRows) {
      const t = String(r.type ?? '').trim()
      if (t) set.add(t)
    }
    return [...set].sort((a, b) => a.localeCompare(b))
  }, [rulesRows])
  const rulePolicyFilterOptions = useMemo(() => {
    const set = new Set<string>()
    for (const r of rulesRows) {
      const p = String(r.proxy ?? '').trim()
      if (p) set.add(p)
    }
    return [...set].sort((a, b) => a.localeCompare(b))
  }, [rulesRows])
  // Dashboard rule enable/disable. The hook loads the active profile's rule
  // baseline, tracks which lines are disabled (rules-template `delete` bucket),
  // and toggles them via SetProfileRulesTemplate (which auto-reconnects). See
  // useRuleToggles for the safety invariant (only unambiguous matches toggle).
  const ruleToggles = useRuleToggles({
    activeProfileId: String(state?.profile?.activeProfileId ?? '').trim(),
    profiles: state?.profile?.profiles,
    enabled: screen === 'rules',
    onError: (m) => setError(m),
    // The reconnect reloads the core; refetch /rules shortly after so the live
    // list reconciles with the optimistic view.
    onApplied: () => {
      window.setTimeout(() => void refreshRules(), 1500)
    },
  })
  // Combined display: live rows (minus any optimistically-disabled ones) tagged
  // enabled, followed by disabled rows so they can be re-enabled from the table.
  const combinedRulesRows = useMemo(() => {
    const live = rulesRows
      .filter((r) => {
        const line = ruleToggles.matchLine(r)
        return !(line && ruleToggles.deleteLines.has(line))
      })
      .map((r) => ({ ...r, disabled: false as const }))
    return [...live, ...ruleToggles.disabledRows]
  }, [
    rulesRows,
    ruleToggles.matchLine,
    ruleToggles.deleteLines,
    ruleToggles.disabledRows,
  ])
  const filteredRulesRows = useMemo(() => {
    const q = ruleSearch.trim().toLowerCase()
    return combinedRulesRows.filter((r) => {
      if (ruleTypeFilter !== 'all' && r.type !== ruleTypeFilter) return false
      if (rulePolicyFilter !== 'all' && r.proxy !== rulePolicyFilter)
        return false
      if (!q) return true
      const hay = `${r.type} ${r.payload} ${r.proxy}`.toLowerCase()
      return hay.includes(q)
    })
  }, [combinedRulesRows, ruleSearch, ruleTypeFilter, rulePolicyFilter])
  const rulesTypeTop = useMemo(() => {
    const counts = new Map<string, number>()
    for (const r of filteredRulesRows) {
      const key = String(r.type || '—')
      counts.set(key, (counts.get(key) ?? 0) + 1)
    }
    return [...counts.entries()].sort((a, b) => b[1] - a[1]).slice(0, 6)
  }, [filteredRulesRows])
  const filteredConnections = useMemo(() => {
    const rows = connectionsOverview?.connections ?? []
    const q = connectionsSearch.trim().toLowerCase()
    if (!q) return rows
    return rows.filter((c) => {
      const meta = c.metadata ?? {}
      const hay =
        `${c.id} ${meta.host ?? ''} ${meta.destinationIP ?? ''} ${meta.process ?? ''} ${c.rule ?? ''} ${c.rulePayload ?? ''}`.toLowerCase()
      return hay.includes(q)
    })
  }, [connectionsOverview?.connections, connectionsSearch])

  const dismissSpotlight = useCallback(() => {
    localStorage.setItem(LS_SPOTLIGHT, '1')
    setSpotlightOpen(false)
  }, [])

  const resetImportDesync = () => {
    setImportDesync(false)
    setImportDesyncDenied(false)
    setImportDesyncChecking(false)
  }

  const openImportModal = (reason: ImportModalReason) => {
    setImportModalReason(reason)
    setImportModalOpen(true)
    setError('')
    resetImportDesync()
    // The Desync choice is offered only when this build's core runs it.
    GetDesyncStatus()
      .then((s) => setDesyncAvailable(s.coreSupported === true))
      .catch(() => setDesyncAvailable(false))
  }

  const changeImportUrl = (next: string) => {
    setImportUrl(next)
    // The choice and the provider's answer belong to one subscription.
    resetImportDesync()
  }

  // Checking the box asks the provider first: under X-Desync: deny it stays
  // unchecked. A failed request leaves it checked; the import decides again.
  const changeImportDesync = async (next: boolean) => {
    if (!next) {
      setImportDesync(false)
      return
    }
    const url = importUrl.trim()
    if (!url) {
      setImportDesync(true)
      return
    }
    setImportDesyncChecking(true)
    try {
      const peek = await PeekSubscriptionFromURL(url)
      if (peek?.desyncProviderMode === 'deny') {
        setImportDesyncDenied(true)
        setImportDesync(false)
        return
      }
    } catch {
      // unreachable now; decided at import
    } finally {
      setImportDesyncChecking(false)
    }
    setImportDesync(true)
  }

  const closeImportModal = () => {
    setImportModalOpen(false)
    setImportBusy(false)
  }

  const pasteFromClipboard = async () => {
    setError('')
    try {
      const text = await navigator.clipboard.readText()
      if (importMode === 'paste') setImportContent(text)
      else changeImportUrl(text.trim())
    } catch {
      setError(t('ui.toasts.clipboardReadFail'))
    }
  }

  const performImportAndClose = async () => {
    setError('')
    setImportBusy(true)
    try {
      const name = importName.trim()
      if (importMode === 'paste' && !brandManifest?.hideLocalConfigs) {
        await ImportProfileFromText(name, importContent.trim())
      } else {
        const connect = desyncAvailable && importDesync && !importDesyncDenied
        const imported: any = await ImportProfileFromURLWithDesync(
          name,
          importUrl.trim(),
          connect,
        )
        const added = imported?.profile?.profiles?.at?.(-1)
        if (connect && added?.desyncProviderMode === 'deny') {
          pushToast({
            kind: 'info',
            message: t('ui.profiles.importModal.desyncDeniedAtImport'),
          })
        }
      }
      await refresh()
      dismissSpotlight()
      setImportUrl('')
      setImportName('')
      setImportContent('')
      closeImportModal()
    } catch (e: any) {
      setError(String(e))
      await refresh()
    } finally {
      setImportBusy(false)
    }
  }

  const ensureTun = async () => {
    setError('')
    const result = await EnsureTunReady()
    setTunBanner(result.message)
    await refresh()
  }

  const refreshServiceInfo = useCallback(async () => {
    try {
      setServiceInfo(await GetServiceInfo())
    } catch {
      /* non-fatal: the update nudge simply won't show */
    }
  }, [])

  useEffect(() => {
    void refreshServiceInfo()
  }, [refreshServiceInfo])

  // The backend flags a stale core pin / unreachable service on the *app
  // state* when a connect fails (finishConnectJobFailed). serviceInfo is only
  // fetched on mount and after an install, so without this hook the flag never
  // reached the banner within the session and the user was left with a raw
  // "HTTP 503 … does not match any pinned hash" and no action (seen on macOS
  // after the 0.9.3 core bump). Re-probe as soon as either flag turns on.
  const livePinMismatch = state?.service?.corePinMismatch === true
  const liveUnreachable = state?.service?.unreachable === true
  useEffect(() => {
    if (livePinMismatch || liveUnreachable) {
      setServiceBannerDismissed(false)
      void refreshServiceInfo()
    }
  }, [livePinMismatch, liveUnreachable, refreshServiceInfo])

  const installService = async () => {
    setError('')
    const result = await InstallService()
    setTunBanner(result.message)
    await refresh()
    await refreshServiceInfo()
  }

  /** Switches traffic mode; the error text, empty on success. */
  const switchTraffic = async (mode: 'proxy' | 'tun'): Promise<string> => {
    setTunBanner('')
    setOptimisticTraffic(mode)
    setError('')
    let failure = ''
    try {
      await SetTrafficMode(mode)
    } catch (e: any) {
      failure = String(e)
      setError(failure)
    } finally {
      setOptimisticTraffic(null)
      await refresh()
    }
    return failure
  }

  const connectAction = async () => {
    if (state?.connection?.status === 'connected') {
      await run(() => Promise.resolve(Disconnect()))
      return
    }
    if (!hasAnyProfile) {
      openImportModal('connect')
      return
    }
    if (!hasActiveProfile) {
      openImportModal('connect')
      setError(t('ui.errors.chooseProfileOrImport'))
      return
    }
    setError('')
    connectBusySinceRef.current = performance.now()
    sawConnectingRef.current = false
    setConnectBusy(true)
    try {
      await Connect()
    } catch (e: any) {
      const msg = String(e)
      setError(msg)
      // Surface as an actionable toast in parallel with the inline banner —
      // banners are easy to miss when the user is mid-scroll on a long page,
      // and the toast gives them Retry / View logs without clicking back.
      pushToast({
        kind: 'error',
        message: msg,
        actionLabel: t('ui.toasts.logs'),
        onAction: () => setScreen('advanced'),
        durationMs: 0,
      })
      clearConnectBusySmooth()
    }
    await refresh()
  }

  // Auto-connect on startup (opt-in), hardened against the cold-boot race.
  //
  // The app is registered in HKCU\Run and launches in PARALLEL with the
  // AutoStart privileged service, so a single naive fire can hit the core /
  // adapter bring-up before the service (or the network) is ready: it fails once
  // and, with a plain one-shot latch, never retries — the user ends up "launched
  // but not connected, adapter never came up". Instead we run a small
  // once-per-session loop that (1) waits (bounded) for the service to be running
  // before the first attempt and (2) retries a few times with backoff, latching
  // only on an actual success. Reuses connectAction (via a ref so retries call
  // the freshest closure) for all the usual guards + error toasts.
  const connectActionRef = useRef(connectAction)
  connectActionRef.current = connectAction
  // A start that continues a session an in-app update (or a crash) cut off
  // connects by itself too, whatever the auto-connect setting: the kill switch
  // still blocks until it does. The backend answers true once per process.
  const [resumeSession, setResumeSession] = useState(false)
  useEffect(() => {
    void ShouldResumeSession()
      .then((resume) => {
        if (resume) setResumeSession(true)
      })
      .catch(() => {})
  }, [])
  // Only the first connect resumes: later profile switches must not fire
  // another auto-connect.
  const connectionStatus = state?.connection?.status
  useEffect(() => {
    if (resumeSession && connectionStatus === 'connected') {
      setResumeSession(false)
    }
  }, [resumeSession, connectionStatus])
  const canAutoConnect =
    (autoConnectOnStartup || resumeSession) && hasActiveProfile
  useEffect(() => {
    if (!canAutoConnect) return
    let cancelled = false
    const sleep = (ms: number) =>
      new Promise<void>((res) => setTimeout(res, ms))
    const isUpish = (s?: string) =>
      s === 'connected' || s === 'connecting' || s === 'reconnecting'

    void (async () => {
      const MAX_ATTEMPTS = 4
      const SERVICE_WAIT_MS = 20000
      const BACKOFF_MS = 3000
      for (let attempt = 1; attempt <= MAX_ATTEMPTS && !cancelled; attempt++) {
        // Wait (bounded) for the privileged service to be running before firing,
        // so we don't race the boot. RefreshSlothServiceStatus re-queries the
        // service directly — GetAppState only returns cached state, refreshed on
        // a 45s tick, so it would stay stale-false for most of the boot window.
        // A non-service install reports installed=false and proceeds at once.
        const deadline = Date.now() + SERVICE_WAIT_MS
        for (;;) {
          if (cancelled) return
          let svcReady: boolean
          try {
            const svc = await RefreshSlothServiceStatus()
            svcReady = svc?.installed !== true || svc?.running === true
          } catch {
            svcReady = true // can't tell → don't block; the attempt + retries cover it
          }
          if (cancelled) return
          const cur = (await GetAppState())?.connection?.status
          if (isUpish(cur)) return // user or a prior attempt already brought it up
          // Wait for the background startup boot to finish claiming its connect
          // generation. Firing before it does gets our connect aborted the moment
          // the boot bumps the gen ("connect.aborted skip" → status stuck at
          // "connecting", the reported cold-boot hang). See App.IsBootSettled.
          let bootSettled: boolean
          try {
            bootSettled = await IsBootSettled()
          } catch {
            bootSettled = true
          }
          if (cancelled) return
          if (svcReady && bootSettled) break
          if (Date.now() > deadline) break // give up waiting; try anyway
          await sleep(1000)
        }
        if (cancelled) return
        // Re-check right before firing: connectAction would DISCONNECT if we are
        // already connected, so never call it when the tunnel is up.
        if (isUpish((await GetAppState())?.connection?.status)) return
        await connectActionRef.current()
        // Wait for the connect to reach a TERMINAL state before deciding to retry.
        // Never re-fire while it is still "connecting" — a second connect supersedes
        // and aborts the first, which is exactly the stuck-on-connecting failure.
        const settleDeadline = Date.now() + 30000
        for (;;) {
          if (cancelled) return
          const st = (await GetAppState())?.connection?.status
          if (st === 'connected') return // success → done
          if (st === 'error' || st === 'disconnected') break // genuine failure → retry
          if (Date.now() > settleDeadline) return // still settling after 30s → don't spam more connects
          await sleep(700) // connecting/reconnecting → keep waiting, do NOT re-fire
        }
        await sleep(BACKOFF_MS) // failed → back off, then retry
      }
    })()

    return () => {
      cancelled = true
    }
  }, [canAutoConnect])

  const refreshRuleProviderOne = useCallback(
    async (name: string) => {
      const id = String(name ?? '').trim()
      if (!id) return
      setRuleProviderErrMap((prev) => {
        if (!prev[id]) return prev
        const next = { ...prev }
        delete next[id]
        return next
      })
      setRuleProviderBusyMap((prev) => ({ ...prev, [id]: true }))
      try {
        await UpdateRuleProvider(id)
        refreshRules()
      } catch (e: any) {
        setRuleProviderErrMap((prev) => ({ ...prev, [id]: String(e) }))
      } finally {
        setRuleProviderBusyMap((prev) => ({ ...prev, [id]: false }))
      }
    },
    [refreshRules],
  )

  const refreshRuleProvidersAll = useCallback(async () => {
    if (ruleProvidersRows.length === 0) return
    setRuleProvidersBulkBusy(true)
    setRuleProviderErrMap({})
    const busySeed: Record<string, boolean> = {}
    for (const p of ruleProvidersRows) busySeed[p.name] = true
    setRuleProviderBusyMap(busySeed)
    try {
      for (const p of ruleProvidersRows) {
        try {
          await UpdateRuleProvider(p.name)
          setRuleProviderBusyMap((prev) => ({ ...prev, [p.name]: false }))
        } catch (e: any) {
          setRuleProviderErrMap((prev) => ({ ...prev, [p.name]: String(e) }))
          setRuleProviderBusyMap((prev) => ({ ...prev, [p.name]: false }))
        }
      }
      refreshRules()
    } finally {
      setRuleProvidersBulkBusy(false)
    }
  }, [refreshRules, ruleProvidersRows])
  // Rules / Connections / Logs polling moved to react-query hooks
  // (useRulesOverview, useConnectionsOverview, useServiceLog) — they fetch on
  // mount and refetch on the same screen-change semantics via their `enabled`.

  const refreshProfileById = async (id: string) => {
    setProfileRefreshBusyId(id)
    try {
      await run(() => RefreshProfileSubscription(id))
    } finally {
      setProfileRefreshBusyId((cur) => (cur === id ? null : cur))
    }
  }

  const importModalTitle = () => {
    if (importModalReason === 'connect') {
      return t('ui.import.connectNeedsProfile')
    }
    if (importModalReason === 'beacon') {
      return t('ui.import.addFirstSubscription')
    }
    return t('ui.import.importSubscription')
  }

  const importModalBlurb = () => {
    if (importModalReason === 'connect') {
      return t('ui.import.connectBlurb')
    }
    return t('ui.import.defaultBlurb')
  }

  // Flag images and the exit IP rows read the online lookups switch from here.
  const view = (
    <MotionConfig
      reducedMotion="user"
      transition={{ type: 'spring', stiffness: 360, damping: 30 }}
    >
      {/* m3e-theme only themes the whole document (incl. menus and dialogs
          the library portals into <body>) when it is a direct child of body. */}
      {createPortal(
        <m3e-theme
          color={themeSeed}
          scheme={effectiveTheme}
          variant="tonal-spot"
          motion="expressive"
        />,
        document.body,
      )}
      <div
        className={`shell ${navCollapsed ? 'navCollapsed' : ''}`}
        ref={shellRef}
        data-theme={effectiveTheme}
      >
        <Backdrop />
        <a className="skipLink" href="#page-content">
          {t('expressive.skipContent')}
        </a>
        <SidebarNav
          // Devices lives as a tab of Advanced, so it lights that item up.
          screen={screen === 'devices' && !devicesInNav ? 'advanced' : screen}
          onChange={setScreen}
          collapsed={navCollapsed}
          onToggleCollapse={() => setNavCollapsed((v) => !v)}
          hiddenScreens={[
            ...(brandManifest?.hideAdvanced ? (['advanced'] as const) : []),
            ...(devicesInNav ? [] : (['devices'] as const)),
            ...(!accountAvailable ? (['account'] as const) : []),
            ...(!operatorAvailable ? (['operator'] as const) : []),
            ...(brandIdentity && brandManifest?.hideRouting
              ? (['rules'] as const)
              : []),
            ...(corpVpnEnabled ? [] : (['corp'] as const)),
          ]}
          activeScreens={corpConnected ? ['corp'] : []}
          update={navUpdate}
        />

        <div className="workspace">
          <AppChrome
            screen={screen === 'devices' && !devicesInNav ? 'advanced' : screen}
            connected={showProtectedBadge}
            connectionLabel={connectionLabel}
            theme={theme}
            onToggleTheme={() =>
              setTheme(
                shellRef.current?.dataset.theme === 'light' ? 'dark' : 'light',
              )
            }
          />
          <main className="content" id="page-content" tabIndex={-1}>
            {(serviceInfo?.updateRequired ||
              serviceInfo?.corePinMismatch ||
              serviceInfo?.unreachable ||
              livePinMismatch ||
              liveUnreachable) &&
            !serviceBannerDismissed ? (
              <div className="serviceUpdateBar" role="alert">
                <MaterialSymbol name="error" className="serviceUpdateBarIcon" />
                <span className="serviceUpdateBarText">
                  {serviceInfo?.updateRequired
                    ? t('settings.serviceUpdateTitle')
                    : serviceInfo?.corePinMismatch || livePinMismatch
                      ? t('settings.serviceRepinTitle')
                      : t('settings.serviceUnreachableTitle')}{' '}
                  — {t('settings.serviceUpdateAdminHint')}
                </span>
                <Button
                  variant="filled"
                  onClick={() => {
                    setScreen('settings')
                    void installService()
                  }}
                >
                  {t('settings.serviceUpdateAction')}
                </Button>
                <IconButton
                  icon="close"
                  label={t('common.dismiss')}
                  onClick={() => setServiceBannerDismissed(true)}
                />
              </div>
            ) : null}
            {/* Per-screen error boundary: a render crash in one page shows a
            recoverable fallback here instead of blanking the whole app; the
            sidebar stays alive. Keyed by screen so navigating resets it. */}
            <ErrorBoundary key={screen}>
              <motion.div
                className="screenView"
                key={screen}
                initial={{ opacity: 0, y: 16, scale: 0.985 }}
                animate={{ opacity: 1, y: 0, scale: 1 }}
                transition={{ type: 'spring', stiffness: 420, damping: 34 }}
              >
                {screen === 'operator' ? (
                  <OperatorModal
                    embedded
                    branding={branding}
                    activeProfile={activeProfile}
                    deviceIdentity={deviceIdentity}
                    appVersion={String(updateSnap?.currentVersion ?? 'dev')}
                    coreVersion={String(state?.core?.version ?? '')}
                    serviceVersion={String(serviceInfo?.version ?? '')}
                    lightUI={theme === 'light'}
                    open={operatorAvailable}
                    onClose={() => setScreen('home')}
                    onBrowserOpen={BrowserOpenURL}
                  />
                ) : null}
                {screen === 'home' ? (
                  <HomePage
                    state={state}
                    onOpenProfiles={() => setScreen('profiles')}
                    onOpenProxies={() => setScreen('proxies')}
                    onRefreshProfile={() => {
                      if (activeProfile?.id)
                        void refreshProfileById(activeProfile.id)
                    }}
                    profileRefreshBusy={
                      profileRefreshBusyId === activeProfile?.id
                    }
                    activeProfile={activeProfile}
                    hideGlobalMode={brandManifest?.hideGlobalMode}
                    hideProxyMode={brandManifest?.hideProxyMode}
                    brandName={brandManifest?.name}
                    brandLogo={
                      branding?.logoDataUri || branding?.logoLightDataUri
                    }
                    onOpenOperator={() =>
                      operatorAvailable
                        ? setScreen('operator')
                        : setOperatorModalOpen(true)
                    }
                    service={service}
                    linkToast={linkToast}
                    error={error}
                    updateSnap={updateSnap}
                    homeUpdateTooltip={homeUpdateTooltip}
                    homeAlertTooltip={homeAlertTooltip}
                    hasAnyProfile={hasAnyProfile}
                    displayMode={displayMode}
                    displayTraffic={displayTraffic}
                    connectBusy={connectBusy}
                    connectVisual={connectVisual}
                    connectionLabel={connectionLabel}
                    showProtectedBadge={showProtectedBadge}
                    homeTrafficHealthSubtitle={homeTrafficHealthSubtitle}
                    nodePickerGroup={nodePickerGroup}
                    proxyGroups={proxyGroups}
                    sections={sections}
                    pickerGroupName={pickerGroupName}
                    activeNode={activeNode}
                    activeNodeVisual={activeNodeVisual}
                    showBuiltinProxyGroups={showBuiltinProxyGroups}
                    onOpenImport={(reason) => openImportModal(reason)}
                    onOpenSupport={(url) => void BrowserOpenURL(url)}
                    onOpenUpdate={() => void handleOpenUpdate()}
                    onSetMode={(m) => {
                      setOptimisticMode(m)
                      setError('')
                      void (async () => {
                        try {
                          await SetMode(m)
                        } catch (e: any) {
                          setError(String(e))
                        } finally {
                          setOptimisticMode(null)
                          await refresh()
                        }
                      })()
                    }}
                    onSwitchTraffic={(m) => switchTraffic(m)}
                    corpConnected={corpVpnEnabled && corpConnected}
                    onOpenCorp={() => setScreen('corp')}
                    onConnectClick={connectAction}
                    onDisconnectClick={() => {
                      // Disconnect wins over a resume still waiting to fire.
                      setResumeSession(false)
                      void run(() => Promise.resolve(Disconnect()))
                    }}
                    onInstallService={() => void installService()}
                    onRefreshService={() =>
                      void (async () => {
                        try {
                          const s = await RefreshSlothServiceStatus()
                          setService(s as main.ServiceState)
                          await refresh()
                        } catch (e: any) {
                          setError(String(e))
                        }
                      })()
                    }
                    onSelectGroup={(name) =>
                      void run(() => SelectProxyGroup(name))
                    }
                    onSelectNode={selectNode}
                    desyncOnly={activeDesyncOnly}
                    desyncSummary={desyncSummary}
                    onOpenDesync={desyncModal.openManage}
                    onStartDesyncOnly={
                      brandManifest?.hideLocalConfigs
                        ? undefined
                        : desyncModal.openOnboarding
                    }
                  />
                ) : null}
                {screen === 'proxies' ? (
                  <ProxiesPage
                    panel={activeProfile?.panel}
                    profileID={activeProfile?.id}
                    hideGlobalMode={brandManifest?.hideGlobalMode}
                    sections={sections}
                    groups={proxyGroups}
                    activeGroup={state?.proxy?.activeGroup ?? ''}
                    connectionStatus={state?.connection?.status ?? ''}
                    displayMode={displayMode}
                    showBuiltin={showBuiltinProxyGroups}
                    proxyDelayBusy={proxyDelayBusy}
                    proxyDelayMap={proxyDelayMap}
                    proxyDelayErr={proxyDelayErr}
                    error={error}
                    onRefreshProxies={() => run(() => RefreshProxies())}
                    onToggleShowBuiltin={() =>
                      setShowBuiltinProxyGroups((prev) => !prev)
                    }
                    onSetMode={(mode) => run(() => SetMode(mode))}
                    onSelectGroup={(name) =>
                      void run(() => SelectProxyGroup(name))
                    }
                    onSelectNode={selectNode}
                    onPingAll={(group, nodes) =>
                      void runProxyDelayTestAll(group, nodes)
                    }
                    desyncOnly={activeDesyncOnly}
                  />
                ) : null}

                {screen === 'profiles' ? (
                  <ProfilesPage
                    profiles={state?.profile?.profiles ?? []}
                    activeProfileId={state?.profile?.activeProfileId ?? ''}
                    refreshBusyId={profileRefreshBusyId}
                    error={error}
                    onImport={() => openImportModal('manual')}
                    onActivate={(id) => void run(() => ActivateProfile(id))}
                    onRefresh={(id) => {
                      void refreshProfileById(id)
                    }}
                    onContextMenu={(target) => setProfileMenu(target)}
                    onOpenDesync={desyncModal.openManage}
                  />
                ) : null}

                {screen === 'connections' ? (
                  <Suspense fallback={<PageSkeleton />}>
                    <ConnectionsPage
                      overview={connectionsOverview}
                      filtered={filteredConnections}
                      busy={connectionsBusy}
                      search={connectionsSearch}
                      onSearchChange={setConnectionsSearch}
                      onRefresh={() => void refreshConnections()}
                      onCloseAll={() => run(closeAllConnections)}
                      onClose={(ids) => run(() => closeConnectionsByIds(ids))}
                      proxyGroups={proxyGroups}
                    />
                  </Suspense>
                ) : null}

                {screen === 'logs' ? (
                  <Suspense fallback={<PageSkeleton />}>
                    <LogsPage
                      serviceLog={serviceLog}
                      onRefresh={() => void refreshRuntimeLog()}
                      reportAction={
                        <ReportProblemButton
                          profileId={mikanProfileId}
                          revision={mikanRevision}
                        />
                      }
                    />
                  </Suspense>
                ) : null}

                {screen === 'account' && accountAvailable ? (
                  <Suspense fallback={<PageSkeleton />}>
                    <AccountPage
                      profileId={mikanProfileId ?? ''}
                      revision={mikanRevision}
                      onOpenUrl={(url) => void BrowserOpenURL(url)}
                    />
                  </Suspense>
                ) : null}

                {(screen === 'advanced' || screen === 'devices') &&
                !devicesInNav ? (
                  <Segmented
                    className="advancedTabs"
                    ariaLabel={t('nav.advanced')}
                    value={screen}
                    onChange={setScreen}
                    options={[
                      {
                        value: 'advanced' as const,
                        label: t('ui.advanced.tabDiagnostics'),
                        icon: 'advanced',
                      },
                      {
                        value: 'devices' as const,
                        label: t('ui.advanced.tabDevices'),
                        icon: 'devices',
                      },
                    ]}
                  />
                ) : null}

                {screen === 'devices' ? (
                  <Suspense fallback={<PageSkeleton />}>
                    <DevicesPage />
                  </Suspense>
                ) : null}

                {screen === 'routes' ? (
                  <Suspense fallback={<PageSkeleton />}>
                    <RoutesPage
                      appRouting={state?.appRouting}
                      proxyGroups={proxyGroups}
                      traffic={String(state?.traffic ?? '')}
                    />
                  </Suspense>
                ) : null}

                {screen === 'corp' && corpVpnEnabled ? (
                  <Suspense fallback={<PageSkeleton />}>
                    <CorpVpnPage />
                  </Suspense>
                ) : null}

                {screen === 'rules' ? (
                  <Suspense fallback={<PageSkeleton />}>
                    <RulesPage
                      onOpenRoutes={() => setScreen('routes')}
                      onEditRules={() => {
                        if (activeProfile?.id)
                          setProfileRulesModal({
                            id: activeProfile.id,
                            name: activeProfile.name,
                          })
                      }}
                      rulesOverview={rulesOverview}
                      connectionStatus={state?.connection?.status ?? ''}
                      rulesBusy={rulesBusy}
                      providers={ruleProvidersRows}
                      providerBusyMap={ruleProviderBusyMap}
                      providerErrMap={ruleProviderErrMap}
                      bulkBusy={ruleProvidersBulkBusy}
                      rulesRows={rulesRows}
                      filteredRulesRows={filteredRulesRows}
                      rulesTypeTop={rulesTypeTop}
                      ruleSearch={ruleSearch}
                      ruleTypeFilter={ruleTypeFilter}
                      rulePolicyFilter={rulePolicyFilter}
                      ruleTypeOptions={ruleTypeFilterOptions}
                      rulePolicyOptions={rulePolicyFilterOptions}
                      error={error}
                      onRefresh={() => refreshRules()}
                      onRefreshAll={() => void refreshRuleProvidersAll()}
                      onRefreshOne={(name) => void refreshRuleProviderOne(name)}
                      onSearchChange={setRuleSearch}
                      onTypeFilterChange={setRuleTypeFilter}
                      onPolicyFilterChange={setRulePolicyFilter}
                      ruleToggle={{
                        hasActiveProfile: ruleToggles.hasActiveProfile,
                        baselineLoading: ruleToggles.baselineLoading,
                        baselineError: ruleToggles.baselineError,
                        busyLines: ruleToggles.busyLines,
                        isToggleable: ruleToggles.isToggleable,
                        matchLine: ruleToggles.matchLine,
                        onDisable: ruleToggles.disableRow,
                        onEnable: ruleToggles.enableLine,
                      }}
                    />
                  </Suspense>
                ) : null}

                {screen === 'advanced' ? (
                  <Suspense fallback={<PageSkeleton />}>
                    <AdvancedPage
                      panel={activeProfile?.panel}
                      connectionStatus={state?.connection?.status ?? ''}
                      coreVersion={String(state?.core?.version ?? '')}
                      controllerAddr={String(state?.core?.controllerAddr ?? '')}
                      mixedPort={state?.core?.mixedPort ?? ''}
                      profilePaths={profilePaths}
                      deviceIdentity={deviceIdentity}
                      connectivityBusy={connectivityBusy}
                      connectivityResults={connectivityResults}
                      error={error}
                      onConnectivityCheck={(target, url) =>
                        runConnectivityCheck(target, url)
                      }
                      onCopyHwid={() => {
                        const h = deviceIdentity?.hwid
                        if (!h) return
                        void navigator.clipboard.writeText(h).then(
                          () => {
                            setLinkToast(t('ui.advanced.identityCopied'))
                            window.setTimeout(() => setLinkToast(''), 2500)
                          },
                          () => setError('Clipboard unavailable'),
                        )
                      }}
                      onCopyAllIdentity={() => {
                        const d = deviceIdentity
                        if (!d) return
                        const text = [
                          `x-hwid: ${d.hwid}`,
                          `x-device-os: ${d.deviceOs}`,
                          `x-ver-os: ${d.osVersion}`,
                          `x-device-model: ${d.deviceModel}`,
                          `x-app-version: ${d.appVersion}`,
                        ].join('\n')
                        void navigator.clipboard.writeText(text).then(
                          () => {
                            setLinkToast(t('ui.advanced.identityCopiedAll'))
                            window.setTimeout(() => setLinkToast(''), 2500)
                          },
                          () => setError('Clipboard unavailable'),
                        )
                      }}
                      onRefreshProxies={() => run(() => RefreshProxies())}
                      onRefreshHomeInsight={() =>
                        run(() => RefreshHomeInsight())
                      }
                      runtimeDiagEvents={runtimeDiagEvents}
                      advancedPaths={advancedPaths}
                      advancedGeo={advancedGeo}
                      toolsBusy={toolsBusy}
                      onOpenPath={(p) => {
                        if (!p) return
                        void OpenPathInExplorer(p).catch((e) =>
                          pushToast({ kind: 'error', message: String(e) }),
                        )
                      }}
                      onRestartCore={() => {
                        if (toolsBusy) return
                        setToolsBusy('restartCore')
                        void RestartCore()
                          .then(() => {
                            pushToast({
                              kind: 'success',
                              message: t('ui.advanced.restartCore'),
                            })
                            refreshAdvancedInfo()
                          })
                          .catch((e) =>
                            pushToast({ kind: 'error', message: String(e) }),
                          )
                          .finally(() => setToolsBusy(null))
                      }}
                      onResetSubscriptionCache={() => {
                        if (toolsBusy) return
                        setToolsBusy('resetSubCache')
                        void ResetSubscriptionCache()
                          .then(() => {
                            pushToast({
                              kind: 'success',
                              message: t('ui.advanced.resetSubCache'),
                            })
                          })
                          .catch((e) =>
                            pushToast({ kind: 'error', message: String(e) }),
                          )
                          .finally(() => setToolsBusy(null))
                      }}
                      onReextractBundled={() => {
                        if (toolsBusy) return
                        setToolsBusy('reextract')
                        void ReExtractBundledResources()
                          .then(() => {
                            pushToast({
                              kind: 'success',
                              message: t('ui.advanced.reextractBundled'),
                            })
                            refreshAdvancedInfo()
                          })
                          .catch((e) =>
                            pushToast({ kind: 'error', message: String(e) }),
                          )
                          .finally(() => setToolsBusy(null))
                      }}
                      onCopyRuntimeTrace={(text) => {
                        if (!text) return
                        void navigator.clipboard.writeText(text).then(
                          () => {
                            setLinkToast(t('ui.advanced.runtimeTraceCopied'))
                            window.setTimeout(() => setLinkToast(''), 2500)
                          },
                          () => setError('Clipboard unavailable'),
                        )
                      }}
                      hwidEnabled={hwidEnabled}
                      hwidSaving={hwidSaving}
                      onToggleHwid={(next) => {
                        if (hwidSaving) return
                        setHwidSaving(true)
                        // Optimistic flip so the toggle reflects user intent
                        // immediately; rolled back on backend error.
                        setHwidEnabled(next)
                        void SetHwidEnabled(next)
                          .then((prefs) => {
                            const raw = prefs?.privacy?.hwidEnabled
                            setHwidEnabled(raw === false ? false : true)
                          })
                          .catch((e) => {
                            setHwidEnabled(!next)
                            pushToast({ kind: 'error', message: String(e) })
                          })
                          .finally(() => setHwidSaving(false))
                      }}
                    />
                  </Suspense>
                ) : null}

                {screen === 'settings' ? (
                  <Suspense fallback={<PageSkeleton />}>
                    <SettingsPage
                      killSwitch={state?.killSwitch}
                      connected={state?.connection?.status === 'connected'}
                      theme={theme}
                      accent={customAccent}
                      onSetAccent={setCustomAccent}
                      lang={lang}
                      settings={{ ...settings, autoConnectOnStartup }}
                      autoConnectFromProvider={autoConnectFromProvider}
                      onlineLookups={onlineLookups}
                      onToggleOnlineLookups={(next) => {
                        const prev = onlineLookups
                        setOnlineLookups(next)
                        void SetOnlineLookupsEnabled(next)
                          .then((prefs) =>
                            setOnlineLookups(
                              prefs?.privacy?.onlineLookupsEnabled !== false,
                            ),
                          )
                          .catch((e) => {
                            setOnlineLookups(prev)
                            pushToast({ kind: 'error', message: String(e) })
                          })
                      }}
                      settingsBusy={settingsBusy}
                      trayAvailable={trayAvailable}
                      trayIconStyle={trayIconStyle}
                      onSetTrayIconStyle={(next) => {
                        // Optimistic; the backend echoes the normalized value back
                        // and the native tray re-reads prefs on its next tick.
                        setTrayIconStyle(next)
                        void SetTraySettings(
                          new main.TraySettings({ iconStyle: next }),
                        )
                          .then((prefs) => {
                            setTrayIconStyle(
                              String((prefs as any)?.tray?.iconStyle ?? ''),
                            )
                          })
                          .catch((e) => {
                            pushToast({ kind: 'error', message: String(e) })
                          })
                      }}
                      tunStackValue={tunStackValue}
                      tunPrefs={tunPrefs}
                      trafficPrefs={trafficPrefs}
                      allowLan={connectionPrefs.allowLan === true}
                      onSetAllowLan={(next) =>
                        void commitConnectionPrefs({ allowLan: next })
                      }
                      dnsIpv6={connectionPrefs.dnsIpv6 !== false}
                      onSetDnsIpv6={(next) =>
                        void commitConnectionPrefs({ dnsIpv6: next })
                      }
                      smartDns={connectionPrefs.smartDns === true}
                      onSetSmartDns={(next) =>
                        void commitConnectionPrefs({ smartDns: next })
                      }
                      mixedPort={connectionPrefs.mixedPort ?? 0}
                      runningMixedPort={Number(state?.core?.mixedPort) || 0}
                      onSetMixedPort={(next) =>
                        void commitConnectionPrefs({ mixedPort: next })
                      }
                      realityPrefs={realityPrefs}
                      onSetReality={(patch) => void commitRealityPrefs(patch)}
                      tunBanner={tunBanner}
                      onDismissBanner={() => setTunBanner('')}
                      state={state}
                      updateSnap={updateSnap}
                      error={error}
                      onBrowserOpen={(url) => BrowserOpenURL(url)}
                      onSetTheme={setTheme}
                      onSetLang={setLang}
                      onSetSetting={setSetting}
                      onSetUiPref={setUiPref}
                      onSetLaunchOnStartup={(next) => {
                        setSetting('launchOnStartup', next)
                        void (async () => {
                          try {
                            await SetLaunchOnStartupPreference(next)
                          } catch (e: any) {
                            setError(String(e))
                            setSetting('launchOnStartup', !next)
                          }
                        })()
                      }}
                      onInstallService={installService}
                      serviceInfo={serviceInfo}
                      onEnsureTun={ensureTun}
                      onShowTunModal={() => setShowTunModal(true)}
                      onOpenDesync={desyncModal.openManage}
                      onApplyDefaultAutoUpdate={() =>
                        void applyDefaultAutoUpdateToProfiles()
                      }
                      onRefreshAllSubs={() => void refreshAllSubscriptions()}
                      onExportDiagnostics={() => void exportDiagnosticsBundle()}
                      onClearCache={clearTempUiState}
                      onOpenResetModal={(mode) => setSettingsResetModal(mode)}
                      onCheckUpdates={() =>
                        void (async () => {
                          setError('')
                          try {
                            await runUpdateCheck()
                          } catch (e: any) {
                            setError(String(e))
                          }
                        })()
                      }
                      onApplyUpdate={() => void handleApplyUpdate(true)}
                      updateProgress={updateProgress}
                      appUpdateEnabled={appUpdateEnabled}
                      betaUpdates={updateSnap?.channel === 'beta'}
                      betaUpdatesBusy={updateChannelBusy}
                      onToggleBetaUpdates={(next: boolean) =>
                        void handleToggleBetaUpdates(next)
                      }
                      onToggleAppUpdate={(next: boolean) => {
                        setAppUpdateEnabled(next)
                        void SetAppAutoUpdateEnabled(next)
                          .then((prefs: any) => {
                            const raw = prefs?.appUpdate?.autoCheckEnabled
                            setAppUpdateEnabled(raw === false ? false : true)
                          })
                          .catch(() => setAppUpdateEnabled(!next))
                      }}
                      corpVpnEnabled={corpVpnEnabled}
                      onToggleCorpVpn={(next: boolean) => {
                        setCorpVpnEnabled(next)
                        void SetExperimentalSettings({
                          corpVpnEnabled: next,
                        } as any)
                          .then((prefs: any) => {
                            setCorpVpnEnabled(
                              prefs?.experimental?.corpVpnEnabled === true,
                            )
                          })
                          .catch(() => setCorpVpnEnabled(!next))
                      }}
                    />
                  </Suspense>
                ) : null}
              </motion.div>
            </ErrorBoundary>
          </main>
        </div>

        <OperatorModal
          branding={branding}
          activeProfile={activeProfile}
          deviceIdentity={deviceIdentity}
          appVersion={
            String(updateSnap?.currentVersion ?? '').trim() ||
            ((import.meta.env.VITE_APP_VERSION as string | undefined) ?? 'dev')
          }
          coreVersion={String(state?.core?.version ?? '')}
          serviceVersion={String(serviceInfo?.version ?? '')}
          lightUI={theme === 'light'}
          open={operatorModalOpen}
          onClose={() => setOperatorModalOpen(false)}
          onBrowserOpen={(url) => BrowserOpenURL(url)}
        />

        <ImportProfileModal
          open={importModalOpen}
          title={importModalTitle()}
          blurb={importModalBlurb()}
          mode={importMode}
          url={importUrl}
          name={importName}
          content={importContent}
          busy={importBusy}
          hidePaste={brandManifest?.hideLocalConfigs}
          onModeChange={setImportMode}
          onUrlChange={changeImportUrl}
          onNameChange={setImportName}
          onContentChange={setImportContent}
          onPasteFromClipboard={() => pasteFromClipboard()}
          onClose={closeImportModal}
          onSubmit={() => performImportAndClose()}
          desync={
            desyncAvailable
              ? {
                  checked: importDesync,
                  denied: importDesyncDenied,
                  checking: importDesyncChecking,
                  onChange: (next) => void changeImportDesync(next),
                }
              : undefined
          }
          onStartDesyncOnly={() => {
            closeImportModal()
            desyncModal.openOnboarding()
          }}
        />

        {desyncModal.view ? (
          <DesyncDialog
            view={desyncModal.view}
            connected={state?.connection?.status === 'connected'}
            mode={String(state?.mode?.current ?? '')}
            traffic={String(state?.traffic ?? '')}
            profiles={state?.profile?.profiles}
            refresh={refresh}
            onEnableTun={() => switchTraffic('tun')}
            onClose={desyncModal.close}
            onCreated={(name) => {
              dismissSpotlight()
              pushToast({
                kind: 'success',
                message: t('desync.onboarding.created', { name }),
              })
            }}
          />
        ) : null}

        <ProfileMergeModal
          target={profileMergeModal}
          value={mergeTemplateDraft}
          yamlError={mergeTemplateYamlErr}
          onChange={setMergeTemplateDraft}
          onResetScaffold={() => setMergeTemplateDraft(DEFAULT_MERGE_TEMPLATE)}
          onClose={() => setProfileMergeModal(null)}
          onSave={async (id) => {
            if (mergeTemplateYamlErr) return
            setError('')
            try {
              await SetProfileMergeTemplate(id, mergeTemplateDraft)
              setProfileMergeModal(null)
              setTunBanner(
                'Merge template saved. Reconnect if you are already connected.',
              )
            } catch (e: any) {
              setError(String(e))
            }
            await refresh()
          }}
        />

        <ProfileFileModal
          target={profileFileModal}
          path={profileFilePath}
          loadError={profileFileLoadErr}
          value={profileFileText}
          yamlError={profileFileYamlErr}
          onChange={setProfileFileText}
          onCopyPath={(path) => {
            if (path) {
              void navigator.clipboard.writeText(path)
              setTunBanner(t('ui.toasts.configPathCopied'))
            }
          }}
          onClose={() => setProfileFileModal(null)}
          onSave={async (id) => {
            if (profileFileYamlErr) return
            setError('')
            try {
              await WriteProfileConfig(id, profileFileText)
              setProfileFileModal(null)
              setTunBanner(
                'Config saved. Kabosu reapplies ports and secret on connect.',
              )
            } catch (e: any) {
              setError(String(e))
            }
            await refresh()
          }}
        />

        <ProfileProxyModal
          key={`pgm-${profileProxyModal?.id ?? 'closed'}`}
          target={profileProxyModal}
          profiles={state?.profile?.profiles}
          onClose={() => setProfileProxyModal(null)}
          onSaved={(banner) => {
            setProfileProxyModal(null)
            setTunBanner(banner)
            void refresh()
          }}
          onError={(msg) => setError(msg)}
        />
        <ProfileRulesModal
          key={`prm-${profileRulesModal?.id ?? 'closed'}`}
          target={profileRulesModal}
          profiles={state?.profile?.profiles}
          proxyGroups={state?.proxy?.groups}
          onClose={() => setProfileRulesModal(null)}
          onSaved={(banner) => {
            setProfileRulesModal(null)
            setTunBanner(banner)
            void refresh()
          }}
          onError={(msg) => setError(msg)}
        />
        <ProfileScriptModal
          key={`psm-${profileScriptModal?.id ?? 'closed'}`}
          target={profileScriptModal}
          profiles={state?.profile?.profiles}
          onClose={() => setProfileScriptModal(null)}
          onSaved={(banner) => {
            setProfileScriptModal(null)
            setTunBanner(banner)
            void refresh()
          }}
          onError={(msg) => setError(msg)}
        />
        <ProfileEditInfoModal
          target={profileEditInfo}
          name={profileEditName}
          url={profileEditUrl}
          desyncOnly={isDesyncOnlyProfile(
            state?.profile?.profiles?.find(
              (p: any) => p.id === profileEditInfo?.id,
            ),
          )}
          urlLocked={Boolean(
            state?.profile?.profiles?.find(
              (p: any) => p.id === profileEditInfo?.id,
            )?.panel?.shareLinksLocked,
          )}
          autoEnabled={profileEditAutoEnabled}
          autoInterval={profileEditAutoInterval}
          ageKey={profileEditAgeKey}
          onAgeKeyChange={setProfileEditAgeKey}
          onGenerateAgeKeyPair={async (kind) => {
            const pair = await GenerateAgeKeyPair(kind)
            return {
              publicKey: String(pair?.publicKey ?? ''),
              secretKey: String(pair?.secretKey ?? ''),
            }
          }}
          onDeriveAgePublicKey={async (secret) =>
            String((await DeriveAgePublicKey(secret)) ?? '')
          }
          onNameChange={setProfileEditName}
          onUrlChange={setProfileEditUrl}
          onAutoEnabledToggle={() => setProfileEditAutoEnabled((v) => !v)}
          onAutoIntervalChange={setProfileEditAutoInterval}
          onCopyUrl={(url) => {
            if (url) {
              void navigator.clipboard.writeText(url)
              setTunBanner(t('ui.toasts.urlCopied'))
            }
          }}
          onCopyName={(name) => {
            if (name) {
              void navigator.clipboard.writeText(name)
              setTunBanner(t('ui.toasts.nameCopied'))
            }
          }}
          onClose={() => setProfileEditInfo(null)}
          onSave={(id) => {
            void run(async () => {
              await UpdateProfileInfo(
                id,
                profileEditName.trim(),
                profileEditUrl.trim(),
              )
              await SetProfileAgeSecretKey(id, profileEditAgeKey.trim())
              const interval = Number(profileEditAutoInterval || '360')
              await SetProfileAutoUpdate(
                id,
                profileEditAutoEnabled,
                Number.isFinite(interval) && interval > 0 ? interval : 360,
              )
            })
            setProfileEditInfo(null)
          }}
        />

        <InstallConfigConfirmModal
          request={installConfigRequest}
          busy={installConfigBusy}
          onCancel={() => setInstallConfigRequest(null)}
          onConfirm={(req) => void confirmInstallConfig(req)}
        />

        <DeleteProfileModal
          target={deleteProfileModal}
          onClose={() => setDeleteProfileModal(null)}
          onConfirm={(id) => {
            setDeleteProfileModal(null)
            void run(() => DeleteProfile(id))
          }}
        />

        <SettingsResetModal
          mode={settingsResetModal}
          onClose={() => setSettingsResetModal(null)}
          onConfirm={(withProfiles) => void resetAppSettings(withProfiles)}
        />

        <ProfileContextMenu
          target={profileMenu}
          profile={
            profileMenu
              ? (state?.profile?.profiles?.find(
                  (x: any) => x.id === profileMenu.id,
                ) ?? null)
              : null
          }
          onUpdate={(id) => {
            setProfileMenu(null)
            void run(() => RefreshProfileSubscription(id))
          }}
          onEditInfo={(id, name, url) => {
            setProfileMenu(null)
            setProfileEditInfo({ id, name, url })
          }}
          onCopyUrl={(url) => {
            if (url) {
              void navigator.clipboard.writeText(url)
              setTunBanner(t('ui.toasts.urlCopied'))
            }
            setProfileMenu(null)
          }}
          onOpenRules={(id, name) => {
            setProfileMenu(null)
            setProfileRulesModal({ id, name })
          }}
          onDelete={(id, name) => {
            setProfileMenu(null)
            setDeleteProfileModal({ id, name })
          }}
          onOpenExtendConfig={(id, name) => {
            setProfileMenu(null)
            setProfileMergeModal({ id, name })
          }}
          onOpenProxyGroups={(id, name) => {
            setProfileMenu(null)
            setProfileProxyModal({ id, name })
          }}
          onOpenScript={(id, name) => {
            setProfileMenu(null)
            setProfileScriptModal({ id, name })
          }}
          onOpenEditFile={(id, name) => {
            setProfileMenu(null)
            setProfileFileModal({ id, name })
          }}
        />

        <TunSettingsModal
          panelStack={activeProfile?.panel?.networkStack}
          open={showTunModal}
          tunPrefs={tunPrefs}
          trafficPrefs={trafficPrefs}
          egressGuard={state?.egressGuard}
          tunDnsHijackDraft={tunDnsHijackDraft}
          tunMtuDraft={tunMtuDraft}
          tunDeviceDraft={tunDeviceDraft}
          tunPrefsSaving={tunPrefsSaving}
          onTunDnsHijackDraftChange={setTunDnsHijackDraft}
          onTunMtuDraftChange={setTunMtuDraft}
          onTunDeviceDraftChange={setTunDeviceDraft}
          onCommitTunPrefs={(patch, drafts) =>
            void commitTunPrefs(patch, drafts)
          }
          onCommitTrafficPrefs={(patch) => void commitTrafficPrefs(patch)}
          onClose={() => setShowTunModal(false)}
        />

        {spotlightOpen && hasAnyProfile ? (
          <SpotlightTour
            open={spotlightOpen}
            stepIndex={spotlightStep}
            onNext={() =>
              setSpotlightStep((s) =>
                Math.min(SPOTLIGHT_TOUR_STEP_COUNT - 1, s + 1),
              )
            }
            onPrev={() => setSpotlightStep((s) => Math.max(0, s - 1))}
            onSkip={dismissSpotlight}
          />
        ) : null}

        <ToastHub toasts={toasts} onDismiss={dismissToast} />
      </div>
    </MotionConfig>
  )
  return (
    <OnlineLookupsContext value={onlineLookups}>{view}</OnlineLookupsContext>
  )
}

export default App
