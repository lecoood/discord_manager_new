import type { Tone } from '../types'

interface PlaceholderStateProps {
  title: string
  message: string
  tone?: Tone
  action?: React.ReactNode
}

function iconForTone(tone: Tone) {
  switch (tone) {
    case 'positive':
      return 'OK'
    case 'warning':
      return '!'
    case 'critical':
      return 'X'
    case 'info':
      return 'i'
    default:
      return '...'
  }
}

export default function PlaceholderState({
  title,
  message,
  tone = 'neutral',
  action,
}: PlaceholderStateProps) {
  return (
    <div className={`placeholder-state placeholder-state--${tone}`}>
      <span className="placeholder-state__icon">{iconForTone(tone)}</span>
      <div>
        <h3>{title}</h3>
        <p>{message}</p>
      </div>
      {action ? <div className="placeholder-state__action">{action}</div> : null}
    </div>
  )
}
