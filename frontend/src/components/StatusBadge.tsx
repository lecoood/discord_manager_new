import type { Tone } from '../types'

interface StatusBadgeProps {
  tone: Tone
  children: React.ReactNode
}

export function StatusBadge({ tone, children }: StatusBadgeProps) {
  return <span className={`status-badge status-badge--${tone}`}>{children}</span>
}

interface StatePillProps {
  tone: Tone
  label: string
}

export function StatePill({ tone, label }: StatePillProps) {
  return (
    <span className={`state-pill state-pill--${tone}`}>
      <span className="state-pill__dot" />
      {label}
    </span>
  )
}
