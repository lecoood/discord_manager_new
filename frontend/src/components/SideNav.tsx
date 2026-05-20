import { NavLink } from 'react-router-dom'
import { primaryNavigationItems } from '../app/navigation'
import { useI18n } from '../i18n'

type SideNavMode = 'full' | 'compact' | 'top'

function NavigationIcon({ path }: { path: string }) {
  switch (path) {
    case '/':
      return (
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <rect x="4" y="4" width="6" height="6" rx="1.5" />
          <rect x="14" y="4" width="6" height="6" rx="1.5" />
          <rect x="4" y="14" width="6" height="6" rx="1.5" />
          <rect x="14" y="14" width="6" height="6" rx="1.5" />
        </svg>
      )
    case '/accounts':
      return (
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <path d="M12 13a4 4 0 1 0-4-4 4 4 0 0 0 4 4Z" />
          <path d="M5 19a7 7 0 0 1 14 0" />
        </svg>
      )
    case '/guilds':
      return (
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <path d="M12 4 5 7.5v4.5c0 4.3 2.5 6.8 7 8 4.5-1.2 7-3.7 7-8V7.5Z" />
          <path d="M9.5 11.5h5" />
          <path d="M9.5 14.5h5" />
        </svg>
      )
    case '/channels':
      return (
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <path d="M9 4 7 20" />
          <path d="M17 4 15 20" />
          <path d="M4 9h16" />
          <path d="M3 15h16" />
        </svg>
      )
    case '/members':
      return (
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <path d="M9.5 12a3 3 0 1 0-3-3 3 3 0 0 0 3 3Z" />
          <path d="M16.5 13.5a2.5 2.5 0 1 0-2.5-2.5 2.5 2.5 0 0 0 2.5 2.5Z" />
          <path d="M4.5 19a5 5 0 0 1 10 0" />
          <path d="M14.5 19a4 4 0 0 1 5-3.8" />
        </svg>
      )
    case '/task-control':
      return (
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <path d="M5 7h14" />
          <path d="M5 12h14" />
          <path d="M5 17h14" />
          <circle cx="9" cy="7" r="2" />
          <circle cx="15" cy="12" r="2" />
          <circle cx="11" cy="17" r="2" />
        </svg>
      )
    case '/logs':
      return (
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <path d="M7 5h10" />
          <path d="M7 10h10" />
          <path d="M7 15h10" />
          <path d="M7 20h6" />
          <circle cx="5" cy="5" r="1" fill="currentColor" stroke="none" />
          <circle cx="5" cy="10" r="1" fill="currentColor" stroke="none" />
          <circle cx="5" cy="15" r="1" fill="currentColor" stroke="none" />
          <circle cx="5" cy="20" r="1" fill="currentColor" stroke="none" />
        </svg>
      )
    case '/diagnostics':
      return (
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <path d="M12 4 4.5 8v5c0 4.1 2.6 6.7 7.5 8 4.9-1.3 7.5-3.9 7.5-8V8Z" />
          <path d="M12 8v5" />
          <circle cx="12" cy="16.5" r="1" fill="currentColor" stroke="none" />
        </svg>
      )
    case '/settings':
      return (
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <circle cx="12" cy="12" r="3" />
          <path d="M12 3v3" />
          <path d="M12 18v3" />
          <path d="M3 12h3" />
          <path d="M18 12h3" />
          <path d="m5.6 5.6 2.1 2.1" />
          <path d="m16.3 16.3 2.1 2.1" />
          <path d="m18.4 5.6-2.1 2.1" />
          <path d="m7.7 16.3-2.1 2.1" />
        </svg>
      )
    default:
      return (
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <circle cx="12" cy="12" r="8" />
        </svg>
      )
  }
}

export default function SideNav({ mode = 'full' }: { mode?: SideNavMode }) {
  const { t } = useI18n()
  const isCompact = mode === 'compact'
  const isTop = mode === 'top'
  const brandTitle = t('nav.brandTitle')

  return (
    <nav className={`side-nav side-nav--${mode}`} aria-label={brandTitle}>
      <div className="brand-card">
        <span className="brand-card__eyebrow">{t('nav.brandEyebrow')}</span>
        <strong>{brandTitle}</strong>
        {!isCompact ? <p>{t('nav.brandDescription')}</p> : <span className="brand-card__mark">DM</span>}
      </div>

      <div className="side-nav__items">
        {primaryNavigationItems.map((item) => (
          <NavLink
            key={item.path}
            to={item.path}
            end={item.path === '/'}
            className={({ isActive }) =>
              isActive ? 'side-nav__item side-nav__item--active' : 'side-nav__item'
            }
            title={isCompact ? t(item.labelKey) : undefined}
            aria-label={t(item.labelKey)}
          >
            <span className="side-nav__icon">
              <NavigationIcon path={item.path} />
            </span>
            <span className="side-nav__item-copy">
              <strong>{t(item.labelKey)}</strong>
              {!isCompact && !isTop ? <span>{t(item.descriptionKey)}</span> : null}
            </span>
          </NavLink>
        ))}
      </div>
    </nav>
  )
}
