import type { ReactNode } from 'react'
import { useI18n } from '../i18n'

interface FilterBarProps {
  title?: string
  searchValue: string
  onSearchChange: (value: string) => void
  searchPlaceholder?: string
  children?: ReactNode
}

export default function FilterBar({
  title,
  searchValue,
  onSearchChange,
  searchPlaceholder = 'Search',
  children,
}: FilterBarProps) {
  const { t } = useI18n()
  return (
    <div className="filter-bar surface-card">
      <div className="filter-bar__primary">
        {title ? <span className="eyebrow">{title}</span> : null}
        <label className="search-input">
          <span>{t('common.search')}</span>
          <input
            value={searchValue}
            onChange={(event) => onSearchChange(event.target.value)}
            placeholder={searchPlaceholder}
          />
        </label>
      </div>
      {children ? <div className="filter-bar__controls">{children}</div> : null}
    </div>
  )
}
