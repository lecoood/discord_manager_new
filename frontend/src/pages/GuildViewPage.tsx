import { useMemo, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { appRoutes } from '../app/navigation'
import { useAppState } from '../app/useAppState'
import DataTable, { type DataTableColumn } from '../components/DataTable'
import FilterBar from '../components/FilterBar'
import PlaceholderState from '../components/PlaceholderState'
import { StatePill } from '../components/StatusBadge'
import { useI18n } from '../i18n'
import { formatDateTime, formatNumber } from '../lib/format'
import type { GuildCollectionSummary } from '../types'

function formatOptionalCount(
  value: number | undefined,
  pendingLabel: string,
  locale: 'zh-CN' | 'en-US',
) {
  return value === undefined ? pendingLabel : formatNumber(value, locale)
}

function buildGuildDrawer(
  guild: GuildCollectionSummary,
  t: ReturnType<typeof useI18n>['t'],
  locale: 'zh-CN' | 'en-US',
) {
  return {
    title: guild.guildName,
    subtitle: `${guild.initialSelectedChannelName} -> ${guild.finalCompletedChannelName}`,
    badge: guild.completionJudgment,
    tone: guild.resultTone,
    sections: [
      {
        title: t('common.resultSummary'),
        rows: [
          { label: t('common.channel'), value: `${guild.totalChannels}` },
          { label: t('dashboard.metricChannelProgress'), value: `${guild.successCount}` },
          { label: t('dashboard.metricFailed'), value: `${guild.failureCount}` },
          {
            label: t('common.finalMembers'),
            value: formatNumber(guild.finalChannelUniqueMembers, locale),
          },
          {
            label: t('common.reportedTotal'),
            value: formatOptionalCount(guild.finalChannelReportedTotal, t('common.pending'), locale),
          },
          {
            label: t('common.gap'),
            value: formatOptionalCount(guild.finalChannelGap, t('common.pending'), locale),
          },
        ],
      },
      {
        title: t('common.alerts'),
        text: guild.alerts.length > 0 ? guild.alerts.join('; ') : '--',
      },
    ],
  }
}

export default function GuildViewPage() {
  const { t, locale } = useI18n()
  const { model, openDrawer } = useAppState()
  const navigate = useNavigate()
  const [search, setSearch] = useState('')
  const [status, setStatus] = useState('all')

  const filteredRows = useMemo(() => {
    if (!model) {
      return []
    }

    const keyword = search.trim().toLowerCase()
    return model.guilds.filter((item) => {
      const matchStatus = status === 'all' || item.completionJudgment === status
      const haystack = [
        item.guildName,
        item.initialSelectedChannelName,
        item.finalCompletedChannelName,
      ]
        .join(' ')
        .toLowerCase()
      const matchSearch = keyword ? haystack.includes(keyword) : true

      return matchStatus && matchSearch
    })
  }, [model, search, status])

  if (!model) {
    return (
      <PlaceholderState
        title={t('app.loadingTitle')}
        message={t('app.loadingMessage')}
        tone="info"
      />
    )
  }

  const columns: DataTableColumn<GuildCollectionSummary>[] = [
    {
      key: 'guild',
      header: t('guildView.columnGuild'),
      render: (row) => (
        <div className="table-title-cell">
          <strong>{row.guildName}</strong>
          <span>{row.guildId}</span>
        </div>
      ),
    },
    {
      key: 'channels',
      header: t('guildView.columnChannelPath'),
      render: (row) => (
        <div className="table-title-cell">
          <strong>{row.initialSelectedChannelName}</strong>
          <span>{t('guildView.finalPrefix', { value: row.finalCompletedChannelName })}</span>
        </div>
      ),
    },
    {
      key: 'progress',
      header: t('guildView.columnProgress'),
      render: (row) => `${row.successCount}/${row.totalChannels}`,
    },
    {
      key: 'members',
      header: t('guildView.columnFinalMembers'),
      render: (row) => formatNumber(row.finalChannelUniqueMembers, locale),
    },
    {
      key: 'reported',
      header: t('guildView.columnReportedTotal'),
      render: (row) => formatOptionalCount(row.finalChannelReportedTotal, t('common.pending'), locale),
    },
    {
      key: 'gap',
      header: t('guildView.columnGap'),
      render: (row) => formatOptionalCount(row.finalChannelGap, t('common.pending'), locale),
    },
    {
      key: 'status',
      header: t('guildView.columnStatus'),
      render: (row) => (
        <StatePill tone={row.resultTone} label={row.completionJudgment} />
      ),
    },
    {
      key: 'updated',
      header: t('guildView.columnUpdated'),
      render: (row) => formatDateTime(row.lastUpdate, locale),
    },
    {
      key: 'action',
      header: t('memberResults.columnAction'),
      render: (row) => (
        <button
          className="table-action-button"
          onClick={(event) => {
            event.stopPropagation()
            navigate(`${appRoutes.members}?guild=${encodeURIComponent(row.guildId)}`)
          }}
        >
          {t('memberResults.viewMembers')}
        </button>
      ),
    },
  ]

  return (
    <div className="page-stack">
      <section className="page-header surface-card">
        <div>
          <span className="eyebrow">{t('guildView.headerEyebrow')}</span>
          <h1>{t('guildView.headerTitle')}</h1>
          <p>{t('guildView.headerDescription')}</p>
        </div>
      </section>

      <FilterBar
        title={t('guildView.filtersTitle')}
        searchValue={search}
        onSearchChange={setSearch}
        searchPlaceholder={t('guildView.searchPlaceholder')}
      >
        <label className="field-select">
          <span>{t('common.status')}</span>
          <select value={status} onChange={(event) => setStatus(event.target.value)}>
            <option value="all">{t('common.all')}</option>
            <option value={t('guildView.statusComplete')}>{t('guildView.statusComplete')}</option>
            <option value={t('guildView.statusPartial')}>{t('guildView.statusPartial')}</option>
            <option value={t('guildView.statusFailed')}>{t('guildView.statusFailed')}</option>
          </select>
        </label>
      </FilterBar>

      <DataTable
        columns={columns}
        rows={filteredRows}
        rowKey={(row) => row.guildId}
        emptyTitle={t('guildView.emptyTitle')}
        emptyMessage={t('guildView.emptyMessage')}
        onRowClick={(row) => openDrawer(buildGuildDrawer(row, t, locale))}
      />
    </div>
  )
}
