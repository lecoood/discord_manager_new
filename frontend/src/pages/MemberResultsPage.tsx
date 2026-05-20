import { useMemo } from 'react'
import { useSearchParams } from 'react-router-dom'
import { useAppState } from '../app/useAppState'
import DataTable, { type DataTableColumn } from '../components/DataTable'
import FilterBar from '../components/FilterBar'
import PlaceholderState from '../components/PlaceholderState'
import { SummaryCard } from '../components/SummaryCard'
import { useI18n } from '../i18n'
import { formatDateTime, formatNumber } from '../lib/format'
import {
  buildDiscordAvatarUrl,
  emptyMemberResultsModel,
} from '../services/memberResults'
import type { MemberRecord, MemberSourceBucket } from '../types'

type MemberView = 'deduped' | 'raw' | 'sources'
type SourceScope = 'guild' | 'channel' | 'account' | 'device'

interface MemberDimensionFilters {
  selectedGuild: string
  selectedChannel: string
  selectedAccount: string
  selectedDevice: string
}

const allFilterValue = '__all__'

function normalizeMemberView(value: string | null): MemberView {
  switch (value) {
    case 'raw':
    case 'sources':
      return value
    default:
      return 'deduped'
  }
}

function normalizeSourceScope(value: string | null): SourceScope {
  switch (value) {
    case 'channel':
    case 'account':
    case 'device':
      return value
    default:
      return 'guild'
  }
}

function memberDisplayName(member: MemberRecord): string {
  return member.globalName || member.username || member.discordUserId || '--'
}

function memberSourceSummary(
  member: MemberRecord,
  unknownSourceLabel: string,
  unknownChannelLabel: string,
): string {
  const guild = member.guildName || member.guildId || unknownSourceLabel
  const channel = member.channelName || member.channelId || unknownChannelLabel
  return `${guild} / ${channel}`
}

function shortText(value: string, maxLength = 48): string {
  if (!value) {
    return '--'
  }
  if (value.length <= maxLength) {
    return value
  }
  return `${value.slice(0, maxLength - 3)}...`
}

function stringifyValue(value: unknown): string {
  if (value === undefined || value === null || value === '') {
    return '--'
  }
  if (typeof value === 'string') {
    return value
  }

  try {
    return JSON.stringify(value, null, 2)
  } catch {
    return String(value)
  }
}

function matchesMemberDimensions(
  member: MemberRecord,
  filters: MemberDimensionFilters,
): boolean {
  if (filters.selectedGuild && member.guildId !== filters.selectedGuild) {
    return false
  }
  if (filters.selectedChannel && member.channelId !== filters.selectedChannel) {
    return false
  }
  if (
    filters.selectedAccount &&
    member.sourceAccountIdentityId !== filters.selectedAccount
  ) {
    return false
  }
  if (filters.selectedDevice && member.sourceDeviceId !== filters.selectedDevice) {
    return false
  }
  return true
}

function memberSearchHaystack(member: MemberRecord): string {
  return [
    member.discordUserId,
    member.username,
    member.globalName,
    member.guildName,
    member.channelName,
    member.sourceAccountLabel,
    member.sourceAccountIdentityId,
    member.sourceDeviceLabel,
    member.sourceDeviceId,
  ]
    .join(' ')
    .toLowerCase()
}

function uniqueMembersByDiscordId(items: MemberRecord[]): MemberRecord[] {
  const latestById = new Map<string, MemberRecord>()

  items.forEach((item) => {
    const key = item.discordUserId || item.recordId
    const current = latestById.get(key)
    if (!current || (item.recTime || '').localeCompare(current.recTime || '') > 0) {
      latestById.set(key, item)
    }
  })

  return Array.from(latestById.values()).sort((left, right) =>
    (right.recTime || '').localeCompare(left.recTime || ''),
  )
}

function matchesMemberFilters(
  member: MemberRecord,
  filters: MemberDimensionFilters,
  keyword: string,
): boolean {
  if (!matchesMemberDimensions(member, filters)) {
    return false
  }
  return keyword ? memberSearchHaystack(member).includes(keyword) : true
}

function sourceKeyFromMember(
  member: MemberRecord,
  sourceScope: SourceScope,
): string {
  switch (sourceScope) {
    case 'channel':
      return member.channelId
    case 'account':
      return member.sourceAccountIdentityId
    case 'device':
      return member.sourceDeviceId
    case 'guild':
    default:
      return member.guildId
  }
}

function sourceKeyFromBucket(bucket: MemberSourceBucket): string {
  switch (bucket.bucketType) {
    case 'channel':
      return bucket.channelId || bucket.bucketId
    case 'account':
      return bucket.accountIdentityId || bucket.bucketId
    case 'device':
      return bucket.deviceId || bucket.bucketId
    case 'guild':
    default:
      return bucket.guildId || bucket.bucketId
  }
}

function sourceBucketTitle(
  bucket: MemberSourceBucket,
  t: ReturnType<typeof useI18n>['t'],
): string {
  switch (bucket.bucketType) {
    case 'channel':
      return bucket.channelName || bucket.channelId || t('memberResults.unknownChannel')
    case 'account':
      return (
        bucket.accountLabel ||
        bucket.accountIdentityId ||
        t('memberResults.unknownAccount')
      )
    case 'device':
      return bucket.deviceLabel || bucket.deviceId || t('memberResults.unknownDevice')
    case 'guild':
    default:
      return bucket.guildName || bucket.guildId || t('memberResults.unknownSource')
  }
}

function sourceBucketSubtitle(
  bucket: MemberSourceBucket,
  t: ReturnType<typeof useI18n>['t'],
): string {
  switch (bucket.bucketType) {
    case 'channel':
      return `${bucket.guildName || bucket.guildId || t('memberResults.unknownSource')} / ${bucket.channelId || '--'}`
    case 'account':
      return bucket.accountSessionId || bucket.accountIdentityId || '--'
    case 'device':
      return bucket.runId || bucket.deviceId || '--'
    case 'guild':
    default:
      return bucket.guildId || '--'
  }
}

function sourceBucketBadge(
  bucket: MemberSourceBucket,
  t: ReturnType<typeof useI18n>['t'],
): string {
  switch (bucket.bucketType) {
    case 'channel':
      return t('memberResults.scopeChannel')
    case 'account':
      return t('memberResults.scopeAccount')
    case 'device':
      return t('memberResults.scopeDevice')
    case 'guild':
    default:
      return t('memberResults.scopeGuild')
  }
}

function sourceBucketHaystack(bucket: MemberSourceBucket): string {
  return [
    bucket.bucketName,
    bucket.guildName,
    bucket.guildId,
    bucket.channelName,
    bucket.channelId,
    bucket.accountLabel,
    bucket.accountIdentityId,
    bucket.accountSessionId,
    bucket.deviceLabel,
    bucket.deviceId,
    bucket.runId,
  ]
    .join(' ')
    .toLowerCase()
}

function buildMemberDrawer(
  member: MemberRecord,
  t: ReturnType<typeof useI18n>['t'],
  locale: 'zh-CN' | 'en-US',
) {
  return {
    title: memberDisplayName(member),
    subtitle: memberSourceSummary(
      member,
      t('memberResults.unknownSource'),
      t('memberResults.unknownChannel'),
    ),
    badge: member.discordUserId || t('common.members'),
    tone: 'info' as const,
    sections: [
      {
        title: t('common.identity'),
        rows: [
          { label: t('common.discordId'), value: member.discordUserId || '--' },
          { label: t('memberResults.columnUsername'), value: member.username || '--' },
          { label: t('memberResults.columnGlobalName'), value: member.globalName || '--' },
          {
            label: t('memberResults.columnJoinedAt'),
            value: formatDateTime(member.joinedAt, locale),
          },
          {
            label: t('memberResults.columnCollectedAt'),
            value: formatDateTime(member.recTime, locale),
          },
        ],
      },
      {
        title: t('memberResults.detailSourceTitle'),
        rows: [
          { label: t('common.guild'), value: member.guildName || member.guildId || '--' },
          { label: t('common.channel'), value: member.channelName || member.channelId || '--' },
          {
            label: t('common.account'),
            value:
              member.sourceAccountLabel ||
              member.sourceAccountIdentityId ||
              '--',
          },
          {
            label: t('accounts.deviceLabel'),
            value: member.sourceDeviceLabel || member.sourceDeviceId || '--',
          },
          { label: t('memberResults.fieldGuildId'), value: member.guildId || '--' },
          { label: t('memberResults.fieldChannelId'), value: member.channelId || '--' },
          {
            label: t('memberResults.fieldSourceAccountIdentityId'),
            value: member.sourceAccountIdentityId || '--',
          },
          {
            label: t('memberResults.fieldSourceAccountSessionId'),
            value: member.sourceAccountSessionId || '--',
          },
          {
            label: t('memberResults.fieldSourceDeviceId'),
            value: member.sourceDeviceId || '--',
          },
          {
            label: t('memberResults.fieldSourceRunId'),
            value: member.sourceRunId || '--',
          },
        ],
      },
      {
        title: t('memberResults.detailSupplementaryTitle'),
        rows: [
          { label: t('memberResults.fieldSignature'), value: member.userSign || '--' },
          {
            label: t('memberResults.fieldAvatar'),
            value: buildDiscordAvatarUrl(member.discordUserId, member.avatar) || '--',
          },
        ],
      },
      {
        title: t('memberResults.detailClientStatusTitle'),
        code: stringifyValue(member.rawClientStatusData),
      },
      {
        title: t('memberResults.detailTagsTitle'),
        code: stringifyValue(member.rawTags),
      },
      {
        title: member.rawExtraTruncated
          ? t('memberResults.detailRawExtraTruncatedTitle')
          : t('memberResults.detailRawExtraTitle'),
        code: member.rawExtraPreview || '--',
      },
    ],
  }
}

function buildSourceBucketDrawer(
  bucket: MemberSourceBucket,
  t: ReturnType<typeof useI18n>['t'],
  locale: 'zh-CN' | 'en-US',
) {
  return {
    title: sourceBucketTitle(bucket, t),
    subtitle: sourceBucketSubtitle(bucket, t),
    badge: sourceBucketBadge(bucket, t),
    tone: 'info' as const,
    sections: [
      {
        title: t('common.resultSummary'),
        rows: [
          {
            label: t('memberResults.metricDedupedCount'),
            value: formatNumber(bucket.dedupedCount, locale),
          },
          {
            label: t('memberResults.metricRawCount'),
            value: formatNumber(bucket.rawCount, locale),
          },
          { label: t('common.updated'), value: formatDateTime(bucket.latestAt, locale) },
        ],
      },
      {
        title: t('memberResults.detailSourceTitle'),
        rows: [
          { label: t('common.guild'), value: bucket.guildName || bucket.guildId || '--' },
          { label: t('common.channel'), value: bucket.channelName || bucket.channelId || '--' },
          {
            label: t('common.account'),
            value:
              bucket.accountLabel ||
              bucket.accountIdentityId ||
              '--',
          },
          {
            label: t('accounts.deviceLabel'),
            value: bucket.deviceLabel || bucket.deviceId || '--',
          },
          { label: t('memberResults.fieldGuildId'), value: bucket.guildId || '--' },
          { label: t('memberResults.fieldChannelId'), value: bucket.channelId || '--' },
          {
            label: t('memberResults.fieldSourceAccountIdentityId'),
            value: bucket.accountIdentityId || '--',
          },
          {
            label: t('memberResults.fieldSourceAccountSessionId'),
            value: bucket.accountSessionId || '--',
          },
          {
            label: t('memberResults.fieldSourceDeviceId'),
            value: bucket.deviceId || '--',
          },
          {
            label: t('memberResults.fieldSourceRunId'),
            value: bucket.runId || '--',
          },
        ],
      },
    ],
  }
}

function escapeCsvValue(value: unknown): string {
  const raw =
    value === undefined || value === null
      ? ''
      : typeof value === 'string'
        ? value
        : JSON.stringify(value)
  const normalized = raw.replace(/\r?\n/g, ' ')
  return `"${normalized.replace(/"/g, '""')}"`
}

function downloadCsv(filename: string, rows: unknown[][]): void {
  const content = rows.map((row) => row.map(escapeCsvValue).join(',')).join('\r\n')
  const blob = new Blob([`\uFEFF${content}`], { type: 'text/csv;charset=utf-8;' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  document.body.appendChild(link)
  link.click()
  document.body.removeChild(link)
  URL.revokeObjectURL(url)
}

function timestampFilenamePart(): string {
  return new Date().toISOString().replace(/[:.]/g, '-')
}

export default function MemberResultsPage() {
  const { t, locale } = useI18n()
  const { model, openDrawer } = useAppState()
  const [searchParams, setSearchParams] = useSearchParams()

  const view = normalizeMemberView(searchParams.get('view'))
  const sourceScope = normalizeSourceScope(searchParams.get('scope'))
  const keywordValue = searchParams.get('q') ?? ''
  const selectedGuild = searchParams.get('guild') ?? ''
  const selectedChannel = searchParams.get('channel') ?? ''
  const selectedAccount = searchParams.get('account') ?? ''
  const selectedDevice = searchParams.get('device') ?? ''

  const memberResults = model?.members ?? emptyMemberResultsModel()
  const keyword = keywordValue.trim().toLowerCase()

  const filters: MemberDimensionFilters = {
    selectedGuild,
    selectedChannel,
    selectedAccount,
    selectedDevice,
  }

  const guildOptions = memberResults.guildBuckets
  const channelOptions = useMemo(
    () =>
      memberResults.channelBuckets.filter((item) =>
        selectedGuild ? item.guildId === selectedGuild : true,
      ),
    [memberResults.channelBuckets, selectedGuild],
  )
  const accountOptions = memberResults.accountBuckets
  const deviceOptions = memberResults.deviceBuckets

  const filteredDedupedRows = useMemo(
    () =>
      memberResults.dedupedItems.filter((item) =>
        matchesMemberFilters(item, filters, keyword),
      ),
    [filters, keyword, memberResults.dedupedItems],
  )

  const filteredRawRows = useMemo(
    () =>
      memberResults.rawItems.filter((item) =>
        matchesMemberFilters(item, filters, keyword),
      ),
    [filters, keyword, memberResults.rawItems],
  )

  const filteredFallbackRawRows = useMemo(() => {
    if (!selectedChannel || filteredRawRows.length > 0) {
      return []
    }

    return memberResults.fallbackRawItems.filter((item) =>
      matchesMemberFilters(item, filters, keyword),
    )
  }, [
    filters,
    filteredRawRows.length,
    keyword,
    memberResults.fallbackRawItems,
    selectedChannel,
  ])

  const effectiveRawRows = filteredRawRows.length > 0 ? filteredRawRows : filteredFallbackRawRows
  const effectiveDedupedRows =
    selectedChannel && filteredDedupedRows.length === 0 && filteredFallbackRawRows.length > 0
      ? uniqueMembersByDiscordId(filteredFallbackRawRows)
      : filteredDedupedRows

  const rawRowsForSourceScope = useMemo(
    () =>
      memberResults.rawItems.filter((item) =>
        matchesMemberDimensions(item, filters),
      ),
    [filters, memberResults.rawItems],
  )

  const filteredSourceRows = useMemo(() => {
    const buckets =
      sourceScope === 'channel'
        ? memberResults.channelBuckets
        : sourceScope === 'account'
          ? memberResults.accountBuckets
          : sourceScope === 'device'
            ? memberResults.deviceBuckets
            : memberResults.guildBuckets

    const allowedBucketIds = new Set(
      rawRowsForSourceScope
        .map((item) => sourceKeyFromMember(item, sourceScope))
        .filter(Boolean),
    )

    return buckets.filter((item) => {
      const bucketKey = sourceKeyFromBucket(item)
      if (allowedBucketIds.size > 0 && !allowedBucketIds.has(bucketKey)) {
        return false
      }
      return keyword ? sourceBucketHaystack(item).includes(keyword) : true
    })
  }, [
    keyword,
    memberResults.accountBuckets,
    memberResults.channelBuckets,
    memberResults.deviceBuckets,
    memberResults.guildBuckets,
    rawRowsForSourceScope,
    sourceScope,
  ])

  if (!model) {
    return (
      <PlaceholderState
        title={t('app.loadingTitle')}
        message={t('app.loadingMessage')}
        tone="info"
      />
    )
  }

  const updateParams = (updates: Record<string, string | undefined>) => {
    const next = new URLSearchParams(searchParams)
    Object.entries(updates).forEach(([key, value]) => {
      if (!value || value === allFilterValue) {
        next.delete(key)
        return
      }
      next.set(key, value)
    })
    setSearchParams(next)
  }

  const exportCurrentView = () => {
    const filename = `member-results-${view}-${timestampFilenamePart()}.csv`

    if (view === 'sources') {
      downloadCsv(filename, [
        [
          t('memberResults.columnSource'),
          t('common.account'),
          t('accounts.deviceLabel'),
          t('common.guild'),
          t('common.channel'),
          t('memberResults.metricDedupedCount'),
          t('memberResults.metricRawCount'),
          t('common.updated'),
        ],
        ...filteredSourceRows.map((item) => [
          sourceBucketTitle(item, t),
          item.accountLabel || item.accountIdentityId,
          item.deviceLabel || item.deviceId,
          item.guildName || item.guildId,
          item.channelName || item.channelId,
          item.dedupedCount,
          item.rawCount,
          item.latestAt ?? '',
        ]),
      ])
      return
    }

    const rows = view === 'raw' ? effectiveRawRows : effectiveDedupedRows
    downloadCsv(filename, [
      [
        t('common.discordId'),
        t('memberResults.columnUsername'),
        t('memberResults.columnGlobalName'),
        t('common.account'),
        t('accounts.deviceLabel'),
        t('common.guild'),
        t('common.channel'),
        t('memberResults.columnJoinedAt'),
        t('memberResults.columnCollectedAt'),
        t('memberResults.fieldSignature'),
      ],
      ...rows.map((item) => [
        item.discordUserId,
        item.username,
        item.globalName,
        item.sourceAccountLabel || item.sourceAccountIdentityId,
        item.sourceDeviceLabel || item.sourceDeviceId,
        item.guildName || item.guildId,
        item.channelName || item.channelId,
        item.joinedAt,
        item.recTime,
        item.userSign,
      ]),
    ])
  }

  const memberColumns: DataTableColumn<MemberRecord>[] = [
    {
      key: 'identity',
      header: t('memberResults.columnIdentity'),
      render: (row) => (
        <div className="member-identity-cell">
          <div className="member-identity-cell__avatar">
            {buildDiscordAvatarUrl(row.discordUserId, row.avatar) ? (
              <img
                src={buildDiscordAvatarUrl(row.discordUserId, row.avatar)}
                alt={memberDisplayName(row)}
              />
            ) : (
              <span>{memberDisplayName(row).slice(0, 1).toUpperCase()}</span>
            )}
          </div>
          <div className="table-title-cell">
            <strong>{memberDisplayName(row)}</strong>
            <span>{row.discordUserId}</span>
          </div>
        </div>
      ),
    },
    {
      key: 'username',
      header: t('memberResults.columnUsername'),
      render: (row) => row.username || '--',
    },
    {
      key: 'source',
      header: t('memberResults.columnSource'),
      render: (row) => (
        <div className="table-title-cell">
          <strong>{row.guildName || row.guildId || t('memberResults.unknownSource')}</strong>
          <span>{row.channelName || row.channelId || t('memberResults.unknownChannel')}</span>
          <span>
            {(row.sourceAccountLabel || row.sourceAccountIdentityId || t('memberResults.unknownAccount'))}
            {' / '}
            {(row.sourceDeviceLabel || row.sourceDeviceId || t('memberResults.unknownDevice'))}
          </span>
        </div>
      ),
    },
    {
      key: 'joined',
      header: t('memberResults.columnJoinedAt'),
      render: (row) => formatDateTime(row.joinedAt, locale),
    },
    {
      key: 'collected',
      header: t('memberResults.columnCollectedAt'),
      render: (row) => formatDateTime(row.recTime, locale),
    },
    {
      key: 'sign',
      header: t('memberResults.columnSignature'),
      render: (row) => shortText(row.userSign),
    },
  ]

  const sourceColumns: DataTableColumn<MemberSourceBucket>[] = [
    {
      key: 'source',
      header: t('memberResults.columnSource'),
      render: (row) => (
        <div className="table-title-cell">
          <strong>{sourceBucketTitle(row, t)}</strong>
          <span>{sourceBucketSubtitle(row, t)}</span>
          <span>
            {(row.accountLabel || row.accountIdentityId || row.deviceLabel || row.deviceId || '--')}
          </span>
        </div>
      ),
    },
    {
      key: 'deduped',
      header: t('memberResults.metricDedupedCount'),
      render: (row) => formatNumber(row.dedupedCount, locale),
    },
    {
      key: 'raw',
      header: t('memberResults.metricRawCount'),
      render: (row) => formatNumber(row.rawCount, locale),
    },
    {
      key: 'updated',
      header: t('common.updated'),
      render: (row) => formatDateTime(row.latestAt, locale),
    },
    {
      key: 'action',
      header: t('memberResults.columnAction'),
      render: (row) => (
        <button
          className="table-action-button"
          onClick={(event) => {
            event.stopPropagation()

            const updates: Record<string, string | undefined> = {
              view: 'deduped',
            }

            switch (row.bucketType) {
              case 'channel':
                updates.guild = row.guildId || undefined
                updates.channel = row.channelId || undefined
                break
              case 'account':
                updates.account = row.accountIdentityId || undefined
                break
              case 'device':
                updates.device = row.deviceId || undefined
                break
              case 'guild':
              default:
                updates.guild = row.guildId || undefined
                updates.channel = undefined
                break
            }

            updateParams(updates)
          }}
        >
          {t('memberResults.viewMembers')}
        </button>
      ),
    },
  ]

  const hasMemberResults =
    memberResults.rawCount > 0 ||
    memberResults.dedupedCount > 0 ||
    memberResults.guildBuckets.length > 0

  return (
    <div className="page-stack">
      <section className="page-header surface-card">
        <div>
          <span className="eyebrow">{t('memberResults.headerEyebrow')}</span>
          <h1>{t('memberResults.headerTitle')}</h1>
          <p>{t('memberResults.headerDescription')}</p>
        </div>
        <div className="page-header__actions">
          <button className="ghost-button" onClick={exportCurrentView}>
            {t('memberResults.exportCsv')}
          </button>
        </div>
      </section>

      <section className="summary-grid">
        <SummaryCard
          title={t('memberResults.metricDedupedCount')}
          value={formatNumber(memberResults.dedupedCount, locale)}
          meta={t('memberResults.metricDedupedMeta')}
          tone="positive"
        />
        <SummaryCard
          title={t('memberResults.metricGlobalDedupedCount')}
          value={formatNumber(memberResults.globalDedupedCount, locale)}
          meta={t('memberResults.metricGlobalDedupedMeta')}
          tone="info"
        />
        <SummaryCard
          title={t('memberResults.metricRawCount')}
          value={formatNumber(memberResults.rawCount, locale)}
          meta={t('memberResults.metricRawMeta')}
          tone="info"
        />
        <SummaryCard
          title={t('memberResults.metricDuplicateCount')}
          value={formatNumber(memberResults.duplicateCount, locale)}
          meta={t('memberResults.metricDuplicateMeta')}
          tone="warning"
        />
        <SummaryCard
          title={t('memberResults.metricGuildCoverage')}
          value={formatNumber(memberResults.guildCoverageCount, locale)}
          meta={t('memberResults.metricGuildCoverageMeta')}
          tone="neutral"
        />
        <SummaryCard
          title={t('memberResults.metricChannelCoverage')}
          value={formatNumber(memberResults.channelCoverageCount, locale)}
          meta={t('memberResults.metricChannelCoverageMeta')}
          tone="neutral"
        />
        <SummaryCard
          title={t('memberResults.metricAccountCoverage')}
          value={formatNumber(memberResults.accountCoverageCount, locale)}
          meta={t('memberResults.metricAccountCoverageMeta')}
          tone="neutral"
        />
        <SummaryCard
          title={t('memberResults.metricDeviceCoverage')}
          value={formatNumber(memberResults.deviceCoverageCount, locale)}
          meta={t('memberResults.metricDeviceCoverageMeta')}
          tone="neutral"
        />
      </section>

      <section className="surface-card member-results-toolbar">
        <div className="member-results-toolbar__group">
          <span className="eyebrow">{t('memberResults.viewLabel')}</span>
          <div className="segmented-control">
            {(['deduped', 'raw', 'sources'] as MemberView[]).map((item) => (
              <button
                key={item}
                className={
                  item === view
                    ? 'segmented-control__item segmented-control__item--active'
                    : 'segmented-control__item'
                }
                onClick={() => updateParams({ view: item })}
              >
                {item === 'deduped'
                  ? t('memberResults.viewDeduped')
                  : item === 'raw'
                    ? t('memberResults.viewRaw')
                    : t('memberResults.viewSources')}
              </button>
            ))}
          </div>
        </div>
        {view === 'sources' ? (
          <div className="member-results-toolbar__group">
            <span className="eyebrow">{t('memberResults.scopeLabel')}</span>
            <div className="segmented-control">
              {(['guild', 'channel', 'account', 'device'] as SourceScope[]).map(
                (item) => (
                  <button
                    key={item}
                    className={
                      item === sourceScope
                        ? 'segmented-control__item segmented-control__item--active'
                        : 'segmented-control__item'
                    }
                    onClick={() => updateParams({ scope: item })}
                  >
                    {item === 'guild'
                      ? t('memberResults.scopeGuild')
                      : item === 'channel'
                        ? t('memberResults.scopeChannel')
                        : item === 'account'
                          ? t('memberResults.scopeAccount')
                          : t('memberResults.scopeDevice')}
                  </button>
                ),
              )}
            </div>
          </div>
        ) : null}
        <div className="member-results-toolbar__stamp">
          <span>{t('memberResults.metricUpdatedAt')}</span>
          <strong>{formatDateTime(memberResults.updatedAt, locale)}</strong>
        </div>
      </section>

      <FilterBar
        title={t('memberResults.filtersTitle')}
        searchValue={keywordValue}
        onSearchChange={(value) => updateParams({ q: value || undefined })}
        searchPlaceholder={t('memberResults.searchPlaceholder')}
      >
        <label className="field-select">
          <span>{t('common.guild')}</span>
          <select
            value={selectedGuild || allFilterValue}
            onChange={(event) =>
              updateParams({
                guild:
                  event.target.value === allFilterValue ? undefined : event.target.value,
                channel: undefined,
              })
            }
          >
            <option value={allFilterValue}>{t('common.all')}</option>
            {guildOptions.map((item) => (
              <option key={item.bucketId} value={item.guildId}>
                {item.guildName || item.guildId}
              </option>
            ))}
          </select>
        </label>
        <label className="field-select">
          <span>{t('common.channel')}</span>
          <select
            value={selectedChannel || allFilterValue}
            disabled={view === 'sources' && sourceScope !== 'channel'}
            onChange={(event) =>
              updateParams({
                channel:
                  event.target.value === allFilterValue ? undefined : event.target.value,
              })
            }
          >
            <option value={allFilterValue}>{t('common.all')}</option>
            {channelOptions.map((item) => (
              <option key={item.bucketId} value={item.channelId}>
                {item.channelName || item.channelId}
              </option>
            ))}
          </select>
        </label>
        <label className="field-select">
          <span>{t('common.account')}</span>
          <select
            value={selectedAccount || allFilterValue}
            onChange={(event) =>
              updateParams({
                account:
                  event.target.value === allFilterValue ? undefined : event.target.value,
              })
            }
          >
            <option value={allFilterValue}>{t('common.all')}</option>
            {accountOptions.map((item) => (
              <option key={item.bucketId} value={item.accountIdentityId || item.bucketId}>
                {item.accountLabel || item.accountIdentityId || item.bucketId}
              </option>
            ))}
          </select>
        </label>
        <label className="field-select">
          <span>{t('accounts.deviceLabel')}</span>
          <select
            value={selectedDevice || allFilterValue}
            onChange={(event) =>
              updateParams({
                device:
                  event.target.value === allFilterValue ? undefined : event.target.value,
              })
            }
          >
            <option value={allFilterValue}>{t('common.all')}</option>
            {deviceOptions.map((item) => (
              <option key={item.bucketId} value={item.deviceId || item.bucketId}>
                {item.deviceLabel || item.deviceId || item.bucketId}
              </option>
            ))}
          </select>
        </label>
      </FilterBar>

      {!hasMemberResults ? (
        <PlaceholderState
          title={t('memberResults.emptyRuntimeTitle')}
          message={t('memberResults.emptyRuntimeMessage')}
          tone="info"
        />
      ) : view === 'sources' ? (
        <DataTable
          columns={sourceColumns}
          rows={filteredSourceRows}
          rowKey={(row) => `${row.bucketType}:${row.bucketId}`}
          emptyTitle={t('memberResults.emptyTitle')}
          emptyMessage={t('memberResults.emptyMessage')}
          onRowClick={(row) => openDrawer(buildSourceBucketDrawer(row, t, locale))}
        />
      ) : (
        <DataTable
          columns={memberColumns}
          rows={view === 'raw' ? effectiveRawRows : effectiveDedupedRows}
          rowKey={(row) => row.recordId}
          emptyTitle={t('memberResults.emptyTitle')}
          emptyMessage={t('memberResults.emptyMessage')}
          onRowClick={(row) => openDrawer(buildMemberDrawer(row, t, locale))}
        />
      )}
    </div>
  )
}
