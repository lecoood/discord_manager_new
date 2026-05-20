import type { ReactNode } from 'react'
import { useI18n } from '../i18n'
import PlaceholderState from './PlaceholderState'

export interface DataTableColumn<T> {
  key: string
  header: string
  className?: string
  render: (row: T) => ReactNode
}

interface DataTableProps<T> {
  columns: DataTableColumn<T>[]
  rows: T[]
  rowKey: (row: T) => string
  loading?: boolean
  error?: string
  emptyTitle: string
  emptyMessage: string
  onRowClick?: (row: T) => void
}

export default function DataTable<T>({
  columns,
  rows,
  rowKey,
  loading,
  error,
  emptyTitle,
  emptyMessage,
  onRowClick,
}: DataTableProps<T>) {
  const { t } = useI18n()
  if (loading) {
    return (
      <PlaceholderState
        title={t('table.loadingTitle')}
        message={t('table.loadingMessage')}
        tone="info"
      />
    )
  }

  if (error) {
    return (
      <PlaceholderState
        title={t('table.errorTitle')}
        message={error}
        tone="critical"
      />
    )
  }

  if (rows.length === 0) {
    return (
      <PlaceholderState
        title={emptyTitle}
        message={emptyMessage}
        tone="neutral"
      />
    )
  }

  return (
    <div className="table-shell">
      <table className="data-table">
        <thead>
          <tr>
            {columns.map((column) => (
              <th key={column.key} className={column.className}>
                {column.header}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => (
            <tr
              key={rowKey(row)}
              onClick={onRowClick ? () => onRowClick(row) : undefined}
              className={onRowClick ? 'data-table__clickable-row' : undefined}
            >
              {columns.map((column) => (
                <td key={column.key} className={column.className}>
                  {column.render(row)}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
