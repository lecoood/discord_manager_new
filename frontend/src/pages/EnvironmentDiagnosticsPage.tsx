import { useAppState } from '../app/useAppState'
import InlineAlert from '../components/InlineAlert'
import PlaceholderState from '../components/PlaceholderState'
import { StatePill } from '../components/StatusBadge'
import { useI18n } from '../i18n'
import { formatDateTime } from '../lib/format'

export default function EnvironmentDiagnosticsPage() {
  const { t, locale } = useI18n()
  const { model, refreshDiagnostics, openDrawer } = useAppState()

  if (!model) {
    return (
      <PlaceholderState
        title={t('app.loadingTitle')}
        message={t('app.loadingMessage')}
        tone="info"
      />
    )
  }

  return (
    <div className="page-stack">
      <section className="page-header surface-card">
        <div>
          <span className="eyebrow">{t('environment.headerEyebrow')}</span>
          <h1>{t('environment.headerTitle')}</h1>
          <p>{t('environment.headerDescription')}</p>
        </div>
        <div className="page-header__actions">
          <button className="primary-button" onClick={() => void refreshDiagnostics()}>
            {t('environment.recheck')}
          </button>
        </div>
      </section>

      <section className="surface-card diagnostics-hero">
        <div>
          <span className="eyebrow">{t('environment.heroEyebrow')}</span>
          <h2>{t('environment.heroTitle')}</h2>
          <p>{model.diagnostics.guideMessage}</p>
        </div>
        <StatePill
          tone={model.diagnostics.guideState === 'ready' ? 'positive' : 'warning'}
          label={
            model.diagnostics.guideState === 'ready'
              ? t('setup.readyBadge')
              : t('setup.attentionBadge')
          }
        />
      </section>

      <div className="diagnostic-grid">
        {model.diagnostics.items.map((item) => (
          <article
            key={item.key}
            className={`diagnostic-card surface-card diagnostic-card--${item.tone}`}
          >
            <div className="diagnostic-card__header">
              <div>
                <span className="eyebrow">{item.label}</span>
                <h3>{item.stateLabel}</h3>
              </div>
              <StatePill tone={item.tone} label={item.stateLabel} />
            </div>
            <p>{item.summary}</p>
            <small>{item.detail}</small>
            <div className="diagnostic-card__footer">
              <span>{t('setup.updatedAt', { value: formatDateTime(item.updatedAt, locale) })}</span>
              <button
                className="ghost-button"
                onClick={() =>
                  openDrawer({
                    title: item.label,
                    subtitle: item.stateLabel,
                    badge: item.stateLabel,
                    tone: item.tone,
                    sections: [
                      {
                        title: t('common.summary'),
                        rows: [
                          { label: t('common.summary'), value: item.summary },
                          { label: t('common.details'), value: item.detail },
                          { label: t('common.updated'), value: formatDateTime(item.updatedAt, locale) },
                        ],
                      },
                    ],
                  })
                }
              >
                {t('environment.viewDetails')}
              </button>
            </div>
          </article>
        ))}
      </div>

      <InlineAlert
        tone={model.diagnostics.guideState === 'ready' ? 'positive' : 'warning'}
        title={t('environment.routingTitle')}
        message={t('environment.routingMessage')}
      />
    </div>
  )
}
