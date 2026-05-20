export type Tone = 'neutral' | 'positive' | 'warning' | 'critical' | 'info'
export type AppLocale = 'zh-CN' | 'en-US'

export type AppStateLabel =
  | 'idle'
  | 'ready'
  | 'collecting'
  | 'paused'
  | 'completed'
  | 'observation'
  | 'error'

export type RunStateLabel =
  | 'idle'
  | 'active'
  | 'paused'
  | 'completed'
  | 'failed'
  | 'stopped'

export type WindowStateLabel = 'visible' | 'tray' | 'closed'

export interface MetricItem {
  label: string
  value: string
}

export interface DrawerRow {
  label: string
  value: string
}

export interface DrawerSection {
  title: string
  rows?: DrawerRow[]
  text?: string
  code?: string
}

export interface DrawerPanel {
  title: string
  subtitle?: string
  tone?: Tone
  badge?: string
  sections: DrawerSection[]
}

export interface ToastMessage {
  id: string
  title: string
  message: string
  tone: Tone
}

export interface CommandResult {
  message: string
  tone: Tone
}

export interface AppOverview {
  appState: AppStateLabel
  runState: RunStateLabel
  proxyState: string
  certificateState: string
  gatewayState: string
  backendState: string
  activeAccountCount: number
  discoveredGuildCount: number
  discoveredChannelCount: number
  completedChannelCount: number
  failedChannelCount: number
  finalCollectedMembers: number
  memberPagesConfirmed: number
  maintenancePacketsSeen: number
  recoveryCount: number
  activeGuildName: string
  activeChannelName: string
  currentPhase: string
  currentPhaseLabel: string
  startedAt?: string
  lastSuccessAt?: string
  updatedAt: string
  lastErrorSummary?: string
  observationMode: boolean
  summaryLabel: string
}

export interface DiscordAccountSummary {
  id: string
  deviceId: string
  deviceLabel: string
  accountIdentityId: string
  accountLabel: string
  accountSessionId: string
  latestRunId: string
  discordUserId: string
  username: string
  globalName: string
  avatarUrl: string
  loginState: string
  readinessLabel: string
  currentTaskState: string
  isOnline: boolean
  runtimeMode: string
  runStatus: string
  observationMode: boolean
  sessionReady: boolean
  collectionActive: boolean
  isPrimary: boolean
  chromePid: number
  debugPort: number
  proxyListenPort: number
  debugApiListen: string
  runtimeRoot: string
  profileDirectory: string
  chromePath: string
  proxyServer: string
  upstreamProxy: string
  guildCount: number
  channelCount: number
  startedAt?: string
  lastOpenedAt?: string
  lastSeenAliveAt?: string
  lastClosedAt?: string
  lastActivityAt?: string
  lastError?: string
  emailMasked?: string
  phoneMasked?: string
  locale?: string
}

export interface GuildCollectionSummary {
  guildId: string
  guildName: string
  initialSelectedChannelName: string
  finalCompletedChannelName: string
  totalChannels: number
  pendingChannels: number
  completedChannels: number
  failedChannels: number
  successCount: number
  failureCount: number
  guildUniqueMembersEstimate: number
  finalChannelUniqueMembers: number
  finalChannelReportedTotal?: number
  finalChannelGap?: number
  completionJudgment: string
  resultTone: Tone
  lastUpdate: string
  alerts: string[]
  selectedByRulesChannel: boolean
  eligibleCandidateCount: number
}

export interface ChannelCollectionTask {
  id: string
  guildId: string
  guildName: string
  channelId: string
  channelName: string
  taskState: string
  taskTone: Tone
  queueIndex: number
  queueTotal: number
  attempt: number
  pagesCompleted: number
  currentPagePosition: string
  uniqueMembers: number
  reportedTotal?: number
  gapVsReported?: number
  retries: number
  maintenanceCount: number
  stallCount: number
  durationMs: number
  firstValidSignalAt?: string
  lastSubscriptionSummary: string
  lastMemberUpdateSummary: string
  uploadContextSummary: string
  lastUpdate: string
  failureReason?: string
}

export interface LogEntry {
  id: string
  time: string
  level: 'info' | 'warning' | 'error'
  module: string
  accountId?: string
  guildId?: string
  guildName?: string
  channelId?: string
  channelName?: string
  message: string
  detail: string
}

export interface ManagedWindowLogEntry {
  id: string
  time: string
  level: 'info' | 'warning' | 'error'
  module: string
  message: string
  detail: string
}

export interface UserPoolStatus {
  baseUrl: string
  remaining: number
  healthy: boolean
  checkedAt?: string
  error?: string
}

export interface DiagnosticItem {
  key: string
  label: string
  stateLabel: string
  tone: Tone
  summary: string
  detail: string
  updatedAt?: string
}

export interface EnvironmentDiagnostics {
  guideState: 'ready' | 'attention'
  guideMessage: string
  items: DiagnosticItem[]
}

export interface CollectionRunSummaryView {
  runState: RunStateLabel
  statusLabel: string
  startedAt?: string
  updatedAt?: string
  elapsedLabel: string
  pendingTaskCount: number
  activeTaskCount: number
  completedTaskCount: number
  failedTaskCount: number
  currentAccount: string
  currentGuild: string
  currentChannel: string
  currentPhase: string
  queueSummary: string
}

export interface HistoryOverview {
  available: boolean
  databasePath: string
  indexedRunCount: number
  indexedAccountCount: number
  indexedDeviceCount: number
  latestRunId?: string
  latestRunStatus?: string
  latestIndexedAt?: string
  latestGuildCompleted: number
  latestGuildTotal: number
  latestChannelCompleted: number
  latestChannelFailed: number
  latestAccountIdentityId?: string
  latestAccountLabel?: string
  latestDeviceId?: string
  liveRuntimePresent: boolean
  liveRunId?: string
  liveAccountIdentityId?: string
  liveAccountLabel?: string
  liveDeviceId?: string
  liveIndexed: boolean
}

export interface MemberRecord {
  recordId: string
  discordUserId: string
  username: string
  globalName: string
  avatar?: string
  guildId: string
  guildName: string
  channelId: string
  channelName: string
  sourceDeviceId: string
  sourceDeviceLabel: string
  sourceAccountIdentityId: string
  sourceAccountLabel: string
  sourceAccountSessionId: string
  sourceRunId: string
  recTime: string
  joinedAt: string
  userSign: string
  rawTags?: unknown
  rawClientStatusData?: unknown
  rawExtraPreview?: string
  rawExtraTruncated?: boolean
}

export interface MemberSourceBucket {
  bucketType: 'guild' | 'channel' | 'account' | 'device'
  bucketId: string
  bucketName: string
  guildId: string
  guildName: string
  channelId: string
  channelName: string
  deviceId: string
  deviceLabel: string
  accountIdentityId: string
  accountLabel: string
  accountSessionId: string
  runId: string
  rawCount: number
  dedupedCount: number
  latestAt?: string
}

export interface MemberResultsModel {
  updatedAt: string
  rawCount: number
  dedupedCount: number
  globalDedupedCount: number
  duplicateCount: number
  duplicateRate: number
  guildCoverageCount: number
  channelCoverageCount: number
  accountCoverageCount: number
  deviceCoverageCount: number
  rawItems: MemberRecord[]
  dedupedItems: MemberRecord[]
  fallbackRawItems: MemberRecord[]
  guildBuckets: MemberSourceBucket[]
  channelBuckets: MemberSourceBucket[]
  accountBuckets: MemberSourceBucket[]
  deviceBuckets: MemberSourceBucket[]
}

export interface ProxySettings {
  localProxyPort: number
  upstreamProxy: string
  connectTimeoutSeconds: number
}

export interface ChromeSettings {
  chromePath: string
  profileRoot: string
  extraArgs: string
}

export interface BackendSettings {
  baseUrl: string
  loginPath: string
  membersPath: string
}

export interface CollectionSettings {
  observationMode: boolean
  onlyLargestChannelPerGuild: boolean
  retryFailedChannels: boolean
  maxChannelRetries: number
}

export interface CertificateSettings {
  autoInstall: boolean
  installScope: string
}

export interface DesktopBehaviorSettings {
  closeBehavior: string
  exitConfirmWhileCollecting: boolean
}

export interface LoggingSettings {
  storageRoot: string
  retentionDays: number
  logLevel: string
}

export interface UISettings {
  language: AppLocale
}

export interface AppSettings {
  proxy: ProxySettings
  chrome: ChromeSettings
  backend: BackendSettings
  collection: CollectionSettings
  certificate: CertificateSettings
  desktopBehavior: DesktopBehaviorSettings
  logging: LoggingSettings
  ui: UISettings
}

export interface DesktopAppModel {
  overview: AppOverview
  accounts: DiscordAccountSummary[]
  guilds: GuildCollectionSummary[]
  channelTasks: ChannelCollectionTask[]
  members: MemberResultsModel
  diagnostics: EnvironmentDiagnostics
  logs: LogEntry[]
  runControl: CollectionRunSummaryView
  history: HistoryOverview
  settings: AppSettings
  notices: string[]
}
