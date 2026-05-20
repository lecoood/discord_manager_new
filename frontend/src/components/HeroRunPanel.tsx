import { formatDateTime } from '../lib/format'
import { useI18n } from '../i18n'
import type { AppOverview, CollectionRunSummaryView } from '../types'
import { StatePill, StatusBadge } from './StatusBadge'

interface HeroRunPanelProps {
  overview: AppOverview
  runControl: CollectionRunSummaryView
  onStart: () => void
  onPause: () => void
  onResume: () => void
  onStop: () => void
  onRetry: () => void
  retryEnabled: boolean
}

function progressPercent(completed: number, failed: number, total: number) {
  if (total <= 0) {
    return 0
  }

  return Math.min(Math.round(((completed + failed) / total) * 100), 100)
}

function toneForRunState(state: CollectionRunSummaryView['runState']) {
  switch (state) {
    case 'completed':
      return 'positive'
    case 'active':
      return 'info'
    case 'paused':
      return 'warning'
    case 'failed':
      return 'critical'
    default:
      return 'neutral'
  }
}

export default function HeroRunPanel({
  overview,
  runControl,
  onStart,
  onPause,
  onResume,
  onStop,
  onRetry,
  retryEnabled,
}: HeroRunPanelProps) {
  const { t, locale } = useI18n()
  const completion = progressPercent(
    runControl.completedTaskCount,
    runControl.failedTaskCount,
      runControl.completedTaskCount +
      runControl.failedTaskCount +
      runControl.pendingTaskCount,
  )
  const canStart =
    runControl.runState !== 'active' && runControl.runState !== 'paused'
  const canPause = runControl.runState === 'active'
  const canResume = runControl.runState === 'paused'
  const canStop =
    runControl.runState === 'active' || runControl.runState === 'paused'
  const canRetry = retryEnabled && runControl.failedTaskCount > 0

  return (
    <section className="hero-panel surface-card">
      <div className="hero-panel__top">
        <div className="hero-panel__headline">
          <span className="eyebrow">{t('hero.eyebrow')}</span>
          <h1>{t('hero.title')}</h1>
          <p>{t('hero.description')}</p>
        </div>

        <div className="hero-panel__status">
          <StatePill
            tone={toneForRunState(runControl.runState)}
            label={runControl.statusLabel}
          />
          <StatusBadge tone="info">{overview.currentPhaseLabel}</StatusBadge>
          {overview.observationMode ? (
            <StatusBadge tone="warning">{t('settings.observationMode')}</StatusBadge>
          ) : null}
          <StatusBadge tone={overview.lastSuccessAt ? 'positive' : 'neutral'}>
            {t('hero.lastSuccess', {
              value: formatDateTime(overview.lastSuccessAt, locale),
            })}
          </StatusBadge>
        </div>
      </div>

      <div className="hero-panel__body">
        <div className="hero-panel__progress-card">
          <div className="hero-panel__progress-head">
            <div className="hero-panel__progress-text">
              <strong>{completion}%</strong>
              <span>{runControl.queueSummary}</span>
            </div>
            <div className="hero-panel__progress-meta">
              <span>{t('common.elapsed')}</span>
              <strong>{runControl.elapsedLabel}</strong>
            </div>
          </div>

          <div className="hero-panel__progress">
            <div className="progress-track">
              <div className="progress-track__fill" style={{ width: `${completion}%` }} />
            </div>
          </div>

          <div className="hero-panel__context-grid">
            <div>
              <span>{t('hero.activeAccount')}</span>
              <strong>{runControl.currentAccount}</strong>
            </div>
            <div>
              <span>{t('hero.activeGuild')}</span>
              <strong>{runControl.currentGuild}</strong>
            </div>
            <div>
              <span>{t('hero.activeChannel')}</span>
              <strong>{runControl.currentChannel}</strong>
            </div>
          </div>
        </div>

        <div className="hero-panel__actions-card">
          <div className="hero-panel__actions-head">
            <div>
              <span className="eyebrow">{t('common.currentPhase')}</span>
              <strong>{overview.currentPhaseLabel}</strong>
            </div>
            <div>
              <span className="eyebrow">{t('common.updated')}</span>
              <strong>{formatDateTime(overview.updatedAt, locale)}</strong>
            </div>
          </div>

          <div className="hero-panel__actions">
            <button className="primary-button" onClick={onStart} disabled={!canStart}>
              {t('hero.startCollection')}
            </button>
            <button className="ghost-button" onClick={onPause} disabled={!canPause}>
              {t('common.pause')}
            </button>
            <button className="ghost-button" onClick={onResume} disabled={!canResume}>
              {t('common.resume')}
            </button>
            <button className="danger-button" onClick={onStop} disabled={!canStop}>
              {t('common.stop')}
            </button>
            <button className="ghost-button" onClick={onRetry} disabled={!canRetry}>
              {t('hero.retryFailedChannels')}
            </button>
          </div>
        </div>
      </div>
    </section>
  )
}
