import { useEffect } from 'react'
import type { DrawerPanel } from '../types'
import { useI18n } from '../i18n'
import { StatusBadge } from './StatusBadge'

interface DetailDrawerProps {
  panel?: DrawerPanel
  onClose: () => void
}

export default function DetailDrawer({ panel, onClose }: DetailDrawerProps) {
  const { t } = useI18n()

  useEffect(() => {
    if (!panel) {
      return undefined
    }

    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        onClose()
      }
    }

    window.addEventListener('keydown', handleKeyDown)
    return () => window.removeEventListener('keydown', handleKeyDown)
  }, [onClose, panel])

  if (!panel) {
    return null
  }

  return (
    <div className="detail-drawer-backdrop" onClick={onClose}>
      <aside
        className="detail-drawer"
        role="dialog"
        aria-modal="true"
        aria-labelledby="detail-drawer-title"
        onClick={(event) => event.stopPropagation()}
      >
        <div className="detail-drawer__header">
          <div>
            <span className="eyebrow">{t('drawer.eyebrow')}</span>
            <h2 id="detail-drawer-title">{t('drawer.title')}</h2>
          </div>
          <button className="ghost-button detail-drawer__close" onClick={onClose}>
            {t('common.close')}
          </button>
        </div>

        <div className="detail-drawer__content">
          <div className="detail-drawer__summary">
            <div>
              <h3>{panel.title}</h3>
              {panel.subtitle ? <p>{panel.subtitle}</p> : null}
            </div>
            {panel.badge ? (
              <StatusBadge tone={panel.tone ?? 'neutral'}>{panel.badge}</StatusBadge>
            ) : null}
          </div>

          {panel.sections.map((section) => (
            <section key={section.title} className="detail-drawer__section">
              <h4>{section.title}</h4>
              {section.rows ? (
                <dl className="detail-list">
                  {section.rows.map((row) => (
                    <div key={row.label} className="detail-list__row">
                      <dt>{row.label}</dt>
                      <dd>{row.value}</dd>
                    </div>
                  ))}
                </dl>
              ) : null}
              {section.text ? <p>{section.text}</p> : null}
              {section.code ? <pre>{section.code}</pre> : null}
            </section>
          ))}
        </div>
      </aside>
    </div>
  )
}
