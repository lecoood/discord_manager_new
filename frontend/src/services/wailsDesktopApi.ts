import { buildDesktopModel } from './runtimeAdapters'
import { normalizeSettings, type DesktopApi } from './desktopApi'
import type {
  AppSettings,
  HistoryOverview,
  ManagedWindowLogEntry,
  UserPoolStatus,
} from '../types'
import type { RuntimeFixtureBundle } from './runtimeFixtureLoader'

interface CommandResult {
  message: string
  tone: 'neutral' | 'positive' | 'warning' | 'critical' | 'info'
}

interface WailsAppBinding {
  LoadRuntimeFixtureBundle: () => Promise<RuntimeFixtureBundle>
  LoadRuntimeFixtureBundleLite?: () => Promise<RuntimeFixtureBundle>
  LoadHistoryOverview: () => Promise<HistoryOverview>
  LoadSettings: () => Promise<AppSettings>
  SaveSettings: (settings: AppSettings) => Promise<AppSettings>
  StartCollection: () => Promise<CommandResult>
  PauseCollection: () => Promise<CommandResult>
  ResumeCollection: () => Promise<CommandResult>
  StopCollection: () => Promise<CommandResult>
  RetryFailedChannels: () => Promise<CommandResult>
  CreateManagedProfileAndOpen: () => Promise<CommandResult>
  OpenManagedChrome: (deviceId: string) => Promise<CommandResult>
  RefreshManagedChrome: (deviceId: string) => Promise<CommandResult>
  StartManagedCollection: (deviceId: string) => Promise<CommandResult>
  PauseManagedCollection: (deviceId: string) => Promise<CommandResult>
  RetryManagedCollection: (deviceId: string) => Promise<CommandResult>
  StopManagedChrome: (deviceId: string) => Promise<CommandResult>
  LoadUserPoolStatus: () => Promise<UserPoolStatus>
  LoadManagedWindowLogs: (deviceId: string, limit: number) => Promise<ManagedWindowLogEntry[]>
  RefreshDiagnostics: () => Promise<CommandResult>
  HideWindowToTray: () => Promise<CommandResult>
  ShowWindow: () => Promise<CommandResult>
  ExitApplication: () => Promise<CommandResult>
}

function getWailsBinding(): WailsAppBinding | undefined {
  return window.go?.main?.App as unknown as WailsAppBinding | undefined
}

const emptyHistoryOverview: HistoryOverview = {
  available: false,
  databasePath: '',
  indexedRunCount: 0,
  indexedAccountCount: 0,
  indexedDeviceCount: 0,
  latestGuildCompleted: 0,
  latestGuildTotal: 0,
  latestChannelCompleted: 0,
  latestChannelFailed: 0,
  latestAccountIdentityId: '',
  latestAccountLabel: '',
  latestDeviceId: '',
  liveRuntimePresent: false,
  liveAccountIdentityId: '',
  liveAccountLabel: '',
  liveDeviceId: '',
  liveIndexed: false,
}

async function buildModelFromWails(
  binding: WailsAppBinding,
  includeHistory: boolean,
) {
  const [fixtures, settings, history] = await Promise.all([
    includeHistory || !binding.LoadRuntimeFixtureBundleLite
      ? binding.LoadRuntimeFixtureBundle()
      : binding.LoadRuntimeFixtureBundleLite(),
    binding.LoadSettings(),
    includeHistory ? binding.LoadHistoryOverview() : Promise.resolve(emptyHistoryOverview),
  ])

  return {
    ...buildDesktopModel(fixtures, normalizeSettings(settings)),
    history,
  }
}

export function hasWailsDesktopApi(): boolean {
  return Boolean(getWailsBinding())
}

export function createWailsDesktopApi(): DesktopApi {
  const binding = getWailsBinding()
  if (!binding) {
    throw new Error('Wails desktop bindings are not available.')
  }

  return {
    loadModel: () => buildModelFromWails(binding, true),
    reloadModel: () => buildModelFromWails(binding, false),
    saveSettings: async (settings: AppSettings) =>
      normalizeSettings(await binding.SaveSettings(settings)),
    startCollection: () => binding.StartCollection(),
    pauseCollection: () => binding.PauseCollection(),
    resumeCollection: () => binding.ResumeCollection(),
    stopCollection: () => binding.StopCollection(),
    retryFailedChannels: () => binding.RetryFailedChannels(),
    createManagedProfileAndOpen: () => binding.CreateManagedProfileAndOpen(),
    openManagedChrome: (deviceId: string) => binding.OpenManagedChrome(deviceId),
    refreshManagedChrome: (deviceId: string) => binding.RefreshManagedChrome(deviceId),
    startManagedCollection: (deviceId: string) => binding.StartManagedCollection(deviceId),
    pauseManagedCollection: (deviceId: string) => binding.PauseManagedCollection(deviceId),
    retryManagedCollection: (deviceId: string) => binding.RetryManagedCollection(deviceId),
    stopManagedChrome: (deviceId: string) => binding.StopManagedChrome(deviceId),
    loadUserPoolStatus: () => binding.LoadUserPoolStatus(),
    loadManagedWindowLogs: (deviceId: string, limit: number) =>
      binding.LoadManagedWindowLogs(deviceId, limit),
    refreshDiagnostics: () => binding.RefreshDiagnostics(),
    hideWindowToTray: () => binding.HideWindowToTray(),
    showWindow: () => binding.ShowWindow(),
    exitApplication: () => binding.ExitApplication(),
  }
}
