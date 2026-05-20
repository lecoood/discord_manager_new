import type { MemberRecord, MemberResultsModel, MemberSourceBucket } from '../types'

interface RawMemberRecord {
  recordId?: string
  discordUserId?: string
  username?: string
  globalName?: string
  avatar?: string
  guildId?: string
  guildName?: string
  channelId?: string
  channelName?: string
  sourceDeviceId?: string
  sourceDeviceLabel?: string
  sourceAccountIdentityId?: string
  sourceAccountLabel?: string
  sourceAccountSessionId?: string
  sourceRunId?: string
  recTime?: string
  joinedAt?: string
  userSign?: string
  rawTags?: unknown
  rawClientStatusData?: unknown
  rawExtraPreview?: string
  rawExtraTruncated?: boolean
}

interface RawMemberSourceBucket {
  bucketType?: string
  bucketId?: string
  bucketName?: string
  guildId?: string
  guildName?: string
  channelId?: string
  channelName?: string
  deviceId?: string
  deviceLabel?: string
  accountIdentityId?: string
  accountLabel?: string
  accountSessionId?: string
  runId?: string
  rawCount?: number
  dedupedCount?: number
  latestAt?: string
}

interface RawMemberResultsModel {
  updatedAt?: string
  rawCount?: number
  dedupedCount?: number
  globalDedupedCount?: number
  duplicateCount?: number
  duplicateRate?: number
  guildCoverageCount?: number
  channelCoverageCount?: number
  accountCoverageCount?: number
  deviceCoverageCount?: number
  rawItems?: RawMemberRecord[]
  dedupedItems?: RawMemberRecord[]
  fallbackRawItems?: RawMemberRecord[]
  guildBuckets?: RawMemberSourceBucket[]
  channelBuckets?: RawMemberSourceBucket[]
  accountBuckets?: RawMemberSourceBucket[]
  deviceBuckets?: RawMemberSourceBucket[]
}

export function emptyMemberResultsModel(): MemberResultsModel {
  return {
    updatedAt: '',
    rawCount: 0,
    dedupedCount: 0,
    globalDedupedCount: 0,
    duplicateCount: 0,
    duplicateRate: 0,
    guildCoverageCount: 0,
    channelCoverageCount: 0,
    accountCoverageCount: 0,
    deviceCoverageCount: 0,
    rawItems: [],
    dedupedItems: [],
    fallbackRawItems: [],
    guildBuckets: [],
    channelBuckets: [],
    accountBuckets: [],
    deviceBuckets: [],
  }
}

function normalizeMemberRecord(input: RawMemberRecord | undefined): MemberRecord {
  return {
    recordId: input?.recordId ?? '',
    discordUserId: input?.discordUserId ?? '',
    username: input?.username ?? '',
    globalName: input?.globalName ?? '',
    avatar: input?.avatar,
    guildId: input?.guildId ?? '',
    guildName: input?.guildName ?? '',
    channelId: input?.channelId ?? '',
    channelName: input?.channelName ?? '',
    sourceDeviceId: input?.sourceDeviceId ?? '',
    sourceDeviceLabel: input?.sourceDeviceLabel ?? '',
    sourceAccountIdentityId: input?.sourceAccountIdentityId ?? '',
    sourceAccountLabel: input?.sourceAccountLabel ?? '',
    sourceAccountSessionId: input?.sourceAccountSessionId ?? '',
    sourceRunId: input?.sourceRunId ?? '',
    recTime: input?.recTime ?? '',
    joinedAt: input?.joinedAt ?? '',
    userSign: input?.userSign ?? '',
    rawTags: input?.rawTags,
    rawClientStatusData: input?.rawClientStatusData,
    rawExtraPreview: input?.rawExtraPreview,
    rawExtraTruncated: Boolean(input?.rawExtraTruncated),
  }
}

function normalizeMemberSourceBucket(
  input: RawMemberSourceBucket | undefined,
): MemberSourceBucket {
  const bucketType =
    input?.bucketType === 'channel' ||
    input?.bucketType === 'account' ||
    input?.bucketType === 'device'
      ? input.bucketType
      : 'guild'
  return {
    bucketType,
    bucketId: input?.bucketId ?? '',
    bucketName: input?.bucketName ?? '',
    guildId: input?.guildId ?? '',
    guildName: input?.guildName ?? '',
    channelId: input?.channelId ?? '',
    channelName: input?.channelName ?? '',
    deviceId: input?.deviceId ?? '',
    deviceLabel: input?.deviceLabel ?? '',
    accountIdentityId: input?.accountIdentityId ?? '',
    accountLabel: input?.accountLabel ?? '',
    accountSessionId: input?.accountSessionId ?? '',
    runId: input?.runId ?? '',
    rawCount: input?.rawCount ?? 0,
    dedupedCount: input?.dedupedCount ?? 0,
    latestAt: input?.latestAt,
  }
}

export function parseMemberResults(input: string): MemberResultsModel {
  try {
    const raw = JSON.parse(input) as RawMemberResultsModel
    return {
      updatedAt: raw.updatedAt ?? '',
      rawCount: raw.rawCount ?? 0,
      dedupedCount: raw.dedupedCount ?? 0,
      globalDedupedCount: raw.globalDedupedCount ?? raw.dedupedCount ?? 0,
      duplicateCount: raw.duplicateCount ?? 0,
      duplicateRate: raw.duplicateRate ?? 0,
      guildCoverageCount: raw.guildCoverageCount ?? 0,
      channelCoverageCount: raw.channelCoverageCount ?? 0,
      accountCoverageCount: raw.accountCoverageCount ?? 0,
      deviceCoverageCount: raw.deviceCoverageCount ?? 0,
      rawItems: (raw.rawItems ?? []).map(normalizeMemberRecord),
      dedupedItems: (raw.dedupedItems ?? []).map(normalizeMemberRecord),
      fallbackRawItems: (raw.fallbackRawItems ?? []).map(normalizeMemberRecord),
      guildBuckets: (raw.guildBuckets ?? []).map(normalizeMemberSourceBucket),
      channelBuckets: (raw.channelBuckets ?? []).map(normalizeMemberSourceBucket),
      accountBuckets: (raw.accountBuckets ?? []).map(normalizeMemberSourceBucket),
      deviceBuckets: (raw.deviceBuckets ?? []).map(normalizeMemberSourceBucket),
    }
  } catch {
    return emptyMemberResultsModel()
  }
}

export function buildDiscordAvatarUrl(
  discordUserId?: string,
  avatar?: string,
): string {
  if (!discordUserId || !avatar) {
    return ''
  }

  const ext = avatar.startsWith('a_') ? 'gif' : 'png'
  return `https://cdn.discordapp.com/avatars/${discordUserId}/${avatar}.${ext}?size=128`
}
