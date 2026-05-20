import { useI18n } from '../i18n'
import { StatusBadge } from './StatusBadge'
import type { MetricItem, Tone } from '../types'

interface SummaryCardProps {
  title: string
  value: string
  meta?: string
  tone?: Tone
  emphasis?: 'default' | 'feature'
}

export function SummaryCard({
  title,
  value,
  meta,
  tone = 'neutral',
  emphasis = 'default',
}: SummaryCardProps) {
  return (
    <article
      className={`summary-card surface-card summary-card--${tone} ${
        emphasis === 'feature' ? 'summary-card--feature' : ''
      }`}
    >
      <span className="eyebrow">{title}</span>
      <strong className="summary-card__value">{value}</strong>
      {meta ? <p className="summary-card__meta">{meta}</p> : null}
    </article>
  )
}

interface ResultCardProps {
  title: string
  subtitle: string
  tone: Tone
  statusLabel: string
  metrics: MetricItem[]
  onClick?: () => void
}

export function ResultCard({
  title,
  subtitle,
  tone,
  statusLabel,
  metrics,
  onClick,
}: ResultCardProps) {
  const { t } = useI18n()

  return (
    <article
      className={`result-card surface-card result-card--${tone}`}
      onClick={onClick}
      role={onClick ? 'button' : undefined}
      tabIndex={onClick ? 0 : undefined}
      onKeyDown={
        onClick
          ? (event) => {
              if (event.key === 'Enter' || event.key === ' ') {
                event.preventDefault()
                onClick()
              }
            }
          : undefined
      }
    >
      <div className="result-card__header">
        <div>
          <h3>{title}</h3>
          <p>{subtitle}</p>
        </div>
        <StatusBadge tone={tone}>{statusLabel}</StatusBadge>
      </div>
      <dl className="metric-grid">
        {metrics.map((item) => (
          <div key={item.label} className="metric-grid__item">
            <dt>{item.label}</dt>
            <dd>{item.value}</dd>
          </div>
        ))}
      </dl>
      {onClick ? <span className="result-card__action">{t('common.viewDetails')}</span> : null}
    </article>
  )
}
