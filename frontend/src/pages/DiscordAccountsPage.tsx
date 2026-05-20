import { useAppState } from '../app/useAppState'
import PlaceholderState from '../components/PlaceholderState'
import { StatePill } from '../components/StatusBadge'
import { useI18n } from '../i18n'
import { formatDateTime } from '../lib/format'
import type { DiscordAccountSummary, DrawerPanel, Tone } from '../types'

function deviceTone(account: DiscordAccountSummary): Tone {
  if (account.loginState === 'ready') {
    return 'positive'
  }
  if (account.isOnline) {
    return 'info'
  }
  return 'neutral'
}

function buildAccountDrawer(
  account: DiscordAccountSummary,
  t: ReturnType<typeof useI18n>['t'],
  locale: 'zh-CN' | 'en-US',
): DrawerPanel {
  return {
    title: account.deviceLabel,
    subtitle: account.globalName,
    badge: account.readinessLabel,
    tone: deviceTone(account),
    sections: [
      {
        title: t('accounts.drawerDevice'),
        rows: [
          { label: t('accounts.deviceLabel'), value: account.deviceLabel },
          { label: t('common.debugPort'), value: `${account.debugPort}` },
          { label: t('accounts.proxyPort'), value: `${account.proxyListenPort || 0}` },
          { label: t('accounts.debugApiListen'), value: account.debugApiListen || '--' },
          { label: 'PID', value: `${account.chromePid || 0}` },
          { label: t('accounts.runtimeMode'), value: account.runtimeMode || '--' },
          { label: t('settings.profileRoot'), value: account.profileDirectory },
          { label: t('accounts.runtimeRoot'), value: account.runtimeRoot || '--' },
        ],
      },
      {
        title: t('common.chrome'),
        rows: [
          { label: t('settings.chromePath'), value: account.chromePath },
          { label: t('common.proxy'), value: account.proxyServer || '--' },
          { label: t('settings.upstreamProxy'), value: account.upstreamProxy || '--' },
          { label: t('common.guild'), value: `${account.guildCount}` },
          { label: t('common.channel'), value: `${account.channelCount}` },
        ],
      },
      {
        title: t('common.identity'),
        rows: [
          { label: t('common.account'), value: account.accountLabel || account.globalName || '--' },
          { label: t('common.discordId'), value: account.discordUserId || '--' },
          { label: t('accounts.accountIdentityId'), value: account.accountIdentityId || '--' },
          { label: t('accounts.accountSessionId'), value: account.accountSessionId || '--' },
          { label: t('accounts.latestRunId'), value: account.latestRunId || '--' },
          { label: t('common.email'), value: account.emailMasked || '--' },
          { label: t('common.phone'), value: account.phoneMasked || '--' },
          { label: t('common.language'), value: account.locale || '--' },
          { label: t('common.lastActivity'), value: formatDateTime(account.lastActivityAt, locale) },
        ],
      },
      {
        title: t('common.status'),
        rows: [
          { label: t('accounts.openedAt'), value: formatDateTime(account.lastOpenedAt, locale) },
          { label: t('accounts.lastSeenAliveAt'), value: formatDateTime(account.lastSeenAliveAt, locale) },
          { label: t('accounts.closedAt'), value: formatDateTime(account.lastClosedAt, locale) },
          { label: t('common.currentTask'), value: account.currentTaskState },
          { label: t('common.error'), value: account.lastError || '--' },
        ],
      },
    ],
  }
}

export default function DiscordAccountsPage() {
  const { t, locale } = useI18n()
  const {
    model,
    openDrawer,
    createManagedProfileAndOpen,
    openManagedChrome,
    startManagedCollection,
    pauseManagedCollection,
    stopManagedChrome,
  } = useAppState()

  if (!model) {
    return (
      <PlaceholderState
        title={t('app.loadingTitle')}
        message={t('app.loadingMessage')}
        tone="info"
      />
    )
  }

  if (model.accounts.length === 0) {
    return (
      <PlaceholderState
        title={t('accounts.emptyTitle')}
        message={t('accounts.emptyMessage')}
        tone="warning"
        action={
          <button
            className="primary-button"
            onClick={() => void createManagedProfileAndOpen()}
          >
            {t('accounts.createManagedDevice')}
          </button>
        }
      />
    )
  }

  return (
    <div className="page-stack">
      <section className="page-header surface-card">
        <div>
          <span className="eyebrow">{t('accounts.headerEyebrow')}</span>
          <h1>{t('accounts.headerTitle')}</h1>
          <p>{t('accounts.headerDescription')}</p>
        </div>
        <div className="page-header__actions">
          <button
            className="primary-button"
            onClick={() => void createManagedProfileAndOpen()}
          >
            {t('accounts.createManagedDevice')}
          </button>
        </div>
      </section>

      <div className="account-grid">
        {model.accounts.map((account) => {
          const tone = deviceTone(account)
          const startLabel = account.runStatus === 'paused' ? t('common.resume') : t('common.start')
          const canStartCollection = !(account.runtimeMode === 'collect' && account.collectionActive)
          const canPauseCollection = account.runtimeMode === 'collect' && account.collectionActive

          return (
            <article key={account.id} className="account-card surface-card">
              <div className="account-card__header">
                <div className="account-card__identity">
                  {account.avatarUrl ? <img src={account.avatarUrl} alt="" /> : null}
                  <div>
                    <strong>{account.deviceLabel}</strong>
                    <span>{account.globalName}</span>
                  </div>
                </div>
                <StatePill tone={tone} label={account.readinessLabel} />
              </div>

              <dl className="detail-list">
                <div className="detail-list__row">
                  <dt>{t('accounts.accountIdentityId')}</dt>
                  <dd>{account.accountIdentityId || '--'}</dd>
                </div>
                <div className="detail-list__row">
                  <dt>{t('accounts.deviceUser')}</dt>
                  <dd>{account.username}</dd>
                </div>
                <div className="detail-list__row">
                  <dt>{t('common.currentTask')}</dt>
                  <dd>{account.currentTaskState}</dd>
                </div>
                <div className="detail-list__row">
                  <dt>{t('common.debugPort')}</dt>
                  <dd>{account.debugPort}</dd>
                </div>
                <div className="detail-list__row">
                  <dt>{t('common.chromePid')}</dt>
                  <dd>{account.chromePid}</dd>
                </div>
                <div className="detail-list__row">
                  <dt>{t('accounts.proxyPort')}</dt>
                  <dd>{account.proxyListenPort || '--'}</dd>
                </div>
                <div className="detail-list__row">
                  <dt>{t('common.lastActivity')}</dt>
                  <dd>{formatDateTime(account.lastActivityAt, locale)}</dd>
                </div>
              </dl>

              <div className="account-card__footer">
                <button
                  className="primary-button"
                  onClick={() => void openManagedChrome(account.deviceId)}
                >
                  {t('accounts.openManagedChrome')}
                </button>
                <button
                  className="ghost-button"
                  disabled={!canStartCollection}
                  onClick={() => void startManagedCollection(account.deviceId)}
                >
                  {startLabel}
                </button>
                <button
                  className="ghost-button"
                  disabled={!canPauseCollection}
                  onClick={() => void pauseManagedCollection(account.deviceId)}
                >
                  {t('common.pause')}
                </button>
                <button
                  className="ghost-button"
                  onClick={() => void stopManagedChrome(account.deviceId)}
                >
                  {t('accounts.stopManagedChrome')}
                </button>
                <button
                  className="ghost-button"
                  onClick={() => openDrawer(buildAccountDrawer(account, t, locale))}
                >
                  {t('common.openDetails')}
                </button>
              </div>
            </article>
          )
        })}
      </div>
    </div>
  )
}
