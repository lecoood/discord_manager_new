import { useMemo, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { appRoutes } from '../app/navigation'
import { useAppState } from '../app/useAppState'
import DataTable, { type DataTableColumn } from '../components/DataTable'
import FilterBar from '../components/FilterBar'
import PlaceholderState from '../components/PlaceholderState'
import { StatePill } from '../components/StatusBadge'
import { useI18n } from '../i18n'
import { formatDateTime, formatDurationFromMs, formatNumber } from '../lib/format'
import type { ChannelCollectionTask } from '../types'

function formatOptionalCount(value: number | undefined, locale: 'zh-CN' | 'en-US') {
  return value === undefined ? '--' : formatNumber(value, locale)
}

function buildTaskDrawer(
  task: ChannelCollectionTask,
  t: ReturnType<typeof useI18n>['t'],
  locale: 'zh-CN' | 'en-US',
) {
  return {
    title: task.channelName,
    subtitle: `${task.guildName} / attempt ${task.attempt}`,
    badge: task.taskState,
    tone: task.taskTone,
    sections: [
      {
        title: t('common.taskState'),
        rows: [
          { label: t('common.progress'), value: `${task.queueIndex}/${task.queueTotal}` },
          { label: t('channelTasks.columnPages'), value: `${task.pagesCompleted}` },
          { label: t('channelTasks.columnUniqueMembers'), value: formatNumber(task.uniqueMembers, locale) },
          { label: t('common.reportedTotal'), value: formatOptionalCount(task.reportedTotal, locale) },
          { label: t('common.gap'), value: formatOptionalCount(task.gapVsReported, locale) },
          { label: t('common.elapsed'), value: formatDurationFromMs(task.durationMs, locale) },
        ],
      },
      {
        title: t('common.latestSignals'),
        rows: [
          { label: t('common.subscription'), value: task.lastSubscriptionSummary },
          { label: t('common.memberUpdate'), value: task.lastMemberUpdateSummary },
          { label: t('common.uploadContext'), value: task.uploadContextSummary },
        ],
      },
      {
        title: t('common.failureContext'),
        text: task.failureReason
          ? t('common.failureReason', { reason: task.failureReason })
          : t('common.noFailureReason'),
      },
    ],
  }
}

export default function ChannelTasksPage() {
  const { t, locale } = useI18n()
  const { model, openDrawer } = useAppState()
  const navigate = useNavigate()
  const [search, setSearch] = useState('')
  const [guild, setGuild] = useState('all')
  const [state, setState] = useState('all')

  const filteredRows = useMemo(() => {
    if (!model) {
      return []
    }

    const keyword = search.trim().toLowerCase()
    return model.channelTasks.filter((item) => {
      const matchGuild = guild === 'all' || item.guildId === guild
      const matchState = state === 'all' || item.taskState === state
      const haystack = [item.guildName, item.channelName].join(' ').toLowerCase()
      const matchSearch = keyword ? haystack.includes(keyword) : true

      return matchGuild && matchState && matchSearch
    })
  }, [guild, model, search, state])

  if (!model) {
    return (
      <PlaceholderState
        title={t('app.loadingTitle')}
        message={t('app.loadingMessage')}
        tone="info"
      />
    )
  }

  const columns: DataTableColumn<ChannelCollectionTask>[] = [
    {
      key: 'channel',
      header: t('channelTasks.columnChannel'),
      render: (row) => (
        <div className="table-title-cell">
          <strong>{row.channelName}</strong>
          <span>{row.guildName}</span>
        </div>
      ),
    },
    {
      key: 'state',
      header: t('channelTasks.columnTaskState'),
      render: (row) => <StatePill tone={row.taskTone} label={row.taskState} />,
    },
    {
      key: 'pages',
      header: t('channelTasks.columnPages'),
      render: (row) => `${row.pagesCompleted} / ${row.currentPagePosition}`,
    },
    {
      key: 'members',
      header: t('channelTasks.columnUniqueMembers'),
      render: (row) => formatNumber(row.uniqueMembers, locale),
    },
    {
      key: 'reported',
      header: t('channelTasks.columnReportedTotal'),
      render: (row) => formatOptionalCount(row.reportedTotal, locale),
    },
    {
      key: 'gap',
      header: t('channelTasks.columnGap'),
      render: (row) => formatOptionalCount(row.gapVsReported, locale),
    },
    {
      key: 'retries',
      header: t('channelTasks.columnRetries'),
      render: (row) => `${row.retries}`,
    },
    {
      key: 'updated',
      header: t('channelTasks.columnUpdated'),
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
            navigate(
              `${appRoutes.members}?view=raw&guild=${encodeURIComponent(row.guildId)}&channel=${encodeURIComponent(row.channelId)}`,
            )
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
          <span className="eyebrow">{t('channelTasks.headerEyebrow')}</span>
          <h1>{t('channelTasks.headerTitle')}</h1>
          <p>{t('channelTasks.headerDescription')}</p>
        </div>
      </section>

      <FilterBar
        title={t('channelTasks.filtersTitle')}
        searchValue={search}
        onSearchChange={setSearch}
        searchPlaceholder={t('channelTasks.searchPlaceholder')}
      >
        <label className="field-select">
          <span>{t('common.guild')}</span>
          <select value={guild} onChange={(event) => setGuild(event.target.value)}>
            <option value="all">{t('common.all')}</option>
            {model.guilds.map((item) => (
              <option key={item.guildId} value={item.guildId}>
                {item.guildName}
              </option>
            ))}
          </select>
        </label>
        <label className="field-select">
          <span>{t('common.status')}</span>
          <select value={state} onChange={(event) => setState(event.target.value)}>
            <option value="all">{t('common.all')}</option>
            <option value={t('channelTasks.statusSuccess')}>{t('channelTasks.statusSuccess')}</option>
            <option value={t('channelTasks.statusFailed')}>{t('channelTasks.statusFailed')}</option>
          </select>
        </label>
      </FilterBar>

      <DataTable
        columns={columns}
        rows={filteredRows}
        rowKey={(row) => row.id}
        emptyTitle={t('channelTasks.emptyTitle')}
        emptyMessage={t('channelTasks.emptyMessage')}
        onRowClick={(row) => openDrawer(buildTaskDrawer(row, t, locale))}
      />
    </div>
  )
}
