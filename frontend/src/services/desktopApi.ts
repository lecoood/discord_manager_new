import type {
  AppLocale,
  AppSettings,
  CommandResult,
  DesktopAppModel,
  ManagedWindowLogEntry,
  UserPoolStatus,
} from '../types'

export interface DesktopApi {
  loadModel(): Promise<DesktopAppModel>
  reloadModel(): Promise<DesktopAppModel>
  saveSettings(settings: AppSettings): Promise<AppSettings>
  startCollection(): Promise<CommandResult>
  pauseCollection(): Promise<CommandResult>
  resumeCollection(): Promise<CommandResult>
  stopCollection(): Promise<CommandResult>
  retryFailedChannels(): Promise<CommandResult>
  createManagedProfileAndOpen(): Promise<CommandResult>
  openManagedChrome(deviceId: string): Promise<CommandResult>
  refreshManagedChrome(deviceId: string): Promise<CommandResult>
  startManagedCollection(deviceId: string): Promise<CommandResult>
  pauseManagedCollection(deviceId: string): Promise<CommandResult>
  retryManagedCollection(deviceId: string): Promise<CommandResult>
  stopManagedChrome(deviceId: string): Promise<CommandResult>
  loadUserPoolStatus(): Promise<UserPoolStatus>
  loadManagedWindowLogs(deviceId: string, limit: number): Promise<ManagedWindowLogEntry[]>
  refreshDiagnostics(): Promise<CommandResult>
  hideWindowToTray(): Promise<CommandResult>
  showWindow(): Promise<CommandResult>
  exitApplication(): Promise<CommandResult>
}

export const defaultSettings: AppSettings = {
  proxy: {
    localProxyPort: 2024,
    upstreamProxy: 'http://127.0.0.1:7897',
    connectTimeoutSeconds: 30,
  },
  chrome: {
    chromePath: 'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe',
    profileRoot: 'data\\chrome',
    extraArgs:
      '--remote-debugging-port=auto --proxy-server=127.0.0.1:2024 --window-position=1,1',
  },
  backend: {
    baseUrl: 'http://127.0.0.1:18080',
    loginPath: '/api/v1/auth/login',
    membersPath: '/api/v1/members/batches',
  },
  collection: {
    observationMode: false,
    onlyLargestChannelPerGuild: false,
    retryFailedChannels: true,
    maxChannelRetries: 3,
  },
  certificate: {
    autoInstall: true,
    installScope: 'CurrentUser/ROOT',
  },
  desktopBehavior: {
    closeBehavior: 'tray',
    exitConfirmWhileCollecting: true,
  },
  logging: {
    storageRoot: '%LocalAppData%\\DiscordManager',
    retentionDays: 14,
    logLevel: 'info',
  },
  ui: {
    language: 'zh-CN',
  },
}

export function normalizeSettings(settings?: Partial<AppSettings> | null): AppSettings {
  return {
    ...defaultSettings,
    ...settings,
    proxy: {
      ...defaultSettings.proxy,
      ...settings?.proxy,
    },
    chrome: {
      ...defaultSettings.chrome,
      ...settings?.chrome,
    },
    backend: {
      ...defaultSettings.backend,
      ...settings?.backend,
    },
    collection: {
      ...defaultSettings.collection,
      ...settings?.collection,
    },
    certificate: {
      ...defaultSettings.certificate,
      ...settings?.certificate,
    },
    desktopBehavior: {
      ...defaultSettings.desktopBehavior,
      ...settings?.desktopBehavior,
    },
    logging: {
      ...defaultSettings.logging,
      ...settings?.logging,
    },
    ui: {
      ...defaultSettings.ui,
      ...settings?.ui,
    },
  }
}

function validationText(locale: AppLocale, zhCN: string, enUS: string): string {
  return locale === 'zh-CN' ? zhCN : enUS
}

export function validateSettings(
  settings: AppSettings,
  locale: AppLocale = 'zh-CN',
): string[] {
  const errors: string[] = []

  if (settings.proxy.localProxyPort <= 0) {
    errors.push(validationText(locale, '本地代理端口必须大于 0。', 'Local proxy port must be greater than 0.'))
  }

  if (settings.proxy.connectTimeoutSeconds <= 0) {
    errors.push(validationText(locale, '代理超时必须大于 0 秒。', 'Proxy timeout must be greater than 0 seconds.'))
  }

  if (!settings.chrome.chromePath.trim()) {
    errors.push(validationText(locale, '必须填写 Chrome 路径。', 'Chrome path is required.'))
  }

  if (!settings.backend.baseUrl.trim()) {
    errors.push(validationText(locale, '必须填写后端基础 URL。', 'Backend base URL is required.'))
  }

  if (settings.collection.maxChannelRetries < 0) {
    errors.push(validationText(locale, '频道最大重试次数不能为负数。', 'Max channel retries cannot be negative.'))
  }

  if (settings.logging.retentionDays <= 0) {
    errors.push(validationText(locale, '保留天数必须大于 0。', 'Retention days must be greater than 0.'))
  }

  return errors
}
