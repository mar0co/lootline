import type { OrderStatus } from '../../lib/types'

const STYLES: Record<OrderStatus, { label: string; className: string }> = {
  paid: { label: 'Paid', className: 'bg-green text-black' },
  pending: { label: 'Awaiting payment', className: 'bg-yellow text-black' },
  expired: { label: 'Expired', className: 'bg-white/15 text-muted-light' },
}

export function StatusBadge({ status }: { status: OrderStatus }) {
  const s = STYLES[status]
  return <span className={`inline-flex h-6 items-center px-2 text-xs font-extrabold tracking-wide uppercase ${s.className}`}>{s.label}</span>
}
