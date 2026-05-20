import type { Tone } from '../types'

interface InlineAlertProps {
  tone: Tone
  title: string
  message: string
}

export default function InlineAlert({
  tone,
  title,
  message,
}: InlineAlertProps) {
  return (
    <div className={`inline-alert inline-alert--${tone}`}>
      <strong>{title}</strong>
      <p>{message}</p>
    </div>
  )
}
