import { useTranslation } from 'react-i18next'
import type { Status } from '../api/catalog'
import { STATUS_TEXT } from '../lib/status'

const COLORS: Record<Status, string> = {
  planning: 'text-status-plan bg-status-plan/12',
  watching: 'text-status-watch bg-status-watch/12',
  paused: 'text-status-pause bg-status-pause/12',
  completed: 'text-status-done bg-status-done/12',
  dropped: 'text-status-drop bg-status-drop/12',
}

/** A small colored label with the status in words. */
export function StatusChip({ status }: { status: Status }) {
  const { t } = useTranslation()
  return (
    <span className={`inline-flex items-center rounded-md px-2 py-0.5 text-xs font-bold whitespace-nowrap ${COLORS[status]}`}>
      {t(STATUS_TEXT[status])}
    </span>
  )
}
