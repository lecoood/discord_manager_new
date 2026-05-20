import type { ToastMessage } from '../types'
import { useI18n } from '../i18n'

interface ToastViewportProps {
  items: ToastMessage[]
  onDismiss: (id: string) => void
}

export default function ToastViewport({
  items,
  onDismiss,
}: ToastViewportProps) {
  const { t } = useI18n()
  return (
    <div className="toast-viewport">
      {items.map((item) => (
        <div key={item.id} className={`toast toast--${item.tone}`}>
          <div>
            <strong>{item.title}</strong>
            <p>{item.message}</p>
          </div>
          <button className="ghost-button" onClick={() => onDismiss(item.id)}>
            {t('common.close')}
          </button>
        </div>
      ))}
    </div>
  )
}
