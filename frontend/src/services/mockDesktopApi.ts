import type {
  AppSettings,
  CommandResult,
  DesktopAppModel,
  ManagedWindowLogEntry,
  UserPoolStatus,
} from '../types'
import { normalizeSettings, type DesktopApi } from './desktopApi'
import { buildDesktopModel } from './runtimeAdapters'
import { loadRuntimeFixtureBundle } from './runtimeFixtureLoader'

const settingsStorageKey = 'discord-manager-ui-settings-v1'

function readStoredSettings(): AppSettings {
  const raw = window.localStorage.getItem(settingsStorageKey)
  if (!raw) {
    return normalizeSettings()
  }

  try {
    return normalizeSettings(JSON.parse(raw) as Partial<AppSettings>)
  } catch {
    return normalizeSettings()
  }
}

function writeStoredSettings(settings: AppSettings): void {
  window.localStorage.setItem(settingsStorageKey, JSON.stringify(settings))
}

async function buildModel(): Promise<DesktopAppModel> {
  const [fixtures, settings] = await Promise.all([
    loadRuntimeFixtureBundle(),
    Promise.resolve(readStoredSettings()),
  ])

  return {
    ...buildDesktopModel(fixtures, settings),
    history: {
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
    },
  }
}

function success(message: string): Promise<CommandResult> {
  return Promise.resolve({
    message,
    tone: 'info',
  })
}

export function createMockDesktopApi(): DesktopApi {
  return {
    loadModel: buildModel,
    reloadModel: buildModel,
    async saveSettings(settings: AppSettings): Promise<AppSettings> {
      const next = normalizeSettings(settings)
      writeStoredSettings(next)
      return next
    },
    startCollection: () => success('Start collection command queued.'),
    pauseCollection: () => success('Pause collection command queued.'),
    resumeCollection: () => success('Resume collection command queued.'),
    stopCollection: () => success('Stop collection command queued.'),
    retryFailedChannels: () => success('Retry failed channels command queued.'),
    createManagedProfileAndOpen: () => success('Managed device created and Chrome launch requested.'),
    openManagedChrome: () => success('Managed Chrome launch requested.'),
    refreshManagedChrome: () => success('Managed Chrome refresh requested.'),
    startManagedCollection: () => success('Managed device collection start requested.'),
    pauseManagedCollection: () => success('Managed device collection pause requested.'),
    retryManagedCollection: () => success('Managed device retry failed channels requested.'),
    stopManagedChrome: () => success('Managed Chrome stop requested.'),
    loadUserPoolStatus: async (): Promise<UserPoolStatus> => ({
      baseUrl: 'http://119.45.194.30:8080',
      remaining: 12,
      healthy: true,
      checkedAt: new Date().toISOString(),
    }),
    loadManagedWindowLogs: async (): Promise<ManagedWindowLogEntry[]> => [],
    refreshDiagnostics: () => success('Diagnostics refresh requested.'),
    hideWindowToTray: () => success('Window hidden to tray in prototype mode.'),
    showWindow: () => success('Main window restored.'),
    exitApplication: () =>
      success('Prototype exit simulated. Packaged desktop build will terminate the process.'),
  }
}
