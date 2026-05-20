import { useMemo, useState } from 'react'
import { useAppState } from '../app/useAppState'
import DataTable, { type DataTableColumn } from '../components/DataTable'
import FilterBar from '../components/FilterBar'
import PlaceholderState from '../components/PlaceholderState'
import { StatusBadge } from '../components/StatusBadge'
import { useI18n } from '../i18n'
import { formatFullDateTime } from '../lib/format'
import type { DrawerPanel, LogEntry, Tone } from '../types'

function buildLogDrawer(
  entry: LogEntry,
  t: ReturnType<typeof useI18n>['t'],
  locale: 'zh-CN' | 'en-US',
): DrawerPanel {
  const tone: Tone =
    entry.level === 'error'
      ? 'critical'
      : entry.level === 'warning'
        ? 'warning'
        : 'info'

  return {
    title: entry.message,
    subtitle: `${entry.module} / ${formatFullDateTime(entry.time, locale)}`,
    badge: entry.level,
    tone,
    sections: [
      {
        title: t('common.context'),
        rows: [
          { label: t('common.account'), value: entry.accountId || '--' },
          { label: t('common.guild'), value: entry.guildName || entry.guildId || '--' },
          { label: t('common.channel'), value: entry.channelName || entry.channelId || '--' },
        ],
      },
      {
        title: t('common.payload'),
        code: entry.detail,
      },
    ],
  }
}

function getThreshold(timeRange: string, latestTimestamp: number): number | null {
  if (!latestTimestamp || timeRange === 'all') {
    return null
  }

  if (timeRange === '15m') {
    return latestTimestamp - 15 * 60 * 1000
  }
  if (timeRange === '1h') {
    return latestTimestamp - 60 * 60 * 1000
  }
  if (timeRange === '6h') {
    return latestTimestamp - 6 * 60 * 60 * 1000
  }
  return latestTimestamp - 24 * 60 * 60 * 1000
}

export default function LogCenterPage() {
  const { t, locale } = useI18n()
  const { model, openDrawer } = useAppState()
  const [search, setSearch] = useState('')
  const [level, setLevel] = useState('all')
  const [module, setModule] = useState('all')
  const [account, setAccount] = useState('all')
  const [guild, setGuild] = useState('all')
  const [channel, setChannel] = useState('all')
  const [timeRange, setTimeRange] = useState('24h')
  const [page, setPage] = useState(1)
  const pageSize = 12

  const accountOptions = useMemo(
    () =>
      Array.from(
        new Set((model?.logs ?? []).map((item) => item.accountId).filter(Boolean)),
      ) as string[],
    [model],
  )

  const guildOptions = useMemo(
    () =>
      Array.from(
        new Map(
          (model?.logs ?? [])
            .filter((item) => item.guildId || item.guildName)
            .map((item) => [
              item.guildId || item.guildName || '',
              {
                value: item.guildId || item.guildName || '',
                label: item.guildName || item.guildId || '',
              },
            ]),
        ).values(),
      ),
    [model],
  )

  const channelOptions = useMemo(
    () =>
      Array.from(
        new Map(
          (model?.logs ?? [])
            .filter((item) => item.channelId || item.channelName)
            .map((item) => [
              item.channelId || item.channelName || '',
              {
                value: item.channelId || item.channelName || '',
                label: item.channelName || item.channelId || '',
              },
            ]),
        ).values(),
      ),
    [model],
  )

  const filteredRows = useMemo(() => {
    if (!model) {
      return []
    }

    const keyword = search.trim().toLowerCase()
    const latestTimestamp = new Date(model.logs[0]?.time ?? 0).getTime()
    const threshold = getThreshold(timeRange, latestTimestamp)

    return model.logs.filter((item) => {
      const matchLevel = level === 'all' || item.level === level
      const matchModule = module === 'all' || item.module === module
      const matchAccount = account === 'all' || (item.accountId || '') === account
      const matchGuild =
        guild === 'all' || (item.guildId || item.guildName || '') === guild
      const matchChannel =
        channel === 'all' || (item.channelId || item.channelName || '') === channel
      const haystack = [
        item.message,
        item.module,
        item.accountId,
        item.guildName,
        item.guildId,
        item.channelName,
        item.channelId,
      ]
        .join(' ')
        .toLowerCase()
      const matchSearch = keyword ? haystack.includes(keyword) : true
      const matchTime =
        threshold === null || new Date(item.time).getTime() >= threshold

      return (
        matchLevel &&
        matchModule &&
        matchAccount &&
        matchGuild &&
        matchChannel &&
        matchSearch &&
        matchTime
      )
    })
  }, [account, channel, guild, level, model, module, search, timeRange])

  const pagedRows = useMemo(() => {
    const start = (page - 1) * pageSize
    return filteredRows.slice(start, start + pageSize)
  }, [filteredRows, page])

  if (!model) {
    return (
      <PlaceholderState
        title={t('app.loadingTitle')}
        message={t('app.loadingMessage')}
        tone="info"
      />
    )
  }

  const columns: DataTableColumn<LogEntry>[] = [
    {
      key: 'time',
      header: t('logCenter.columnTime'),
      render: (row) => formatFullDateTime(row.time, locale),
    },
    {
      key: 'level',
      header: t('logCenter.columnLevel'),
      render: (row) => (
        <StatusBadge
          tone={
            row.level === 'error'
              ? 'critical'
              : row.level === 'warning'
                ? 'warning'
                : 'info'
          }
        >
          {row.level}
        </StatusBadge>
      ),
    },
    {
      key: 'module',
      header: t('logCenter.columnModule'),
      render: (row) => row.module,
    },
    {
      key: 'account',
      header: t('logCenter.columnAccount'),
      render: (row) => row.accountId || '--',
    },
    {
      key: 'target',
      header: t('logCenter.columnTarget'),
      render: (row) =>
        [row.guildName || row.guildId, row.channelName || row.channelId]
          .filter(Boolean)
          .join(' / ') || '--',
    },
    {
      key: 'message',
      header: t('logCenter.columnMessage'),
      render: (row) => row.message,
    },
  ]

  const totalPages = Math.max(Math.ceil(filteredRows.length / pageSize), 1)

  return (
    <div className="page-stack">
      <section className="page-header surface-card">
        <div>
          <span className="eyebrow">{t('logCenter.headerEyebrow')}</span>
          <h1>{t('logCenter.headerTitle')}</h1>
          <p>{t('logCenter.headerDescription')}</p>
        </div>
      </section>

      <FilterBar
        title={t('logCenter.filtersTitle')}
        searchValue={search}
        onSearchChange={(value) => {
          setSearch(value)
          setPage(1)
        }}
        searchPlaceholder={t('logCenter.searchPlaceholder')}
      >
        <label className="field-select">
          <span>{t('common.level')}</span>
          <select
            value={level}
            onChange={(event) => {
              setLevel(event.target.value)
              setPage(1)
            }}
          >
            <option value="all">{t('common.all')}</option>
            <option value="info">info</option>
            <option value="warning">warning</option>
            <option value="error">error</option>
          </select>
        </label>
        <label className="field-select">
          <span>{t('common.module')}</span>
          <select
            value={module}
            onChange={(event) => {
              setModule(event.target.value)
              setPage(1)
            }}
          >
            <option value="all">{t('common.all')}</option>
            {Array.from(new Set(model.logs.map((item) => item.module))).map((value) => (
              <option key={value} value={value}>
                {value}
              </option>
            ))}
          </select>
        </label>
        <label className="field-select">
          <span>{t('common.account')}</span>
          <select
            value={account}
            onChange={(event) => {
              setAccount(event.target.value)
              setPage(1)
            }}
          >
            <option value="all">{t('common.all')}</option>
            {accountOptions.map((value) => (
              <option key={value} value={value}>
                {value}
              </option>
            ))}
          </select>
        </label>
        <label className="field-select">
          <span>{t('common.guild')}</span>
          <select
            value={guild}
            onChange={(event) => {
              setGuild(event.target.value)
              setPage(1)
            }}
          >
            <option value="all">{t('common.all')}</option>
            {guildOptions.map((item) => (
              <option key={item.value} value={item.value}>
                {item.label}
              </option>
            ))}
          </select>
        </label>
        <label className="field-select">
          <span>{t('common.channel')}</span>
          <select
            value={channel}
            onChange={(event) => {
              setChannel(event.target.value)
              setPage(1)
            }}
          >
            <option value="all">{t('common.all')}</option>
            {channelOptions.map((item) => (
              <option key={item.value} value={item.value}>
                {item.label}
              </option>
            ))}
          </select>
        </label>
        <label className="field-select">
          <span>{t('common.timeRange')}</span>
          <select
            value={timeRange}
            onChange={(event) => {
              setTimeRange(event.target.value)
              setPage(1)
            }}
          >
            <option value="15m">{t('logCenter.time15m')}</option>
            <option value="1h">{t('logCenter.time1h')}</option>
            <option value="6h">{t('logCenter.time6h')}</option>
            <option value="24h">{t('logCenter.time24h')}</option>
            <option value="all">{t('common.all')}</option>
          </select>
        </label>
      </FilterBar>

      <DataTable
        columns={columns}
        rows={pagedRows}
        rowKey={(row) => row.id}
        emptyTitle={t('logCenter.emptyTitle')}
        emptyMessage={t('logCenter.emptyMessage')}
        onRowClick={(row) => openDrawer(buildLogDrawer(row, t, locale))}
      />

      <div className="pagination-bar surface-card">
        <span>
          {t('logCenter.paginationSummary', {
            page,
            total: totalPages,
            count: filteredRows.length,
          })}
        </span>
        <div className="pagination-bar__actions">
          <button
            className="ghost-button"
            disabled={page <= 1}
            onClick={() => setPage((current) => Math.max(current - 1, 1))}
          >
            {t('common.previous')}
          </button>
          <button
            className="ghost-button"
            disabled={page >= totalPages}
            onClick={() => setPage((current) => Math.min(current + 1, totalPages))}
          >
            {t('common.next')}
          </button>
        </div>
      </div>
    </div>
  )
}
