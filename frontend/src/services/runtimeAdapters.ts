import {
  formatDateTime,
  formatDurationBetween,
  formatRanges,
  maskEmail,
  maskPhone,
  titleFromPhase,
} from '../lib/format'
import { parseMemberResults } from './memberResults'
import type {
  AppStateLabel,
  AppLocale,
  AppOverview,
  AppSettings,
  ChannelCollectionTask,
  CollectionRunSummaryView,
  DesktopAppModel,
  DiagnosticItem,
  DiscordAccountSummary,
  EnvironmentDiagnostics,
  GuildCollectionSummary,
  LogEntry,
  RunStateLabel,
  Tone,
} from '../types'

interface RuntimeFixtureBundle {
  runSummary: string
  collectionProgress: string
  collectionTargetResolution: string
  collectionChannelAttempts: string
  collectionPaging: string
  browserInstance: string
  currentUser: string
  sessionDiagnostics: string
  gatewayDiagnostics: string
  backendDiagnostics: string
  uploadQueueStatus: string
  guilds: string
  memberResults: string
  managedProfiles: string
}

interface RawRange {
  start: number
  end: number
  items_count?: number
  extracted_members?: number
}

interface RawRunSummary {
  updated_at?: string
  started_at?: string
  finished_at?: string
  running?: boolean
  guild_total?: number
  guild_completed?: number
  guild_skipped?: number
  guild_failed?: number
  channel_total?: number
  channel_attempted?: number
  channel_completed?: number
  channel_failed?: number
  recovery_count?: number
  member_pages_confirmed?: number
  maintenance_packets_seen?: number
  tail_pages_confirmed?: number
  last_error?: string
}

interface RawProgress {
  updated_at?: string
  running?: boolean
  run_status?: string
  observation_mode?: boolean
  current_guild_id?: string
  current_guild_name?: string
  current_guild_channel_total?: number
  current_guild_channel_index?: number
  current_child_channel_id?: string
  current_child_channel_name?: string
  phase?: string
  guild_phase?: string
  channel_phase?: string
  effective_proxy_port?: number
  effective_debug_port?: number
  current_channel_attempt?: number
  last_event_type?: string
  last_completed_at?: string
  last_success_at?: string
  last_error?: string
  member_pages_confirmed?: number
  maintenance_count?: number
  stall_count?: number
  current_range_start?: number
  current_range_end?: number
  current_base_range_start?: number
  current_base_range_end?: number
  current_online_count?: number
  next_page_delay_ms?: number
  next_channel_delay_ms?: number
  degraded_reason?: string
  last_subscription_ranges?: RawRange[]
  last_effective_update_ranges?: RawRange[]
}

interface RawResolution {
  observed_at?: string
  guild_id: string
  guild_name?: string
  eligible_total?: number
  selected_channel_id?: string
  selected_channel_name?: string
  selected_by_rules_channel?: boolean
  status?: string
  last_error?: string
}

interface RawAttempt {
  observed_at?: string
  guild_id: string
  guild_name?: string
  channel_id: string
  channel_name?: string
  queue_index?: number
  queue_total?: number
  attempt?: number
  result?: string
  failure_reason?: string
  first_valid_signal_at?: string
  members_observed?: number
  member_pages?: number
  maintenance_count?: number
  stall_count?: number
  last_range_start?: number
  last_range_end?: number
  duration_ms?: number
}

interface RawPaging {
  observed_at?: string
  guild_id: string
  child_channel_id: string
  child_channel_name?: string
  phase?: string
  trigger?: string
  reason?: string
  requested_ranges?: RawRange[]
  observed_ranges?: RawRange[]
}

interface RawBrowser {
  path?: string
  debug_port?: number
  profile_dir?: string
  proxy_server?: string
  upstream_proxy?: string
  effective_proxy_port?: number
  pid?: number
  started_at?: string
  stopped_at?: string
  window_count?: number
}

interface RawUser {
  id?: string
  username?: string
  global_name?: string
  avatar?: string
  email?: string
  phone?: string
  locale?: string
}

interface RawManagedProfile {
  device_id: string
  display_name?: string
  account_identity_id?: string
  account_label?: string
  account_session_id?: string
  latest_run_id?: string
  debug_port?: number
  proxy_listen_port?: number
  profile_dir?: string
  runtime_root?: string
  debug_api_listen?: string
  chrome_path?: string
  created_at?: string
  last_opened_at?: string
  last_seen_alive_at?: string
  last_closed_at?: string
  last_error?: string
  is_online?: boolean
  runtime_mode?: string
  chrome_pid?: number
  proxy_server?: string
  upstream_proxy?: string
  started_at?: string
  stopped_at?: string
  discord_user_id?: string
  username?: string
  global_name?: string
  avatar?: string
  locale?: string
  email?: string
  phone?: string
  session_ready?: boolean
  observation_mode?: boolean
  run_status?: string
  guild_count?: number
  channel_count?: number
  last_activity_at?: string
  is_primary?: boolean
}

interface RawSessionDiagnostics {
  updated_at?: string
  ready?: boolean
  has_context?: boolean
  current_page_url?: string
  current_pathname?: string
  parsed_guild_id?: string
  parsed_channel_id?: string
  has_authorization?: boolean
  has_x_super_properties?: boolean
  last_http_event_at?: string
  last_cdp_update_at?: string
}

interface RawGatewayDiagnostics {
  updated_at?: string
  session_status?: string
  reconnect_count?: number
  total_events?: number
  relevant_payload_count?: number
  total_members_emitted?: number
  guild_catalog_count?: number
  active_gateway_url?: string
  last_member_list_update_at?: string
}

interface RawOperation {
  time?: string
  operation?: string
  url?: string
  success?: boolean
  response_status_code?: number
  data_count?: number
  member_id?: string
  username?: string
  error?: string
}

interface RawBackendDiagnostics {
  updated_at?: string
  last_login?: RawOperation
  last_anchor_upload?: RawOperation
  last_customer_upload?: RawOperation
}

interface RawUploadQueueStatus {
  updated_at?: string
  pending_count?: number
  failed_count?: number
  last_success_at?: string
  last_error?: string
  degraded?: boolean
}

interface RawGuild {
  id: string
  name?: string
}

const emptyHistory = {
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

function text(locale: AppLocale, zhCN: string, enUS: string): string {
  return locale === 'zh-CN' ? zhCN : enUS
}

function resolveLocale(settings: AppSettings): AppLocale {
  return settings.ui.language === 'en-US' ? 'en-US' : 'zh-CN'
}

function unknownLabel(locale: AppLocale): string {
  return text(locale, '未知', 'Unknown')
}

function notReportedLabel(locale: AppLocale): string {
  return text(locale, '未上报', 'Not Reported')
}

function pendingLabel(locale: AppLocale): string {
  return text(locale, '待开始', 'Pending')
}

function unassignedLabel(locale: AppLocale): string {
  return text(locale, '未分配', 'Unassigned')
}

function notCompletedLabel(locale: AppLocale): string {
  return text(locale, '未完成', 'Not Completed')
}

function currentPhaseValue(progress: RawProgress): string {
  return progress.phase || progress.channel_phase || progress.guild_phase || 'idle'
}

function phaseLabel(value: string | undefined, locale: AppLocale): string {
  switch (value) {
    case 'guild_resolve':
      return text(locale, 'Guild 解析', 'Guild Resolve')
    case 'channel_collect':
      return text(locale, '频道采集', 'Channel Collect')
    case 'retry_failed':
      return text(locale, '失败重试', 'Retry Failed')
    case 'paused':
      return text(locale, '已暂停', 'Paused')
    case 'stopped':
      return text(locale, '已停止', 'Stopped')
    case 'observation':
      return text(locale, '观察模式', 'Observation Mode')
    default:
      return titleFromPhase(value)
  }
}

function isCollectBootingStatus(value: string | undefined): boolean {
  switch (value) {
    case 'starting':
    case 'proxy_ready':
    case 'browser_ready':
    case 'bootstrapping':
    case 'session_ready':
    case 'retrying':
      return true
    default:
      return false
  }
}

function hasKnownAccount(currentUser: RawUser): boolean {
  return Boolean(currentUser.id && currentUser.username)
}

function browserWasStarted(browser: RawBrowser): boolean {
  return Boolean(browser.started_at || browser.pid)
}

function browserRunning(browser: RawBrowser): boolean {
  return Boolean(browser.pid && !browser.stopped_at)
}

function activeProxyPort(progress: RawProgress, browser: RawBrowser): number {
  return progress.effective_proxy_port || browser.effective_proxy_port || 0
}

function getRunState(progress: RawProgress): RunStateLabel {
  if (progress.observation_mode) {
    return 'idle'
  }

  switch (progress.run_status) {
    case 'completed':
      return 'completed'
    case 'failed':
      return 'failed'
    case 'paused':
      return 'paused'
    case 'stopped':
      return 'stopped'
    default:
      return progress.running || isCollectBootingStatus(progress.run_status)
        ? 'active'
        : 'idle'
  }
}

function getAppState(progress: RawProgress): AppStateLabel {
  if (progress.observation_mode) {
    return 'observation'
  }

  switch (progress.run_status) {
    case 'completed':
      return 'completed'
    case 'failed':
      return 'error'
    case 'paused':
      return 'paused'
    case 'stopped':
      return 'idle'
    default:
      return progress.running || isCollectBootingStatus(progress.run_status)
        ? 'collecting'
        : 'ready'
  }
}

function getSummaryLabel(
  appState: AppStateLabel,
  runState: RunStateLabel,
  locale: AppLocale,
): string {
  switch (appState) {
    case 'completed':
      return text(locale, '已完成', 'Completed')
    case 'collecting':
      return text(locale, '采集中', 'Collecting')
    case 'paused':
      return text(locale, '已暂停', 'Paused')
    case 'observation':
      return text(locale, '观察模式', 'Observation Mode')
    case 'error':
      return text(locale, '失败', 'Failed')
    case 'idle':
      return text(locale, '已停止', 'Stopped')
    default:
      return runState === 'stopped'
        ? text(locale, '已停止', 'Stopped')
        : text(locale, '就绪', 'Ready')
  }
}

function parseJson<T>(input: string, fallback: T): T {
  try {
    return JSON.parse(input) as T
  } catch {
    return fallback
  }
}

function parseNdjson<T>(input: string): T[] {
  return input
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter(Boolean)
    .map((line) => {
      try {
        return JSON.parse(line) as T
      } catch {
        return undefined
      }
    })
    .filter((item): item is T => item !== undefined)
}

function groupBy<T>(
  items: T[],
  keyBuilder: (item: T) => string,
): Map<string, T[]> {
  const groups = new Map<string, T[]>()

  items.forEach((item) => {
    const key = keyBuilder(item)
    const current = groups.get(key) ?? []
    current.push(item)
    groups.set(key, current)
  })

  return groups
}

function maxNumber(...values: Array<number | undefined>): number {
  return values.reduce((maxValue, current) => {
    const nextValue = current ?? 0
    return nextValue > maxValue ? nextValue : maxValue
  }, 0)
}

function configuredLocalProxy(settings: AppSettings): string {
  return `127.0.0.1:${settings.proxy.localProxyPort}`
}

function latestOperation(backend: RawBackendDiagnostics): RawOperation | undefined {
  return backend.last_customer_upload || backend.last_anchor_upload || backend.last_login
}

function backendState(
  backend: RawBackendDiagnostics,
  locale: AppLocale,
): { label: string; tone: Tone } {
  const latest = latestOperation(backend)
  if (!latest) {
    return {
      label: unknownLabel(locale),
      tone: 'neutral',
    }
  }
  if (latest.success) {
    return {
      label: text(locale, '健康', 'Healthy'),
      tone: 'positive',
    }
  }
  return {
    label: text(locale, '需关注', 'Needs Attention'),
    tone: 'warning',
  }
}

function gatewayTone(status: string | undefined): Tone {
  switch (status) {
    case 'ready':
      return 'positive'
    case 'connecting':
    case 'recovering':
      return 'info'
    case 'disconnected':
      return 'warning'
    case 'idle':
    default:
      return 'neutral'
  }
}

function activeAccountCount(accounts: DiscordAccountSummary[]): number {
  const identities = new Set<string>()

  accounts.forEach((account) => {
    if (!account.discordUserId && !account.isOnline) {
      return
    }

    identities.add(
      account.accountIdentityId || account.discordUserId || account.deviceId,
    )
  })

  return identities.size
}

function getOverview(
  runSummary: RawRunSummary,
  progress: RawProgress,
  finalCollectedMembers: number,
  settings: AppSettings,
  browser: RawBrowser,
  gateway: RawGatewayDiagnostics,
  backend: RawBackendDiagnostics,
  discoveredGuildCount: number,
  accounts: DiscordAccountSummary[],
): AppOverview {
  const locale = resolveLocale(settings)
  const runState = getRunState(progress)
  const appState = getAppState(progress)
  const proxyPort = activeProxyPort(progress, browser)
  const backendHealth = backendState(backend, locale)

  return {
    appState,
    runState,
    proxyState:
      proxyPort > 0
        ? `${text(locale, '本地', 'Local')} ${proxyPort}`
        : `${text(locale, '本地', 'Local')} ${settings.proxy.localProxyPort}`,
    certificateState: unknownLabel(locale),
    gatewayState: gateway.session_status || progress.last_event_type || unknownLabel(locale),
    backendState: backendHealth.label,
    activeAccountCount: activeAccountCount(accounts),
    discoveredGuildCount: maxNumber(discoveredGuildCount, runSummary.guild_total),
    discoveredChannelCount: runSummary.channel_total ?? 0,
    completedChannelCount: runSummary.channel_completed ?? 0,
    failedChannelCount: runSummary.channel_failed ?? 0,
    finalCollectedMembers,
    memberPagesConfirmed: runSummary.member_pages_confirmed ?? 0,
    maintenancePacketsSeen: runSummary.maintenance_packets_seen ?? 0,
    recoveryCount: runSummary.recovery_count ?? 0,
    activeGuildName:
      progress.current_guild_name || progress.current_guild_id || unassignedLabel(locale),
    activeChannelName: progress.current_child_channel_name || unassignedLabel(locale),
    currentPhase: currentPhaseValue(progress),
    currentPhaseLabel: phaseLabel(currentPhaseValue(progress), locale),
    startedAt: runSummary.started_at,
    lastSuccessAt: progress.last_success_at,
    updatedAt:
      progress.updated_at ||
      runSummary.updated_at ||
      gateway.updated_at ||
      backend.updated_at ||
      '',
    lastErrorSummary: progress.last_error || runSummary.last_error,
    observationMode: Boolean(progress.observation_mode),
    summaryLabel: getSummaryLabel(appState, runState, locale),
  }
}

function accountTaskState(
  currentUser: RawUser,
  browser: RawBrowser,
  session: RawSessionDiagnostics,
  runSummary: RawRunSummary,
  progress: RawProgress,
  locale: AppLocale,
): string {
  if (!browserRunning(browser)) {
    if (browserWasStarted(browser)) {
      return text(locale, '已停止', 'Stopped')
    }
    return text(locale, '未运行', 'Not Running')
  }

  if (!hasKnownAccount(currentUser)) {
    return text(locale, '等待登录', 'Waiting for Login')
  }

  if (progress.observation_mode) {
    return text(locale, '观察模式', 'Observation Mode')
  }

  if (progress.running) {
    return text(locale, '采集中', 'Collecting')
  }

  switch (progress.run_status) {
    case 'paused':
      return text(locale, '已暂停', 'Paused')
    case 'completed':
      return text(locale, '运行完成', 'Run Complete')
    case 'failed':
      return text(locale, '运行失败', 'Run Failed')
    case 'stopped':
      return text(locale, '已停止', 'Stopped')
    default:
      if (isCollectBootingStatus(progress.run_status) || runSummary.running) {
        return text(locale, '运行中', 'Runtime Active')
      }
      if (session.ready) {
        return text(locale, '会话就绪', 'Session Ready')
      }
      return text(locale, '空闲', 'Idle')
  }
}

function accountCollectionActive(
  runtimeMode: string | undefined,
  runStatus: string | undefined,
  observationMode: boolean | undefined,
): boolean {
  if (observationMode || runtimeMode !== 'collect') {
    return false
  }
  return !['paused', 'completed', 'failed', 'stopped'].includes(runStatus || '')
}

function getAccounts(
  currentUser: RawUser,
  browser: RawBrowser,
  session: RawSessionDiagnostics,
  runSummary: RawRunSummary,
  progress: RawProgress,
  settings: AppSettings,
  discoveredGuildCount: number,
): DiscordAccountSummary[] {
  const locale = resolveLocale(settings)
  if (!browserWasStarted(browser) && !hasKnownAccount(currentUser)) {
    return []
  }

  const knownAccount = hasKnownAccount(currentUser)
  const avatarUrl =
    knownAccount && currentUser.avatar
      ? `https://cdn.discordapp.com/avatars/${currentUser.id}/${currentUser.avatar}.png?size=256`
      : ''

  return [
    {
      id: 'managed-browser-1',
      deviceId: 'managed-browser-1',
      deviceLabel: text(locale, '托管设备', 'Managed Device'),
      accountIdentityId: currentUser.id || '',
      accountLabel:
        currentUser.global_name || currentUser.username || currentUser.id || '',
      accountSessionId: '',
      latestRunId:
        runSummary.started_at || runSummary.updated_at || browser.started_at || '',
      discordUserId: currentUser.id || '',
      username:
        currentUser.username || text(locale, '未登录', 'Not Signed In'),
      globalName:
        currentUser.global_name ||
        currentUser.username ||
        text(locale, '托管 Chrome', 'Managed Chrome'),
      avatarUrl,
      loginState:
        knownAccount && session.ready
          ? 'ready'
          : browserRunning(browser)
            ? 'waiting'
            : 'offline',
      readinessLabel:
        knownAccount && session.ready
          ? text(locale, '会话就绪', 'Session Ready')
          : browserRunning(browser)
            ? text(locale, '等待登录', 'Waiting for Login')
            : text(locale, '未运行', 'Not Running'),
      currentTaskState: accountTaskState(
        currentUser,
        browser,
        session,
        runSummary,
        progress,
        locale,
      ),
      isOnline: browserRunning(browser),
      runtimeMode: progress.observation_mode ? 'observation' : progress.run_status || 'offline',
      runStatus: progress.run_status || '',
      observationMode: Boolean(progress.observation_mode),
      sessionReady: Boolean(session.ready),
      collectionActive: Boolean(
        !progress.observation_mode &&
          (progress.running || isCollectBootingStatus(progress.run_status)),
      ),
      isPrimary: true,
      chromePid: browser.pid ?? 0,
      debugPort: browser.debug_port ?? 0,
      proxyListenPort: activeProxyPort(progress, browser),
      debugApiListen: '',
      runtimeRoot: '',
      profileDirectory: browser.profile_dir || '',
      chromePath: browser.path || settings.chrome.chromePath,
      proxyServer: browser.proxy_server || configuredLocalProxy(settings),
      upstreamProxy: browser.upstream_proxy || settings.proxy.upstreamProxy,
      guildCount: maxNumber(discoveredGuildCount, runSummary.guild_total),
      channelCount: runSummary.channel_total ?? 0,
      startedAt: browser.started_at,
      lastOpenedAt: browser.started_at,
      lastSeenAliveAt:
        session.last_http_event_at ||
        session.last_cdp_update_at ||
        session.updated_at ||
        browser.started_at,
      lastClosedAt: browser.stopped_at,
      lastActivityAt:
        session.last_http_event_at ||
        session.last_cdp_update_at ||
        session.updated_at ||
        browser.started_at,
      lastError: progress.last_error || runSummary.last_error,
      emailMasked: maskEmail(currentUser.email),
      phoneMasked: maskPhone(currentUser.phone),
      locale: currentUser.locale,
    },
  ]
}

function getManagedAccounts(
  managedProfiles: RawManagedProfile[],
  currentUser: RawUser,
  browser: RawBrowser,
  session: RawSessionDiagnostics,
  runSummary: RawRunSummary,
  progress: RawProgress,
  settings: AppSettings,
  discoveredGuildCount: number,
): DiscordAccountSummary[] {
  const locale = resolveLocale(settings)

  if (managedProfiles.length === 0) {
    return getAccounts(
      currentUser,
      browser,
      session,
      runSummary,
      progress,
      settings,
      discoveredGuildCount,
    ).map((account) => ({
      ...account,
      deviceId: account.id,
      deviceLabel: account.globalName,
      isOnline: account.loginState !== 'offline',
      runtimeMode:
        progress.observation_mode ? 'observation' : progress.run_status || 'offline',
      isPrimary: true,
      lastOpenedAt: account.startedAt,
      lastSeenAliveAt: account.lastActivityAt,
      lastClosedAt: undefined,
      lastError: progress.last_error || runSummary.last_error,
    }))
  }

  const accounts = managedProfiles.map((profile) => {
    const knownAccount = Boolean(profile.discord_user_id && profile.username)
    const isOnline = Boolean(profile.is_online)
    const avatarUrl =
      knownAccount && profile.avatar
        ? `https://cdn.discordapp.com/avatars/${profile.discord_user_id}/${profile.avatar}.png?size=256`
        : ''

    let currentTaskState = text(locale, '空闲', 'Idle')
    if (!isOnline) {
      currentTaskState = profile.last_closed_at
        ? text(locale, '已停止', 'Stopped')
        : text(locale, '未运行', 'Not Running')
    } else if (!knownAccount) {
      currentTaskState = text(locale, '等待登录', 'Waiting for Login')
    } else if (profile.observation_mode || profile.runtime_mode === 'observation') {
      currentTaskState = text(locale, '观察模式', 'Observation Mode')
    } else if (profile.run_status === 'paused') {
      currentTaskState = text(locale, '已暂停', 'Paused')
    } else if (profile.run_status === 'completed') {
      currentTaskState = text(locale, '运行完成', 'Run Complete')
    } else if (profile.run_status === 'failed') {
      currentTaskState = text(locale, '运行失败', 'Run Failed')
    } else if (profile.run_status === 'stopped') {
      currentTaskState = text(locale, '已停止', 'Stopped')
    } else if (profile.runtime_mode === 'collect') {
      currentTaskState = text(locale, '采集中', 'Collecting')
    } else if (profile.session_ready) {
      currentTaskState = text(locale, '会话就绪', 'Session Ready')
    } else {
      currentTaskState = text(locale, '运行中', 'Runtime Active')
    }

    return {
      id: profile.device_id,
      deviceId: profile.device_id,
      deviceLabel: profile.display_name || `Device ${profile.debug_port ?? 0}`,
      accountIdentityId:
        profile.account_identity_id || profile.discord_user_id || '',
      accountLabel:
        profile.account_label ||
        profile.global_name ||
        profile.username ||
        profile.discord_user_id ||
        '',
      accountSessionId: profile.account_session_id || '',
      latestRunId: profile.latest_run_id || '',
      discordUserId: profile.discord_user_id || '',
      username: profile.username || text(locale, '未登录', 'Not Signed In'),
      globalName:
        profile.global_name ||
        profile.username ||
        profile.display_name ||
        text(locale, '托管设备', 'Managed Device'),
      avatarUrl,
      loginState:
        knownAccount && profile.session_ready
          ? 'ready'
          : isOnline
            ? 'waiting'
            : 'offline',
      readinessLabel:
        knownAccount && profile.session_ready
          ? text(locale, '会话就绪', 'Session Ready')
          : isOnline
            ? text(locale, '等待登录', 'Waiting for Login')
            : text(locale, '未运行', 'Not Running'),
      currentTaskState,
      isOnline,
      runtimeMode: profile.runtime_mode || (isOnline ? 'observation' : 'offline'),
      runStatus: profile.run_status || '',
      observationMode: Boolean(profile.observation_mode),
      sessionReady: Boolean(profile.session_ready),
      collectionActive: accountCollectionActive(
        profile.runtime_mode,
        profile.run_status,
        profile.observation_mode,
      ),
      isPrimary: Boolean(profile.is_primary),
      chromePid: profile.chrome_pid ?? 0,
      debugPort: profile.debug_port ?? 0,
      proxyListenPort: profile.proxy_listen_port ?? 0,
      debugApiListen: profile.debug_api_listen || '',
      runtimeRoot: profile.runtime_root || '',
      profileDirectory: profile.profile_dir || '',
      chromePath: profile.chrome_path || settings.chrome.chromePath,
      proxyServer:
        profile.proxy_server ||
        (profile.proxy_listen_port ? `127.0.0.1:${profile.proxy_listen_port}` : configuredLocalProxy(settings)),
      upstreamProxy: profile.upstream_proxy || settings.proxy.upstreamProxy,
      guildCount: maxNumber(
        profile.guild_count,
        profile.is_primary ? discoveredGuildCount : 0,
      ),
      channelCount: profile.channel_count ?? 0,
      startedAt: profile.started_at,
      lastOpenedAt: profile.last_opened_at,
      lastSeenAliveAt: profile.last_seen_alive_at,
      lastClosedAt: profile.last_closed_at,
      lastActivityAt:
        profile.last_activity_at ||
        profile.last_seen_alive_at ||
        profile.last_opened_at ||
        profile.started_at,
      lastError: profile.last_error,
      emailMasked: maskEmail(profile.email),
      phoneMasked: maskPhone(profile.phone),
      locale: profile.locale,
    }
  })

  return accounts.sort((left, right) => {
    if (left.isPrimary !== right.isPrimary) {
      return left.isPrimary ? -1 : 1
    }
    if (left.isOnline !== right.isOnline) {
      return left.isOnline ? -1 : 1
    }
    const leftTime = left.lastOpenedAt || left.lastActivityAt || ''
    const rightTime = right.lastOpenedAt || right.lastActivityAt || ''
    if (leftTime !== rightTime) {
      return rightTime.localeCompare(leftTime)
    }
    return left.debugPort - right.debugPort
  })
}

function determineGuildStatus(
  successCount: number,
  failureCount: number,
  pendingChannels: number,
  currentGuildActive: boolean,
  progress: RawProgress,
  locale: AppLocale,
): { judgment: string; tone: Tone } {
  if (currentGuildActive) {
    if (progress.run_status === 'paused') {
      return {
        judgment: text(locale, '已暂停', 'Paused'),
        tone: 'warning',
      }
    }
    if (progress.phase === 'guild_resolve' || progress.guild_phase === 'target_resolving') {
      return {
        judgment: text(locale, '解析中', 'Resolving'),
        tone: 'info',
      }
    }
    return {
      judgment: text(locale, '进行中', 'In Progress'),
      tone: 'info',
    }
  }

  if (successCount > 0 && failureCount === 0 && pendingChannels === 0) {
    return {
      judgment: text(locale, '完成', 'Complete'),
      tone: 'positive',
    }
  }

  if (successCount > 0 && failureCount > 0) {
    return {
      judgment: text(locale, '部分完成', 'Partial Complete'),
      tone: 'warning',
    }
  }

  if (failureCount > 0 && pendingChannels > 0) {
    return {
      judgment: text(locale, '重试中', 'Retrying'),
      tone: 'warning',
    }
  }

  if (failureCount > 0) {
    return {
      judgment: text(locale, '失败', 'Failed'),
      tone: 'critical',
    }
  }

  if (pendingChannels > 0) {
    return {
      judgment: pendingLabel(locale),
      tone: 'neutral',
    }
  }

  return {
    judgment: text(locale, '未开始', 'Not Started'),
    tone: 'neutral',
  }
}

function latestResolutionByGuild(resolutions: RawResolution[]): Map<string, RawResolution> {
  const result = new Map<string, RawResolution>()
  resolutions.forEach((resolution) => {
    const current = result.get(resolution.guild_id)
    if (!current) {
      result.set(resolution.guild_id, resolution)
      return
    }
    if ((resolution.observed_at || '') >= (current.observed_at || '')) {
      result.set(resolution.guild_id, resolution)
    }
  })
  return result
}

function buildGuilds(
  resolutions: RawResolution[],
  attempts: RawAttempt[],
  guildCatalog: RawGuild[],
  progress: RawProgress,
  locale: AppLocale,
): GuildCollectionSummary[] {
  const resolutionByGuild = latestResolutionByGuild(resolutions)
  const attemptsByGuild = groupBy(attempts, (item) => item.guild_id)
  const guildNameFallback = new Map(guildCatalog.map((item) => [item.id, item.name || item.id] as const))

  const guildIDs = new Set<string>()
  guildCatalog.forEach((item) => guildIDs.add(item.id))
  resolutions.forEach((item) => guildIDs.add(item.guild_id))
  attempts.forEach((item) => guildIDs.add(item.guild_id))
  if (progress.current_guild_id) {
    guildIDs.add(progress.current_guild_id)
  }

  return [...guildIDs]
    .map((guildId) => {
      const sortedAttempts = [...(attemptsByGuild.get(guildId) ?? [])].sort((left, right) =>
        (left.observed_at || '').localeCompare(right.observed_at || ''),
      )
      const successes = sortedAttempts.filter((item) => item.result === 'success')
      const failures = sortedAttempts.filter(
        (item) => item.result && item.result !== 'success',
      )
      const lastAttempt = sortedAttempts.at(-1)
      const lastSuccess = successes.at(-1)
      const resolution = resolutionByGuild.get(guildId)
      const currentGuildActive =
        progress.current_guild_id === guildId &&
        Boolean(progress.running || isCollectBootingStatus(progress.run_status) || progress.run_status === 'paused')

      let totalChannels = maxNumber(
        resolution?.eligible_total,
        currentGuildActive ? progress.current_guild_channel_total : 0,
        sortedAttempts.length,
      )
      sortedAttempts.forEach((attempt) => {
        totalChannels = maxNumber(totalChannels, attempt.queue_total)
      })

      const pendingChannels = Math.max(totalChannels - sortedAttempts.length, 0)
      const status = determineGuildStatus(
        successes.length,
        failures.length,
        pendingChannels,
        currentGuildActive,
        progress,
        locale,
      )
      const guildName =
        resolution?.guild_name ||
        lastAttempt?.guild_name ||
        (currentGuildActive ? progress.current_guild_name : '') ||
        guildNameFallback.get(guildId) ||
        guildId

      const alerts: string[] = []
      if (resolution?.selected_by_rules_channel) {
        alerts.push(
          text(
            locale,
            '该 Guild 使用了 rules_channel 回退选择。',
            'This guild used the rules_channel fallback.',
          ),
        )
      }
      if (failures.length > 0) {
        alerts.push(
          text(
            locale,
            `本轮有 ${failures.length} 个频道尝试失败。`,
            `${failures.length} channel attempts failed in this run.`,
          ),
        )
      }
      if (currentGuildActive && progress.degraded_reason) {
        alerts.push(
          text(
            locale,
            `运行时降级原因：${progress.degraded_reason}`,
            `Runtime degraded reason: ${progress.degraded_reason}`,
          ),
        )
      }
      if (!currentGuildActive && !lastSuccess && lastAttempt?.failure_reason && pendingChannels === 0) {
        alerts.push(
          text(
            locale,
            `最后失败原因：${lastAttempt.failure_reason}`,
            `Last failure reason: ${lastAttempt.failure_reason}`,
          ),
        )
      }

      return {
        guildId,
        guildName,
        initialSelectedChannelName:
          resolution?.selected_channel_name ||
          sortedAttempts[0]?.channel_name ||
          (currentGuildActive ? progress.current_child_channel_name || pendingLabel(locale) : pendingLabel(locale)),
        finalCompletedChannelName:
          lastSuccess?.channel_name ||
          (currentGuildActive
            ? progress.current_child_channel_name || notCompletedLabel(locale)
            : lastAttempt?.channel_name || notCompletedLabel(locale)),
        totalChannels,
        pendingChannels,
        completedChannels: successes.length,
        failedChannels: failures.length,
        successCount: successes.length,
        failureCount: failures.length,
        guildUniqueMembersEstimate: maxNumber(
          ...successes.map((item) => item.members_observed),
        ),
        finalChannelUniqueMembers: lastSuccess?.members_observed ?? 0,
        finalChannelReportedTotal: undefined,
        finalChannelGap: undefined,
        completionJudgment: status.judgment,
        resultTone: status.tone,
        lastUpdate:
          lastAttempt?.observed_at ||
          resolution?.observed_at ||
          (currentGuildActive ? progress.updated_at : '') ||
          '',
        alerts,
        selectedByRulesChannel: Boolean(resolution?.selected_by_rules_channel),
        eligibleCandidateCount: resolution?.eligible_total ?? totalChannels,
      }
    })
    .sort((left, right) => right.lastUpdate.localeCompare(left.lastUpdate))
}

function formatCurrentRange(progress: RawProgress): string {
  if (
    progress.current_base_range_start !== undefined &&
    progress.current_base_range_end !== undefined
  ) {
    return `${progress.current_base_range_start}-${progress.current_base_range_end}`
  }
  if (progress.current_range_start !== undefined && progress.current_range_end !== undefined) {
    return `${progress.current_range_start}-${progress.current_range_end}`
  }
  return '--'
}

function uploadContextSummary(
  uploadStatus: RawUploadQueueStatus,
  locale: AppLocale,
): string {
  if (uploadStatus.degraded) {
    return text(locale, '上传队列已降级', 'Upload queue degraded')
  }
  return text(
    locale,
    `队列健康 / 待处理 ${uploadStatus.pending_count ?? 0}`,
    `Queue healthy / pending ${uploadStatus.pending_count ?? 0}`,
  )
}

function liveTaskState(progress: RawProgress, locale: AppLocale): { label: string; tone: Tone } {
  if (progress.run_status === 'paused') {
    return {
      label: text(locale, '已暂停', 'Paused'),
      tone: 'warning',
    }
  }
  if (progress.phase === 'guild_resolve' || progress.guild_phase === 'target_resolving') {
    return {
      label: text(locale, '解析中', 'Resolving'),
      tone: 'info',
    }
  }
  if (progress.phase === 'retry_failed' || progress.run_status === 'retrying') {
    return {
      label: text(locale, '重试中', 'Retrying'),
      tone: 'info',
    }
  }
  return {
    label: text(locale, '进行中', 'In Progress'),
    tone: 'info',
  }
}

function buildLiveChannelTask(
  progress: RawProgress,
  guildNameLookup: Map<string, string>,
  uploadStatus: RawUploadQueueStatus,
  locale: AppLocale,
): ChannelCollectionTask | undefined {
  const hasLiveChannel = Boolean(progress.current_child_channel_id || progress.current_child_channel_name)
  const active =
    Boolean(progress.running || isCollectBootingStatus(progress.run_status) || progress.run_status === 'paused')

  if (!hasLiveChannel || !active) {
    return undefined
  }

  const state = liveTaskState(progress, locale)
  const subscriptionRanges = progress.last_subscription_ranges ?? []
  const updateRanges = progress.last_effective_update_ranges ?? []

  return {
    id: `live:${progress.current_guild_id || 'unknown'}:${progress.current_child_channel_id || progress.current_child_channel_name || 'unknown'}`,
    guildId: progress.current_guild_id || '',
    guildName:
      progress.current_guild_name ||
      guildNameLookup.get(progress.current_guild_id || '') ||
      unassignedLabel(locale),
    channelId: progress.current_child_channel_id || '',
    channelName: progress.current_child_channel_name || unassignedLabel(locale),
    taskState: state.label,
    taskTone: state.tone,
    queueIndex: progress.current_guild_channel_index ?? 0,
    queueTotal: progress.current_guild_channel_total ?? 0,
    attempt: progress.current_channel_attempt ?? 0,
    pagesCompleted: progress.member_pages_confirmed ?? 0,
    currentPagePosition: formatCurrentRange(progress),
    uniqueMembers: 0,
    reportedTotal: undefined,
    gapVsReported: undefined,
    retries: Math.max((progress.current_channel_attempt ?? 1) - 1, 0),
    maintenanceCount: progress.maintenance_count ?? 0,
    stallCount: progress.stall_count ?? 0,
    durationMs: 0,
    firstValidSignalAt: undefined,
    lastSubscriptionSummary:
      subscriptionRanges.length > 0
        ? `${phaseLabel(currentPhaseValue(progress), locale)} / ${formatRanges(subscriptionRanges)}`
        : text(locale, '等待订阅', 'Waiting for subscription'),
    lastMemberUpdateSummary:
      updateRanges.length > 0
        ? formatRanges(updateRanges)
        : progress.current_online_count
          ? text(
              locale,
              `在线估计 ${progress.current_online_count}`,
              `Estimated online ${progress.current_online_count}`,
            )
          : notReportedLabel(locale),
    uploadContextSummary: uploadContextSummary(uploadStatus, locale),
    lastUpdate: progress.updated_at || '',
    failureReason: progress.last_error,
  }
}

function buildChannelTasks(
  attempts: RawAttempt[],
  pagingItems: RawPaging[],
  progress: RawProgress,
  guildNameLookup: Map<string, string>,
  uploadStatus: RawUploadQueueStatus,
  locale: AppLocale,
): ChannelCollectionTask[] {
  const pagingByChannel = groupBy(pagingItems, (item) => item.child_channel_id)

  const tasks: ChannelCollectionTask[] = [...attempts]
    .sort((left, right) => (right.observed_at || '').localeCompare(left.observed_at || ''))
    .map((attempt): ChannelCollectionTask => {
      const paging = pagingByChannel.get(attempt.channel_id) ?? []
      const latestPaging = paging.at(-1)
      const latestObservedRanges = latestPaging?.observed_ranges ?? []
      const lastSubscriptionSummary = latestPaging
        ? `${phaseLabel(latestPaging.phase, locale)} / ${formatRanges(
            latestPaging.requested_ranges ?? [],
          )}`
        : text(locale, '等待订阅', 'Waiting for subscription')
      const lastMemberUpdateSummary =
        latestObservedRanges.length > 0
          ? formatRanges(latestObservedRanges)
          : text(locale, '仅维护包', 'Maintenance only')

      return {
        id: `${attempt.guild_id}:${attempt.channel_id}:${attempt.observed_at || ''}`,
        guildId: attempt.guild_id,
        guildName: guildNameLookup.get(attempt.guild_id) || attempt.guild_id,
        channelId: attempt.channel_id,
        channelName: attempt.channel_name || attempt.channel_id,
        taskState:
          attempt.result === 'success'
            ? text(locale, '成功', 'Success')
            : text(locale, '失败', 'Failed'),
        taskTone: attempt.result === 'success' ? 'positive' : 'critical',
        queueIndex: attempt.queue_index ?? 0,
        queueTotal: attempt.queue_total ?? 0,
        attempt: attempt.attempt ?? 0,
        pagesCompleted: attempt.member_pages ?? 0,
        currentPagePosition:
          attempt.last_range_start !== undefined && attempt.last_range_end !== undefined
            ? `${attempt.last_range_start}-${attempt.last_range_end}`
            : '--',
        uniqueMembers: attempt.members_observed ?? 0,
        reportedTotal: undefined,
        gapVsReported: undefined,
        retries: Math.max((attempt.attempt ?? 1) - 1, 0),
        maintenanceCount: attempt.maintenance_count ?? 0,
        stallCount: attempt.stall_count ?? 0,
        durationMs: attempt.duration_ms ?? 0,
        firstValidSignalAt: attempt.first_valid_signal_at,
        lastSubscriptionSummary,
        lastMemberUpdateSummary,
        uploadContextSummary: uploadContextSummary(uploadStatus, locale),
        lastUpdate: attempt.observed_at || '',
        failureReason: attempt.failure_reason,
      }
    })

  const liveTask = buildLiveChannelTask(
    progress,
    guildNameLookup,
    uploadStatus,
    locale,
  )
  if (liveTask) {
    tasks.unshift(liveTask)
  }

  return tasks
}

function buildDiagnostics(
  progress: RawProgress,
  session: RawSessionDiagnostics,
  browser: RawBrowser,
  gateway: RawGatewayDiagnostics,
  backend: RawBackendDiagnostics,
  uploadStatus: RawUploadQueueStatus,
  settings: AppSettings,
): EnvironmentDiagnostics {
  const locale = resolveLocale(settings)
  const proxyPort = activeProxyPort(progress, browser)
  const backendHealth = backendState(backend, locale)
  const latestBackendOperation = latestOperation(backend)

  const items: DiagnosticItem[] = [
    {
      key: 'certificate',
      label: text(locale, '证书', 'Certificate'),
      stateLabel: unknownLabel(locale),
      tone: 'neutral',
      summary: text(
        locale,
        '运行时未上报独立的证书状态。',
        'Runtime does not report a dedicated certificate state yet.',
      ),
      detail: settings.certificate.autoInstall
        ? text(
            locale,
            '当前仅能确认设置中启用了自动安装，不能据此推断安装一定成功。',
            'Auto-install is enabled in settings, but that alone does not confirm success.',
          )
        : text(
            locale,
            '设置中未启用自动安装，UI 不能推断证书是否已就绪。',
            'Auto-install is disabled, so the UI cannot infer certificate readiness.',
          ),
      updatedAt: session.updated_at,
    },
    {
      key: 'proxy',
      label: text(locale, '本地代理', 'Local Proxy'),
      stateLabel:
        proxyPort > 0
          ? text(locale, '活动中', 'Active')
          : settings.proxy.localProxyPort > 0
            ? text(locale, '已配置', 'Configured')
            : text(locale, '缺失', 'Missing'),
      tone:
        proxyPort > 0
          ? 'positive'
          : settings.proxy.localProxyPort > 0
            ? 'info'
            : 'critical',
      summary:
        proxyPort > 0
          ? text(locale, `运行端口 ${proxyPort}`, `Runtime port ${proxyPort}`)
          : text(
              locale,
              `配置端口 ${settings.proxy.localProxyPort}`,
              `Configured port ${settings.proxy.localProxyPort}`,
            ),
      detail: settings.proxy.upstreamProxy
        ? text(locale, `上游代理：${settings.proxy.upstreamProxy}`, `Upstream proxy: ${settings.proxy.upstreamProxy}`)
        : text(locale, '未配置上游代理。', 'No upstream proxy configured.'),
      updatedAt: progress.updated_at || session.updated_at,
    },
    {
      key: 'chrome',
      label: 'Chrome',
      stateLabel: browserRunning(browser)
        ? text(locale, '运行中', 'Running')
        : browserWasStarted(browser)
          ? text(locale, '已停止', 'Stopped')
          : text(locale, '未运行', 'Not Running'),
      tone: browserRunning(browser) ? 'positive' : browserWasStarted(browser) ? 'neutral' : 'warning',
      summary: browser.path || settings.chrome.chromePath,
      detail: text(
        locale,
        `PID ${browser.pid ?? 0} / 调试端口 ${browser.debug_port ?? 0} / 窗口 ${browser.window_count ?? 0}`,
        `PID ${browser.pid ?? 0} / debug port ${browser.debug_port ?? 0} / windows ${browser.window_count ?? 0}`,
      ),
      updatedAt: browser.stopped_at || browser.started_at,
    },
    {
      key: 'discord',
      label: 'Discord',
      stateLabel: session.ready
        ? text(locale, '会话就绪', 'Session Ready')
        : session.has_authorization || session.has_context
          ? text(locale, '部分就绪', 'Partial')
          : text(locale, '等待中', 'Waiting'),
      tone: session.ready ? 'positive' : session.has_authorization || session.has_context ? 'warning' : 'neutral',
      summary:
        session.current_page_url ||
        session.current_pathname ||
        text(locale, '尚无页面上下文。', 'No page context recorded yet.'),
      detail: text(
        locale,
        `Authorization=${session.has_authorization ? 'yes' : 'no'} / X-Super-Properties=${session.has_x_super_properties ? 'yes' : 'no'}`,
        `Authorization=${session.has_authorization ? 'yes' : 'no'} / X-Super-Properties=${session.has_x_super_properties ? 'yes' : 'no'}`,
      ),
      updatedAt: session.last_http_event_at || session.last_cdp_update_at || session.updated_at,
    },
    {
      key: 'gateway',
      label: 'Gateway',
      stateLabel: gateway.session_status || unknownLabel(locale),
      tone: gatewayTone(gateway.session_status),
      summary: text(
        locale,
        `重连 ${gateway.reconnect_count ?? 0} / 事件 ${gateway.total_events ?? 0}`,
        `Reconnects ${gateway.reconnect_count ?? 0} / events ${gateway.total_events ?? 0}`,
      ),
      detail:
        gateway.active_gateway_url ||
        text(locale, '尚无活动 Gateway URL。', 'No active gateway URL recorded.'),
      updatedAt: gateway.last_member_list_update_at || gateway.updated_at,
    },
    {
      key: 'backend',
      label: text(locale, '后端上传', 'Backend Upload'),
      stateLabel: backendHealth.label,
      tone: backendHealth.tone,
      summary: settings.backend.baseUrl,
      detail: latestBackendOperation
        ? text(
            locale,
            `最近操作 ${latestBackendOperation.operation || 'unknown'} / 响应 ${latestBackendOperation.response_status_code ?? '--'}`,
            `Latest operation ${latestBackendOperation.operation || 'unknown'} / response ${latestBackendOperation.response_status_code ?? '--'}`,
          )
        : text(
            locale,
            '运行时还没有后端操作记录。',
            'Runtime has not reported any backend operation yet.',
          ),
      updatedAt: latestBackendOperation?.time || backend.updated_at,
    },
    {
      key: 'queue',
      label: text(locale, '上传队列', 'Upload Queue'),
      stateLabel: uploadStatus.degraded
        ? text(locale, '已降级', 'Degraded')
        : (uploadStatus.pending_count ?? 0) > 0 || (uploadStatus.failed_count ?? 0) > 0
          ? text(locale, '有积压', 'Backlog')
          : text(locale, '健康', 'Healthy'),
      tone: uploadStatus.degraded
        ? 'warning'
        : (uploadStatus.pending_count ?? 0) > 0 || (uploadStatus.failed_count ?? 0) > 0
          ? 'warning'
          : 'positive',
      summary: text(
        locale,
        `待处理 ${uploadStatus.pending_count ?? 0} / 失败 ${uploadStatus.failed_count ?? 0}`,
        `Pending ${uploadStatus.pending_count ?? 0} / failed ${uploadStatus.failed_count ?? 0}`,
      ),
      detail:
        uploadStatus.last_error
          ? text(
              locale,
              `最近错误：${uploadStatus.last_error}`,
              `Last error: ${uploadStatus.last_error}`,
            )
          : text(
              locale,
              `最近成功 ${formatDateTime(uploadStatus.last_success_at, locale)}`,
              `Last success ${formatDateTime(uploadStatus.last_success_at, locale)}`,
            ),
      updatedAt: uploadStatus.updated_at,
    },
  ]

  const guideState = items.some((item) => item.tone === 'critical') ? 'attention' : 'ready'
  const guideMessage =
    guideState === 'attention'
      ? text(
          locale,
          '环境中存在阻塞问题，请先检查代理、Chrome 或后端连通性。',
          'Environment has blocking issues. Check proxy, Chrome, or backend connectivity first.',
        )
      : text(
          locale,
          '当前状态可继续操作；若数据仍异常，请查看频道任务和诊断页。',
          'The current state is usable. If data still looks wrong, inspect Channel Tasks and Diagnostics.',
        )

  return {
    guideState,
    guideMessage,
    items,
  }
}

function buildRunControl(
  runSummary: RawRunSummary,
  progress: RawProgress,
  account: DiscordAccountSummary | undefined,
  guildLookup: Map<string, string>,
  locale: AppLocale,
): CollectionRunSummaryView {
  const runState = getRunState(progress)

  return {
    runState,
    statusLabel:
      runState === 'completed'
        ? text(locale, '已完成', 'Completed')
        : runState === 'active'
          ? text(locale, '运行中', 'Running')
          : runState === 'paused'
            ? text(locale, '已暂停', 'Paused')
            : runState === 'failed'
              ? text(locale, '失败', 'Failed')
              : runState === 'stopped'
                ? text(locale, '已停止', 'Stopped')
                : text(locale, '空闲', 'Idle'),
    startedAt: runSummary.started_at,
    updatedAt: progress.last_completed_at || progress.updated_at || runSummary.updated_at,
    elapsedLabel: formatDurationBetween(
      runSummary.started_at,
      progress.last_completed_at || progress.updated_at || runSummary.updated_at,
      locale,
    ),
    pendingTaskCount: Math.max(
      (runSummary.channel_total ?? 0) -
        (runSummary.channel_completed ?? 0) -
        (runSummary.channel_failed ?? 0),
      0,
    ),
    activeTaskCount: progress.running || isCollectBootingStatus(progress.run_status) ? 1 : 0,
    completedTaskCount: runSummary.channel_completed ?? 0,
    failedTaskCount: runSummary.channel_failed ?? 0,
    currentAccount: account?.globalName || text(locale, '未登录', 'No Account'),
    currentGuild:
      progress.current_guild_name ||
      guildLookup.get(progress.current_guild_id || '') ||
      unassignedLabel(locale),
    currentChannel: progress.current_child_channel_name || unassignedLabel(locale),
    currentPhase: phaseLabel(currentPhaseValue(progress), locale),
    queueSummary: text(
      locale,
      `${runSummary.channel_completed ?? 0}/${runSummary.channel_total ?? 0} 已完成`,
      `${runSummary.channel_completed ?? 0}/${runSummary.channel_total ?? 0} completed`,
    ),
  }
}

function buildLogs(
  resolutions: RawResolution[],
  attempts: RawAttempt[],
  session: RawSessionDiagnostics,
  gateway: RawGatewayDiagnostics,
  backend: RawBackendDiagnostics,
  accountId: string,
  guildLookup: Map<string, string>,
  locale: AppLocale,
): LogEntry[] {
  const logs: LogEntry[] = []

  if (session.ready) {
    logs.push({
      id: 'session-ready',
      time: session.updated_at || '',
      level: 'info',
      module: 'session',
      accountId,
      guildId: session.parsed_guild_id,
      channelId: session.parsed_channel_id,
      guildName: guildLookup.get(session.parsed_guild_id || ''),
      message: text(
        locale,
        'Discord 会话密钥已捕获并标记为就绪。',
        'Discord session secrets were captured and marked ready.',
      ),
      detail: JSON.stringify(
        {
          hasContext: session.has_context,
          hasAuthorization: session.has_authorization,
          hasXSuperProperties: session.has_x_super_properties,
          page: session.current_page_url,
        },
        null,
        2,
      ),
    })
  }

  resolutions.forEach((resolution) => {
    logs.push({
      id: `resolution:${resolution.guild_id}:${resolution.observed_at || ''}`,
      time: resolution.observed_at || '',
      level: resolution.status === 'failed' ? 'warning' : 'info',
      module: 'resolver',
      accountId,
      guildId: resolution.guild_id,
      guildName: resolution.guild_name,
      channelName: resolution.selected_channel_name,
      message: text(
        locale,
        `已选择有效频道 ${resolution.selected_channel_name || pendingLabel(locale)}`,
        `Selected effective channel ${resolution.selected_channel_name || 'pending'}`,
      ),
      detail: JSON.stringify(resolution, null, 2),
    })
  })

  attempts.forEach((attempt) => {
    logs.push({
      id: `attempt:${attempt.guild_id}:${attempt.channel_id}:${attempt.observed_at || ''}`,
      time: attempt.observed_at || '',
      level: attempt.result === 'success' ? 'info' : 'warning',
      module: 'collector',
      accountId,
      guildId: attempt.guild_id,
      guildName: guildLookup.get(attempt.guild_id),
      channelId: attempt.channel_id,
      channelName: attempt.channel_name,
      message:
        attempt.result === 'success'
          ? text(
              locale,
              `频道 ${attempt.channel_name || attempt.channel_id} 采集成功`,
              `Channel ${attempt.channel_name || attempt.channel_id} collected successfully`,
            )
          : text(
              locale,
              `频道 ${attempt.channel_name || attempt.channel_id} 采集失败`,
              `Channel ${attempt.channel_name || attempt.channel_id} collection failed`,
            ),
      detail: JSON.stringify(attempt, null, 2),
    })
  })

  logs.push({
    id: 'gateway-summary',
    time: gateway.updated_at || '',
    level: (gateway.reconnect_count ?? 0) > 0 ? 'warning' : 'info',
    module: 'gateway',
    accountId,
    message: text(
      locale,
      `Gateway ${gateway.session_status || unknownLabel(locale)}，重连 ${gateway.reconnect_count ?? 0} 次`,
      `Gateway ${gateway.session_status || 'unknown'}, reconnects ${gateway.reconnect_count ?? 0}`,
    ),
    detail: JSON.stringify(gateway, null, 2),
  })

  const backendUpload = backend.last_customer_upload
  if (backendUpload) {
    logs.push({
      id: 'backend-upload',
      time: backendUpload.time || backend.updated_at || '',
      level: backendUpload.success ? 'info' : 'error',
      module: 'backend',
      accountId,
      message: backendUpload.success
        ? text(locale, '最近一次成员上传成功', 'Last member upload succeeded')
        : text(locale, '最近一次成员上传失败', 'Last member upload failed'),
      detail: JSON.stringify(backendUpload, null, 2),
    })
  }

  return logs.sort((left, right) => right.time.localeCompare(left.time))
}

export function buildDesktopModel(
  fixtures: RuntimeFixtureBundle,
  settings: AppSettings,
): DesktopAppModel {
  const locale = resolveLocale(settings)
  const runSummary = parseJson<RawRunSummary>(fixtures.runSummary, {})
  const progress = parseJson<RawProgress>(fixtures.collectionProgress, {})
  const resolutions = parseNdjson<RawResolution>(fixtures.collectionTargetResolution)
  const attempts = parseNdjson<RawAttempt>(fixtures.collectionChannelAttempts)
  const paging = parseNdjson<RawPaging>(fixtures.collectionPaging)
  const browser = parseJson<RawBrowser>(fixtures.browserInstance, {})
  const currentUser = parseJson<RawUser>(fixtures.currentUser, {})
  const session = parseJson<RawSessionDiagnostics>(fixtures.sessionDiagnostics, {})
  const gateway = parseJson<RawGatewayDiagnostics>(fixtures.gatewayDiagnostics, {})
  const backend = parseJson<RawBackendDiagnostics>(fixtures.backendDiagnostics, {})
  const uploadStatus = parseJson<RawUploadQueueStatus>(fixtures.uploadQueueStatus, {})
  const guildsCatalog = parseJson<RawGuild[]>(fixtures.guilds, [])
  const managedProfiles = parseJson<RawManagedProfile[]>(fixtures.managedProfiles, [])
  const members = parseMemberResults(fixtures.memberResults)

  const guilds = buildGuilds(resolutions, attempts, guildsCatalog, progress, locale)
  const guildLookup = new Map(guilds.map((item) => [item.guildId, item.guildName]))
  const discoveredGuildCount = maxNumber(
    guildsCatalog.length,
    resolutions.length,
    guilds.length,
    runSummary.guild_total,
  )
  const finalCollectedMembers = guilds.reduce(
    (sum, item) => sum + item.finalChannelUniqueMembers,
    0,
  )
  const accounts = getManagedAccounts(
    managedProfiles,
    currentUser,
    browser,
    session,
    runSummary,
    progress,
    settings,
    discoveredGuildCount,
  )
  const primaryAccount = accounts.find((account) => account.isPrimary) || accounts[0]
  const overview = getOverview(
    runSummary,
    progress,
    finalCollectedMembers,
    settings,
    browser,
    gateway,
    backend,
    discoveredGuildCount,
    accounts,
  )
  const channelTasks = buildChannelTasks(
    attempts,
    paging,
    progress,
    guildLookup,
    uploadStatus,
    locale,
  )
  const diagnostics = buildDiagnostics(
    progress,
    session,
    browser,
    gateway,
    backend,
    uploadStatus,
    settings,
  )
  const runControl = buildRunControl(
    runSummary,
    progress,
    primaryAccount,
    guildLookup,
    locale,
  )
  const logs = buildLogs(
    resolutions,
    attempts,
    session,
    gateway,
    backend,
    primaryAccount?.accountIdentityId || primaryAccount?.discordUserId || '',
    guildLookup,
    locale,
  )

  const notices: string[] = []
  if (settings.collection.onlyLargestChannelPerGuild) {
    notices.push(
      text(
        locale,
        '当前策略为每个 Guild 仅选择人数最多的有效频道。',
        'The current strategy selects only the largest valid channel per guild.',
      ),
    )
  }
  if (progress.observation_mode) {
    notices.push(
      text(
        locale,
        '当前运行在 observation 模式，自动采集与上传被抑制。',
        'The current runtime is in observation mode, so automatic collection and uploads are suppressed.',
      ),
    )
  } else if (settings.collection.observationMode) {
    notices.push(
      text(
        locale,
        '设置中已启用 observation 模式，下一次启动将按观察模式运行。',
        'Observation mode is enabled in settings and will apply on the next launch.',
      ),
    )
  }
  if ((gateway.reconnect_count ?? 0) > 0) {
    notices.push(
      text(
        locale,
        `本轮 Gateway 发生 ${gateway.reconnect_count} 次重连。`,
        `Gateway reconnected ${gateway.reconnect_count} times in this run.`,
      ),
    )
  }
  if (uploadStatus.degraded) {
    notices.push(
      text(
        locale,
        '上传队列已降级，成员上传可能存在延迟。',
        'The upload queue is degraded, so member uploads may be delayed.',
      ),
    )
  }
  if (progress.last_error) {
    notices.push(
      text(
        locale,
        `最近错误：${progress.last_error}`,
        `Latest error: ${progress.last_error}`,
      ),
    )
  }
  if (accounts.some((account) => account.isOnline) && !accounts.some((account) => account.discordUserId)) {
    notices.push(
      text(
        locale,
        '托管 Chrome 已启动，但尚未检测到已登录的 Discord 账号。',
        'Managed Chrome is running, but no signed-in Discord account has been detected yet.',
      ),
    )
  }

  return {
    overview,
    accounts,
    guilds,
    channelTasks,
    members,
    diagnostics,
    logs,
    runControl,
    history: emptyHistory,
    settings,
    notices,
  }
}
