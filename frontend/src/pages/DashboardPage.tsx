import { useState } from 'react'
import { useAppState } from '../app/useAppState'
import ConfirmationDialog from '../components/ConfirmationDialog'
import HeroRunPanel from '../components/HeroRunPanel'
import InlineAlert from '../components/InlineAlert'
import PlaceholderState from '../components/PlaceholderState'
import { ResultCard, SummaryCard } from '../components/SummaryCard'
import { StatePill } from '../components/StatusBadge'
import { useI18n } from '../i18n'
import { formatDateTime, formatNumber } from '../lib/format'
import type {
  DiscordAccountSummary,
  DrawerPanel,
  GuildCollectionSummary,
  HistoryOverview,
  Tone,
} from '../types'

function formatOptionalCount(value: number | undefined, pendingLabel: string, locale: 'zh-CN' | 'en-US') {
  return value === undefined ? pendingLabel : formatNumber(value, locale)
}

function formatOptionalGap(value: number | undefined, pendingLabel: string, locale: 'zh-CN' | 'en-US') {
  return value === undefined ? pendingLabel : formatNumber(value, locale)
}

function buildGuildDrawer(
  guild: GuildCollectionSummary,
  t: ReturnType<typeof useI18n>['t'],
  locale: 'zh-CN' | 'en-US',
): DrawerPanel {
  return {
    title: guild.guildName,
    subtitle: t('dashboard.resultCardSubtitle', {
      initial: guild.initialSelectedChannelName,
      final: guild.finalCompletedChannelName,
    }),
    badge: guild.completionJudgment,
    tone: guild.resultTone,
    sections: [
      {
        title: t('common.resultSummary'),
        rows: [
          { label: t('common.channel'), value: guild.finalCompletedChannelName },
          { label: t('dashboard.metricChannelProgress'), value: `${guild.successCount}/${guild.totalChannels}` },
          { label: t('dashboard.metricFailed'), value: `${guild.failureCount}` },
          {
            label: t('common.finalMembers'),
            value: formatNumber(guild.finalChannelUniqueMembers, locale),
          },
          {
            label: t('common.members'),
            value: formatNumber(guild.guildUniqueMembersEstimate, locale),
          },
          {
            label: t('common.reportedTotal'),
            value: formatOptionalCount(guild.finalChannelReportedTotal, t('common.pending'), locale),
          },
          {
            label: t('common.gap'),
            value: formatOptionalGap(guild.finalChannelGap, t('common.pending'), locale),
          },
        ],
      },
      {
        title: t('common.selection'),
        rows: [
          { label: t('common.members'), value: `${guild.eligibleCandidateCount}` },
          {
            label: t('common.status'),
            value: guild.selectedByRulesChannel ? t('common.yes') : t('common.no'),
          },
          { label: t('common.updated'), value: formatDateTime(guild.lastUpdate, locale) },
        ],
      },
      {
        title: t('common.alerts'),
        text: guild.alerts.length > 0 ? guild.alerts.join('; ') : '--',
      },
    ],
  }
}

function buildAccountDrawer(
  account: DiscordAccountSummary,
  t: ReturnType<typeof useI18n>['t'],
  locale: 'zh-CN' | 'en-US',
): DrawerPanel {
  return {
    title: account.globalName,
    subtitle: account.username,
    badge: account.readinessLabel,
    tone: account.loginState === 'ready' ? 'positive' : 'warning',
    sections: [
      {
        title: t('common.identity'),
        rows: [
          { label: t('common.account'), value: account.accountLabel || account.globalName },
          { label: t('common.discordId'), value: account.discordUserId },
          { label: t('accounts.accountIdentityId'), value: account.accountIdentityId || '--' },
          { label: t('accounts.accountSessionId'), value: account.accountSessionId || '--' },
          { label: t('accounts.latestRunId'), value: account.latestRunId || '--' },
          { label: t('common.email'), value: account.emailMasked || '--' },
          { label: t('common.phone'), value: account.phoneMasked || '--' },
          { label: t('common.language'), value: account.locale || '--' },
        ],
      },
      {
        title: t('common.chrome'),
        rows: [
          { label: t('settings.chromePath'), value: account.chromePath },
          { label: 'PID', value: `${account.chromePid}` },
          { label: t('common.debugPort'), value: `${account.debugPort}` },
          { label: t('settings.profileRoot'), value: account.profileDirectory },
        ],
      },
      {
        title: t('common.context'),
        rows: [
          { label: t('common.currentTask'), value: account.currentTaskState },
          { label: t('common.guild'), value: `${account.guildCount}` },
          { label: t('common.channel'), value: `${account.channelCount}` },
          { label: t('common.lastActivity'), value: formatDateTime(account.lastActivityAt, locale) },
        ],
      },
    ],
  }
}

function historyStateLabel(
  history: HistoryOverview,
  t: ReturnType<typeof useI18n>['t'],
): string {
  if (!history.liveRuntimePresent) {
    return t('dashboard.historyStateNoLiveRuntime')
  }
  return history.liveIndexed
    ? t('dashboard.historyStateIndexed')
    : t('dashboard.historyStateWaiting')
}

function historyTone(history: HistoryOverview): Tone {
  if (!history.available) {
    return 'warning'
  }
  if (!history.liveRuntimePresent) {
    return 'neutral'
  }
  return history.liveIndexed ? 'positive' : 'warning'
}

function buildHistoryDrawer(
  history: HistoryOverview,
  t: ReturnType<typeof useI18n>['t'],
  locale: 'zh-CN' | 'en-US',
): DrawerPanel {
  return {
    title: t('dashboard.historyTitle'),
    subtitle: history.latestRunId || t('common.pending'),
    badge: historyStateLabel(history, t),
    tone: historyTone(history),
    sections: [
      {
        title: t('dashboard.historySectionIndex'),
        rows: [
          { label: t('dashboard.historyDatabasePath'), value: history.databasePath || '--' },
          { label: t('dashboard.historyIndexedRunsLabel'), value: formatNumber(history.indexedRunCount, locale) },
          { label: t('dashboard.historyIndexedAccountsLabel'), value: formatNumber(history.indexedAccountCount, locale) },
          { label: t('dashboard.historyIndexedDevicesLabel'), value: formatNumber(history.indexedDeviceCount, locale) },
          { label: t('dashboard.historyLatestRunId'), value: history.latestRunId || t('common.pending') },
          { label: t('dashboard.historyLatestIndexedAtLabel'), value: formatDateTime(history.latestIndexedAt, locale) },
        ],
      },
      {
        title: t('dashboard.historySectionLive'),
        rows: [
          { label: t('dashboard.historyLiveRuntimeLabel'), value: history.liveRuntimePresent ? t('common.yes') : t('common.no') },
          { label: t('dashboard.historyLiveRunId'), value: history.liveRunId || t('common.pending') },
          { label: t('dashboard.historyLiveAccountLabel'), value: history.liveAccountLabel || history.liveAccountIdentityId || t('common.pending') },
          { label: t('dashboard.historyLiveDeviceLabel'), value: history.liveDeviceId || t('common.pending') },
          { label: t('common.status'), value: historyStateLabel(history, t) },
        ],
      },
      {
        title: t('dashboard.historySectionLatest'),
        rows: [
          { label: t('dashboard.historyLatestStatusLabel'), value: history.latestRunStatus || t('common.pending') },
          { label: t('dashboard.historyLatestAccountLabel'), value: history.latestAccountLabel || history.latestAccountIdentityId || t('common.pending') },
          { label: t('dashboard.historyLatestDeviceLabel'), value: history.latestDeviceId || t('common.pending') },
          { label: t('dashboard.summary.guildCompleteTitle'), value: `${history.latestGuildCompleted}/${history.latestGuildTotal}` },
          { label: t('common.completedTasks'), value: `${history.latestChannelCompleted}` },
          { label: t('common.failedTasks'), value: `${history.latestChannelFailed}` },
        ],
      },
    ],
  }
}

export default function DashboardPage() {
  const { t, locale } = useI18n()
  const {
    model,
    openDrawer,
    createManagedProfileAndOpen,
    startCollection,
    pauseCollection,
    resumeCollection,
    stopCollection,
    retryFailedChannels,
  } = useAppState()
  const [confirmStop, setConfirmStop] = useState(false)

  if (!model) {
    return (
      <PlaceholderState
        title={t('app.loadingTitle')}
        message={t('app.loadingMessage')}
        tone="info"
      />
    )
  }

  const account = model.accounts[0]
  const completedGuilds = model.guilds.filter(
    (item) => item.successCount > 0 && item.failureCount === 0 && item.pendingChannels === 0,
  ).length
  const attentionGuilds = model.guilds.filter(
    (item) => item.resultTone === 'warning' || item.resultTone === 'critical',
  ).length

  return (
    <div className="page-stack page-stack--dashboard">
      <HeroRunPanel
        overview={model.overview}
        runControl={model.runControl}
        retryEnabled={model.settings.collection.retryFailedChannels}
        onStart={() => void startCollection()}
        onPause={() => void pauseCollection()}
        onResume={() => void resumeCollection()}
        onStop={() => setConfirmStop(true)}
        onRetry={() => void retryFailedChannels()}
      />

      <section className="summary-grid summary-grid--dashboard">
        <SummaryCard
          title={t('dashboard.summary.activeAccountTitle')}
          value={formatNumber(model.overview.activeAccountCount, locale)}
          meta={
            account
              ? `${account.accountLabel || account.globalName} / ${account.deviceLabel}`
              : t('dashboard.summary.activeAccountEmptyMeta')
          }
          tone={model.overview.activeAccountCount > 0 ? 'positive' : 'warning'}
          emphasis="feature"
        />
        <SummaryCard
          title={t('dashboard.summary.guildCompleteTitle')}
          value={`${completedGuilds}/${model.guilds.length}`}
          meta={t('dashboard.summary.guildCompleteMeta')}
          tone="info"
        />
        <SummaryCard
          title={t('dashboard.summary.finalMembersTitle')}
          value={formatNumber(model.overview.finalCollectedMembers, locale)}
          meta={t('dashboard.summary.finalMembersMeta')}
          tone="positive"
        />
        <SummaryCard
          title={t('dashboard.summary.gatewayRecoveriesTitle')}
          value={formatNumber(model.overview.recoveryCount, locale)}
          meta={t('dashboard.summary.gatewayRecoveriesMeta', {
            count: formatNumber(model.overview.maintenancePacketsSeen, locale),
          })}
          tone={model.overview.recoveryCount > 0 ? 'warning' : 'info'}
        />
      </section>

      <section className="dashboard-layout">
        <div className="dashboard-layout__primary">
          <div className="section-card surface-card">
            <div className="section-card__header">
              <div>
                <span className="eyebrow">{t('dashboard.boardEyebrow')}</span>
                <h2>{t('dashboard.boardTitle')}</h2>
              </div>
              <span className="section-card__meta">
                {t('dashboard.boardShowing', {
                  shown: model.guilds.length,
                  total: model.guilds.length,
                })}
              </span>
            </div>

            <div className="dashboard-board__stats">
              <div className="dashboard-board__stat">
                <span>{t('common.guild')}</span>
                <strong>{formatNumber(model.guilds.length, locale)}</strong>
              </div>
              <div className="dashboard-board__stat">
                <span>{t('dashboard.summary.guildCompleteTitle')}</span>
                <strong>{formatNumber(completedGuilds, locale)}</strong>
              </div>
              <div className="dashboard-board__stat">
                <span>{t('dashboard.alertsTitle')}</span>
                <strong>{formatNumber(attentionGuilds, locale)}</strong>
              </div>
              <div className="dashboard-board__stat">
                <span>{t('common.updated')}</span>
                <strong>{formatDateTime(model.overview.updatedAt, locale)}</strong>
              </div>
            </div>

            {model.guilds.length === 0 ? (
              <PlaceholderState
                title={t('dashboard.emptyTitle')}
                message={t('dashboard.emptyMessage')}
              />
            ) : (
              <div className="result-card-grid">
                {model.guilds.map((guild) => (
                  <ResultCard
                    key={guild.guildId}
                    title={guild.guildName}
                    subtitle={t('dashboard.resultCardSubtitle', {
                      initial: guild.initialSelectedChannelName,
                      final: guild.finalCompletedChannelName,
                    })}
                    tone={guild.resultTone}
                    statusLabel={guild.completionJudgment}
                    metrics={[
                      {
                        label: t('dashboard.metricChannelProgress'),
                        value: `${guild.successCount}/${guild.totalChannels}`,
                      },
                      {
                        label: t('dashboard.metricFailed'),
                        value: `${guild.failureCount}`,
                      },
                      {
                        label: t('dashboard.metricFinalMembers'),
                        value: formatNumber(guild.finalChannelUniqueMembers, locale),
                      },
                      {
                        label: t('common.gap'),
                        value: formatOptionalGap(guild.finalChannelGap, t('common.pending'), locale),
                      },
                    ]}
                    onClick={() => openDrawer(buildGuildDrawer(guild, t, locale))}
                  />
                ))}
              </div>
            )}
          </div>
        </div>

        <div className="dashboard-layout__secondary">
          <div className="dashboard-support-grid">
            <div className="section-card surface-card">
              <div className="section-card__header">
                <div>
                  <span className="eyebrow">{t('dashboard.accountEyebrow')}</span>
                  <h2>{t('dashboard.accountTitle')}</h2>
                </div>
                {account ? (
                  <button
                    className="ghost-button"
                    onClick={() => openDrawer(buildAccountDrawer(account, t, locale))}
                  >
                    {t('common.viewDetails')}
                  </button>
                ) : null}
              </div>

              {account ? (
                <div className="account-snapshot">
                  <div className="account-snapshot__identity">
                    {account.avatarUrl ? <img src={account.avatarUrl} alt="" /> : null}
                    <div>
                      <strong>{account.accountLabel || account.globalName}</strong>
                      <span>{account.deviceLabel}</span>
                    </div>
                  </div>
                  <dl className="detail-list">
                    <div className="detail-list__row">
                      <dt>{t('common.account')}</dt>
                      <dd>{account.accountIdentityId || t('common.pending')}</dd>
                    </div>
                    <div className="detail-list__row">
                      <dt>{t('common.status')}</dt>
                      <dd>{account.readinessLabel}</dd>
                    </div>
                    <div className="detail-list__row">
                      <dt>{t('common.debugPort')}</dt>
                      <dd>{account.debugPort}</dd>
                    </div>
                    <div className="detail-list__row">
                      <dt>{t('common.proxy')}</dt>
                      <dd>{account.proxyServer}</dd>
                    </div>
                    <div className="detail-list__row">
                      <dt>{t('common.lastActivity')}</dt>
                      <dd>{formatDateTime(account.lastActivityAt, locale)}</dd>
                    </div>
                  </dl>
                </div>
              ) : (
                <PlaceholderState
                  title={t('accounts.emptyTitle')}
                  message={t('accounts.emptyMessage')}
                  tone="warning"
                  action={
                    <button className="primary-button" onClick={() => void createManagedProfileAndOpen()}>
                      {t('accounts.createManagedDevice')}
                    </button>
                  }
                />
              )}
            </div>

            <div className="section-card surface-card">
              <div className="section-card__header">
                <div>
                  <span className="eyebrow">{t('dashboard.historyEyebrow')}</span>
                  <h2>{t('dashboard.historyTitle')}</h2>
                </div>
                {model.history.available ? (
                  <button
                    className="ghost-button"
                    onClick={() => openDrawer(buildHistoryDrawer(model.history, t, locale))}
                  >
                    {t('common.viewDetails')}
                  </button>
                ) : null}
              </div>

              {model.history.available ? (
                <div className="account-snapshot">
                  <StatePill tone={historyTone(model.history)} label={historyStateLabel(model.history, t)} />
                  <dl className="detail-list">
                    <div className="detail-list__row">
                      <dt>{t('dashboard.historyLiveRuntimeLabel')}</dt>
                      <dd>{model.history.liveRuntimePresent ? t('common.yes') : t('common.no')}</dd>
                    </div>
                    <div className="detail-list__row">
                      <dt>{t('dashboard.historyLiveAccountLabel')}</dt>
                      <dd>{model.history.liveAccountLabel || model.history.liveAccountIdentityId || t('common.pending')}</dd>
                    </div>
                    <div className="detail-list__row">
                      <dt>{t('dashboard.historyLiveDeviceLabel')}</dt>
                      <dd>{model.history.liveDeviceId || t('common.pending')}</dd>
                    </div>
                    <div className="detail-list__row">
                      <dt>{t('dashboard.historyIndexedRunsLabel')}</dt>
                      <dd>{formatNumber(model.history.indexedRunCount, locale)}</dd>
                    </div>
                    <div className="detail-list__row">
                      <dt>{t('dashboard.historyIndexedAccountsLabel')}</dt>
                      <dd>{formatNumber(model.history.indexedAccountCount, locale)}</dd>
                    </div>
                    <div className="detail-list__row">
                      <dt>{t('dashboard.historyIndexedDevicesLabel')}</dt>
                      <dd>{formatNumber(model.history.indexedDeviceCount, locale)}</dd>
                    </div>
                    <div className="detail-list__row">
                      <dt>{t('dashboard.historyLatestStatusLabel')}</dt>
                      <dd>{model.history.latestRunStatus || t('common.pending')}</dd>
                    </div>
                    <div className="detail-list__row">
                      <dt>{t('dashboard.historyLatestIndexedAtLabel')}</dt>
                      <dd>{formatDateTime(model.history.latestIndexedAt, locale)}</dd>
                    </div>
                  </dl>
                </div>
              ) : (
                <PlaceholderState
                  title={t('dashboard.historyUnavailableTitle')}
                  message={t('dashboard.historyUnavailableMessage')}
                  tone="warning"
                />
              )}
            </div>
          </div>

          <div className="section-card surface-card">
            <div className="section-card__header">
              <div>
                <span className="eyebrow">{t('dashboard.alertsEyebrow')}</span>
                <h2>{t('dashboard.alertsTitle')}</h2>
              </div>
            </div>
            <div className="stack-list">
              {model.notices.length > 0 ? (
                model.notices.map((notice, index) => (
                  <InlineAlert
                    key={notice}
                    tone={index === 0 ? 'warning' : index === 1 ? 'info' : 'neutral'}
                    title={t('dashboard.noticeTitle', { index: index + 1 })}
                    message={notice}
                  />
                ))
              ) : (
                <PlaceholderState
                  title={t('dashboard.alertsTitle')}
                  message={t('dashboard.alertsEmptyMessage')}
                  tone="positive"
                />
              )}
            </div>
          </div>
        </div>
      </section>

      <ConfirmationDialog
        open={confirmStop}
        title={t('dashboard.stopDialogTitle')}
        message={t('dashboard.stopDialogMessage')}
        confirmLabel={t('dashboard.stopDialogConfirm')}
        onConfirm={() => {
          setConfirmStop(false)
          void stopCollection()
        }}
        onCancel={() => setConfirmStop(false)}
      />
    </div>
  )
}
