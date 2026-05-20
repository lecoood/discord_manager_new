import { useCallback, useEffect, useMemo, useState } from 'react'
import { useAppState } from '../app/useAppState'
import ConfirmationDialog from '../components/ConfirmationDialog'
import InlineAlert from '../components/InlineAlert'
import PlaceholderState from '../components/PlaceholderState'
import { SummaryCard } from '../components/SummaryCard'
import { StatePill } from '../components/StatusBadge'
import { useI18n } from '../i18n'
import { formatDateTime, formatNumber } from '../lib/format'
import type {
  DiscordAccountSummary,
  ManagedWindowLogEntry,
  Tone,
  UserPoolStatus,
} from '../types'

function toneFromDevice(account: DiscordAccountSummary): Tone {
  if (account.runStatus === 'failed' || account.lastError) {
    return 'critical'
  }
  if (!account.isOnline) {
    return 'neutral'
  }
  if (account.loginState === 'ready' || account.sessionReady) {
    return 'positive'
  }
  return 'info'
}

function canStopDevice(account: DiscordAccountSummary) {
  return account.isOnline || account.chromePid > 0 || account.runtimeMode !== ''
}

function buildFallbackUserPoolStatus(error: unknown): UserPoolStatus {
  return {
    baseUrl: 'http://119.45.194.30:8080',
    remaining: 0,
    healthy: false,
    checkedAt: new Date().toISOString(),
    error: error instanceof Error ? error.message : String(error),
  }
}

export default function TaskControlPage() {
  const { t, locale } = useI18n()
  const {
    model,
    refreshModel,
    createManagedProfileAndOpen,
    openManagedChrome,
    refreshManagedChrome,
    stopManagedChrome,
    loadUserPoolStatus,
    loadManagedWindowLogs,
  } = useAppState()
  const [confirmStopAll, setConfirmStopAll] = useState(false)
  const [busyBatchAction, setBusyBatchAction] = useState<string>()
  const [userPoolStatus, setUserPoolStatus] = useState<UserPoolStatus>()
  const [windowLogs, setWindowLogs] = useState<Record<string, ManagedWindowLogEntry[]>>({})

  const consoleRefreshKey = useMemo(() => {
    if (!model) {
      return ''
    }
    return [
      model.overview.updatedAt,
      ...model.accounts.map((account) =>
        [
          account.deviceId,
          account.isOnline ? '1' : '0',
          `${account.chromePid}`,
          account.lastActivityAt || '',
          account.lastError || '',
        ].join(':'),
      ),
    ].join('|')
  }, [model])

  const reloadConsoleData = useCallback(
    async (accounts: DiscordAccountSummary[]) => {
      const [nextUserPoolStatus, nextWindowLogs] = await Promise.all([
        loadUserPoolStatus().catch((error) => buildFallbackUserPoolStatus(error)),
        Promise.all(
          accounts.map(async (account) => {
            try {
              const logs = await loadManagedWindowLogs(account.deviceId, 4)
              return [account.deviceId, logs] as const
            } catch {
              return [account.deviceId, []] as const
            }
          }),
        ),
      ])

      setUserPoolStatus(nextUserPoolStatus)
      setWindowLogs(Object.fromEntries(nextWindowLogs))
    },
    [loadManagedWindowLogs, loadUserPoolStatus],
  )

  useEffect(() => {
    if (!model) {
      return undefined
    }

    let cancelled = false
    const accounts = model.accounts
    void (async () => {
      const [nextUserPoolStatus, nextWindowLogs] = await Promise.all([
        loadUserPoolStatus().catch((error) => buildFallbackUserPoolStatus(error)),
        Promise.all(
          accounts.map(async (account) => {
            try {
              const logs = await loadManagedWindowLogs(account.deviceId, 4)
              return [account.deviceId, logs] as const
            } catch {
              return [account.deviceId, []] as const
            }
          }),
        ),
      ])

      if (cancelled) {
        return
      }

      setUserPoolStatus(nextUserPoolStatus)
      setWindowLogs(Object.fromEntries(nextWindowLogs))
    })()

    return () => {
      cancelled = true
    }
  }, [consoleRefreshKey, loadManagedWindowLogs, loadUserPoolStatus, model])

  if (!model) {
    return (
      <PlaceholderState
        title={t('app.loadingTitle')}
        message={t('app.loadingMessage')}
        tone="info"
      />
    )
  }

  const onlineDevices = model.accounts.filter((account) => account.isOnline)
  const readyDevices = model.accounts.filter(
    (account) => account.loginState === 'ready' || account.sessionReady,
  )
  const errorDevices = model.accounts.filter(
    (account) => account.runStatus === 'failed' || Boolean(account.lastError),
  )
  const offlineDevices = model.accounts.filter((account) => !account.isOnline)
  const stoppableDevices = model.accounts.filter(canStopDevice)

  const runBatchAction = async (
    actionID: string,
    accounts: DiscordAccountSummary[],
    action: (deviceId: string) => Promise<void>,
  ) => {
    if (accounts.length === 0 || busyBatchAction) {
      return
    }

    setBusyBatchAction(actionID)
    try {
      for (const account of accounts) {
        await action(account.deviceId)
      }
    } finally {
      setBusyBatchAction(undefined)
      await refreshModel()
      await reloadConsoleData(model.accounts)
    }
  }

  return (
    <div className="page-stack">
      <section className="page-header surface-card">
        <div>
          <span className="eyebrow">{t('taskControl.headerEyebrow')}</span>
          <h1>{t('taskControl.headerTitle')}</h1>
          <p>{t('taskControl.headerDescription')}</p>
        </div>
        <div className="page-header__actions">
          <button
            className="ghost-button"
            onClick={() => {
              void refreshModel()
              void reloadConsoleData(model.accounts)
            }}
          >
            {t('common.refresh')}
          </button>
          <StatePill
            tone={userPoolStatus?.healthy ? 'positive' : 'warning'}
            label={
              userPoolStatus?.healthy
                ? t('taskControl.consoleHealthy')
                : t('taskControl.consoleAttention')
            }
          />
        </div>
      </section>

      <section className="summary-grid">
        <SummaryCard
          title={t('taskControl.managedWindowsTitle')}
          value={formatNumber(model.accounts.length, locale)}
          meta={`${t('taskControl.onlineWindowsMeta')} ${formatNumber(onlineDevices.length, locale)}`}
          tone="info"
        />
        <SummaryCard
          title={t('taskControl.onlineWindowsTitle')}
          value={formatNumber(onlineDevices.length, locale)}
          meta={`${t('taskControl.readyWindowsMeta')} ${formatNumber(readyDevices.length, locale)}`}
          tone={onlineDevices.length > 0 ? 'positive' : 'neutral'}
        />
        <SummaryCard
          title={t('taskControl.readySessionsTitle')}
          value={formatNumber(readyDevices.length, locale)}
          meta={`${t('taskControl.stoppedWindowsMeta')} ${formatNumber(offlineDevices.length, locale)}`}
          tone={readyDevices.length > 0 ? 'positive' : 'neutral'}
        />
        <SummaryCard
          title={t('taskControl.userPoolRemainingTitle')}
          value={
            userPoolStatus?.healthy
              ? formatNumber(userPoolStatus.remaining, locale)
              : '--'
          }
          meta={formatDateTime(userPoolStatus?.checkedAt, locale)}
          tone={userPoolStatus?.healthy ? 'info' : 'warning'}
        />
        <SummaryCard
          title={t('taskControl.windowErrorsTitle')}
          value={formatNumber(errorDevices.length, locale)}
          meta={`${t('taskControl.failedWindowsMeta')} ${formatNumber(model.runControl.failedTaskCount, locale)}`}
          tone={errorDevices.length > 0 ? 'warning' : 'neutral'}
        />
        <SummaryCard
          title={t('common.currentPhase')}
          value={model.runControl.currentPhase}
          meta={`${t('common.updated')} ${formatDateTime(model.overview.updatedAt, locale)}`}
          tone="neutral"
        />
      </section>

      <section className="task-control-grid">
        <article className="surface-card section-card">
          <div className="section-card__header">
            <div>
              <span className="eyebrow">{t('taskControl.poolEyebrow')}</span>
              <h2>{t('taskControl.poolTitle')}</h2>
              <p className="section-card__meta">{t('taskControl.poolDescription')}</p>
            </div>
          </div>
          <dl className="detail-list">
            <div className="detail-list__row">
              <dt>{t('taskControl.serverBaseUrlLabel')}</dt>
              <dd>{userPoolStatus?.baseUrl || 'http://119.45.194.30:8080'}</dd>
            </div>
            <div className="detail-list__row">
              <dt>{t('taskControl.serverStatusLabel')}</dt>
              <dd>
                {userPoolStatus?.healthy
                  ? t('taskControl.serverConnected')
                  : t('taskControl.serverFailed')}
              </dd>
            </div>
            <div className="detail-list__row">
              <dt>{t('taskControl.userPoolRemainingLabel')}</dt>
              <dd>
                {userPoolStatus?.healthy
                  ? formatNumber(userPoolStatus.remaining, locale)
                  : '--'}
              </dd>
            </div>
            <div className="detail-list__row">
              <dt>{t('common.updated')}</dt>
              <dd>{formatDateTime(userPoolStatus?.checkedAt, locale)}</dd>
            </div>
          </dl>
        </article>

        <article className="surface-card section-card">
          <div className="section-card__header">
            <div>
              <span className="eyebrow">{t('taskControl.activeContextEyebrow')}</span>
              <h2>{t('taskControl.activeContextTitle')}</h2>
              <p className="section-card__meta">{t('taskControl.activeContextDescription')}</p>
            </div>
          </div>
          <dl className="detail-list">
            <div className="detail-list__row">
              <dt>{t('common.account')}</dt>
              <dd>{model.runControl.currentAccount}</dd>
            </div>
            <div className="detail-list__row">
              <dt>{t('common.guild')}</dt>
              <dd>{model.runControl.currentGuild}</dd>
            </div>
            <div className="detail-list__row">
              <dt>{t('common.channel')}</dt>
              <dd>{model.runControl.currentChannel}</dd>
            </div>
            <div className="detail-list__row">
              <dt>{t('common.activeTasks')}</dt>
              <dd>{formatNumber(model.runControl.activeTaskCount, locale)}</dd>
            </div>
          </dl>
        </article>
      </section>

      <section className="surface-card section-card">
        <div className="section-card__header">
          <div>
            <span className="eyebrow">{t('taskControl.multiWindowEyebrow')}</span>
            <h2>{t('taskControl.multiWindowTitle')}</h2>
            <p className="section-card__meta">{t('taskControl.multiWindowDescription')}</p>
          </div>
        </div>
        <div className="task-device-toolbar">
          <button
            className="primary-button"
            onClick={() => void createManagedProfileAndOpen()}
            disabled={Boolean(busyBatchAction)}
          >
            {t('accounts.createManagedDevice')}
          </button>
          <button
            className="ghost-button"
            disabled={offlineDevices.length === 0 || Boolean(busyBatchAction)}
            onClick={() =>
              void runBatchAction('open-offline', offlineDevices, openManagedChrome)
            }
          >
            {t('taskControl.openOfflineWindows')}
          </button>
          <button
            className="ghost-button"
            disabled={onlineDevices.length === 0 || Boolean(busyBatchAction)}
            onClick={() =>
              void runBatchAction('refresh-online', onlineDevices, refreshManagedChrome)
            }
          >
            {t('taskControl.refreshOnlineWindows')}
          </button>
          <button
            className="danger-button"
            disabled={stoppableDevices.length === 0 || Boolean(busyBatchAction)}
            onClick={() => setConfirmStopAll(true)}
          >
            {t('taskControl.stopAllWindows')}
          </button>
        </div>
      </section>

      <section className="surface-card section-card">
        <div className="section-card__header">
          <div>
            <span className="eyebrow">{t('taskControl.deviceMatrixEyebrow')}</span>
            <h2>{t('taskControl.deviceMatrixTitle')}</h2>
            <p className="section-card__meta">{t('taskControl.deviceMatrixDescription')}</p>
          </div>
        </div>
        <div className="task-device-grid">
          {model.accounts.map((account) => {
            const deviceTone = toneFromDevice(account)
            const deviceLogs = windowLogs[account.deviceId] ?? []

            return (
              <article
                key={account.id}
                className="account-card surface-card task-device-card"
              >
                <div className="account-card__header">
                  <div className="account-card__identity">
                    {account.avatarUrl ? <img src={account.avatarUrl} alt="" /> : null}
                    <div>
                      <strong>{account.deviceLabel}</strong>
                      <span>
                        {account.accountLabel || account.globalName || account.username || '--'}
                      </span>
                    </div>
                  </div>
                  <StatePill
                    tone={deviceTone}
                    label={account.currentTaskState || account.readinessLabel}
                  />
                </div>

                <dl className="detail-list">
                  <div className="detail-list__row">
                    <dt>{t('common.account')}</dt>
                    <dd>{account.accountIdentityId || account.discordUserId || '--'}</dd>
                  </div>
                  <div className="detail-list__row">
                    <dt>{t('common.status')}</dt>
                    <dd>{account.readinessLabel}</dd>
                  </div>
                  <div className="detail-list__row">
                    <dt>{t('common.currentTask')}</dt>
                    <dd>{account.currentTaskState}</dd>
                  </div>
                  <div className="detail-list__row">
                    <dt>{t('taskControl.runtimeModeLabel')}</dt>
                    <dd>{account.runtimeMode || '--'}</dd>
                  </div>
                  <div className="detail-list__row">
                    <dt>{t('common.debugPort')}</dt>
                    <dd>{account.debugPort}</dd>
                  </div>
                  <div className="detail-list__row">
                    <dt>{t('common.chromePid')}</dt>
                    <dd>{account.chromePid || '--'}</dd>
                  </div>
                  <div className="detail-list__row">
                    <dt>{t('common.guild')}</dt>
                    <dd>{formatNumber(account.guildCount, locale)}</dd>
                  </div>
                  <div className="detail-list__row">
                    <dt>{t('common.channel')}</dt>
                    <dd>{formatNumber(account.channelCount, locale)}</dd>
                  </div>
                  <div className="detail-list__row">
                    <dt>{t('common.lastActivity')}</dt>
                    <dd>{formatDateTime(account.lastActivityAt, locale)}</dd>
                  </div>
                  <div className="detail-list__row">
                    <dt>{t('common.error')}</dt>
                    <dd>{account.lastError || '--'}</dd>
                  </div>
                </dl>

                <div className="account-card__footer">
                  <button
                    className="primary-button"
                    onClick={() => void openManagedChrome(account.deviceId)}
                    disabled={Boolean(busyBatchAction)}
                  >
                    {t('accounts.openManagedChrome')}
                  </button>
                  <button
                    className="ghost-button"
                    onClick={() => void refreshManagedChrome(account.deviceId)}
                    disabled={!account.isOnline || Boolean(busyBatchAction)}
                  >
                    {t('taskControl.refreshWindow')}
                  </button>
                  <button
                    className="ghost-button"
                    onClick={() => void stopManagedChrome(account.deviceId)}
                    disabled={!canStopDevice(account) || Boolean(busyBatchAction)}
                  >
                    {t('accounts.stopManagedChrome')}
                  </button>
                </div>

                <div className="task-device-logs">
                  <div className="task-device-logs__header">
                    <strong>{t('taskControl.recentLogsTitle')}</strong>
                    <span>{t('taskControl.recentLogsHint')}</span>
                  </div>
                  {deviceLogs.length === 0 ? (
                    <p className="task-device-log-empty">
                      {t('taskControl.noRecentLogsMessage')}
                    </p>
                  ) : (
                    <ul className="task-device-log-list">
                      {deviceLogs.map((entry) => (
                        <li key={entry.id} className="task-device-log-item">
                          <div className="task-device-log-meta">
                            <span>{formatDateTime(entry.time, locale)}</span>
                            <span>{entry.module}</span>
                            <span>{entry.level}</span>
                          </div>
                          <p className="task-device-log-message">{entry.message}</p>
                        </li>
                      ))}
                    </ul>
                  )}
                </div>
              </article>
            )
          })}
        </div>
      </section>

      <InlineAlert
        tone={userPoolStatus?.healthy ? 'info' : 'warning'}
        title={t('taskControl.multiWindowHintTitle')}
        message={
          userPoolStatus?.healthy
            ? t('taskControl.multiWindowHintMessage')
            : userPoolStatus?.error || t('taskControl.userPoolUnavailableMessage')
        }
      />

      <ConfirmationDialog
        open={confirmStopAll}
        title={t('taskControl.confirmStopAllWindowsTitle')}
        message={t('taskControl.confirmStopAllWindowsMessage')}
        confirmLabel={t('taskControl.confirmStopAllWindowsLabel')}
        onConfirm={() => {
          setConfirmStopAll(false)
          void runBatchAction('stop-all', stoppableDevices, stopManagedChrome)
        }}
        onCancel={() => setConfirmStopAll(false)}
      />
    </div>
  )
}
