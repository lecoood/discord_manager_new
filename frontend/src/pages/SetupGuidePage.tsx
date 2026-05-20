import { useNavigate } from 'react-router-dom'
import { appRoutes } from '../app/navigation'
import { useAppState } from '../app/useAppState'
import InlineAlert from '../components/InlineAlert'
import PlaceholderState from '../components/PlaceholderState'
import { StatePill } from '../components/StatusBadge'
import { useI18n } from '../i18n'
import { formatDateTime } from '../lib/format'
import { markSetupGuideCompleted } from '../services/setupGuideState'

export default function SetupGuidePage() {
  const { t, locale } = useI18n()
  const { loading, error, model, refreshModel, refreshDiagnostics } = useAppState()
  const navigate = useNavigate()

  if (loading) {
    return (
      <div className="setup-guide-shell">
        <div className="setup-guide-layout">
          <PlaceholderState
            title={t('setup.loadingTitle')}
            message={t('setup.loadingMessage')}
            tone="info"
          />
        </div>
      </div>
    )
  }

  if (error) {
    return (
      <div className="setup-guide-shell">
        <div className="setup-guide-layout">
          <PlaceholderState
            title={t('setup.unableToLoadTitle')}
            message={error}
            tone="critical"
            action={
              <button className="primary-button" onClick={() => void refreshModel()}>
                {t('common.reload')}
              </button>
            }
          />
        </div>
      </div>
    )
  }

  if (!model) {
    return (
      <div className="setup-guide-shell">
        <div className="setup-guide-layout">
          <PlaceholderState
            title={t('setup.unavailableTitle')}
            message={t('setup.unavailableMessage')}
            tone="warning"
          />
        </div>
      </div>
    )
  }

  const ready = model.diagnostics.guideState === 'ready'

  return (
    <div className="setup-guide-shell">
      <div className="setup-guide-layout">
        <section className="page-header surface-card">
          <div>
            <span className="eyebrow">{t('setup.headerEyebrow')}</span>
            <h1>{t('setup.headerTitle')}</h1>
            <p>{t('setup.headerDescription')}</p>
          </div>
          <div className="setup-guide-actions">
            <button className="ghost-button" onClick={() => void refreshDiagnostics()}>
              {t('setup.recheckEnvironment')}
            </button>
            {ready ? (
              <button
                className="primary-button"
                onClick={() => {
                  markSetupGuideCompleted()
                  navigate(appRoutes.dashboard)
                }}
              >
                {t('setup.openDashboard')}
              </button>
            ) : (
              <button
                className="primary-button"
                onClick={() => {
                  markSetupGuideCompleted()
                  navigate(appRoutes.diagnostics)
                }}
              >
                {t('setup.openDiagnostics')}
              </button>
            )}
          </div>
        </section>

        <section className="diagnostics-hero surface-card">
          <div>
            <span className="eyebrow">{t('setup.resultEyebrow')}</span>
            <h2>{ready ? t('setup.readyTitle') : t('setup.attentionTitle')}</h2>
            <p>{model.diagnostics.guideMessage}</p>
          </div>
          <StatePill
            tone={ready ? 'positive' : 'warning'}
            label={ready ? t('setup.readyBadge') : t('setup.attentionBadge')}
          />
        </section>

        <InlineAlert
          tone={ready ? 'positive' : 'warning'}
          title={ready ? t('setup.nextReadyTitle') : t('setup.nextAttentionTitle')}
          message={
            ready
              ? t('setup.nextReadyMessage')
              : t('setup.nextAttentionMessage')
          }
        />

        <div className="setup-guide-grid">
          {model.diagnostics.items.map((item) => (
            <article key={item.key} className="setup-guide-card surface-card">
              <div className="diagnostic-card__header">
                <div>
                  <span className="eyebrow">{item.label}</span>
                  <h3>{item.stateLabel}</h3>
                </div>
                <StatePill tone={item.tone} label={item.stateLabel} />
              </div>
              <p>{item.summary}</p>
              <small>{item.detail}</small>
              <div className="setup-guide-card__footer">
                <span>{t('setup.updatedAt', { value: formatDateTime(item.updatedAt, locale) })}</span>
              </div>
            </article>
          ))}
        </div>
      </div>
    </div>
  )
}
