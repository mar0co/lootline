import { useEffect, useState } from 'react'
import { Link, useParams, useSearchParams } from 'react-router'
import { RequireAuth } from '../components/RequireAuth'
import { CheckIcon, CopyIcon, KeyIcon } from '../components/icons'
import { StatusBadge } from '../components/orders/StatusBadge'
import { ApiError, errorMessage } from '../lib/api'
import { formatDate, formatPrice, platformName, regionLabel } from '../lib/format'
import type { OrderItem } from '../lib/types'
import { useOrder } from './CheckoutPage'
import { NotFoundPage } from './NotFoundPage'

export function OrderPage() {
  return (
    <RequireAuth>
      <OrderDetail />
    </RequireAuth>
  )
}

function OrderDetail() {
  const id = Number(useParams().id)
  const [params] = useSearchParams()
  const order = useOrder(id)

  useEffect(() => {
    document.title = `Order #${id} · Lootline`
  }, [id])

  if (!Number.isInteger(id) || id <= 0 || (order.error instanceof ApiError && order.error.status === 404)) return <NotFoundPage />
  if (order.isPending) return <div className="container-page py-16 text-muted-light">Loading your order…</div>
  if (order.isError) {
    return (
      <p role="alert" className="container-page py-16">
        {errorMessage(order.error)}
      </p>
    )
  }

  const o = order.data
  return (
    <div className="container-page max-w-4xl py-6 md:py-10">
      <Link to="/orders" className="text-sm font-bold text-muted-light hover:text-white">
        ← My orders
      </Link>
      <div className="mt-3 flex flex-wrap items-center gap-3">
        <h1 className="text-2xl font-extrabold md:text-3xl">Order #{o.id}</h1>
        <StatusBadge status={o.status} />
      </div>
      <p className="mt-1 text-sm text-muted-light">Placed {formatDate(o.created_at)}</p>

      {o.status === 'paid' && params.get('new') === '1' && (
        <div role="status" className="mt-5 flex gap-3 border-l-4 border-green bg-green/10 p-4">
          <CheckIcon className="h-5 w-5 shrink-0 text-green" />
          <p>
            <strong>Payment successful.</strong> Your keys are below. They stay here in your order history.
          </p>
        </div>
      )}
      {o.status === 'pending' && (
        <div className="mt-5 flex flex-wrap items-center justify-between gap-3 border-l-4 border-yellow bg-yellow/10 p-4">
          <p>This order is waiting for payment. Keys are shown once it's paid.</p>
          <Link to={`/checkout/${o.id}`} className="btn-primary">
            Continue to payment
          </Link>
        </div>
      )}
      {o.status === 'expired' && (
        <p className="mt-5 border-l-4 border-white/30 bg-white/5 p-4 text-muted-light">
          This order expired before it was paid. No money was taken and the keys went back on sale.
        </p>
      )}

      <ul className="mt-6 space-y-3">
        {o.items.map((item) => (
          <ItemCard key={item.id} item={item} />
        ))}
      </ul>

      <div className="mt-4 flex items-baseline justify-end gap-4">
        <span className="text-muted-light">{o.status === 'paid' ? 'Total paid' : 'Total'}</span>
        <span className="text-2xl font-extrabold">{formatPrice(o.total_cents)}</span>
      </div>
    </div>
  )
}

function ItemCard({ item }: { item: OrderItem }) {
  return (
    <li className="bg-brand-900/70 p-4">
      <div className="flex gap-4">
        <Link to={`/product/${item.product_slug}`} tabIndex={-1} aria-hidden="true" className="w-14 shrink-0 sm:w-16">
          <img src={item.cover_url} alt="" className="aspect-[3/4] w-full bg-brand-800 object-cover" />
        </Link>
        <div className="min-w-0 flex-1">
          <Link to={`/product/${item.product_slug}`} className="font-bold hover:text-yellow sm:text-lg">
            {item.product_name}
          </Link>
          <p className="text-sm text-muted-light">
            {platformName(item.platform)} · {regionLabel(item.region)} · Sold by {item.seller_name}
          </p>
          <p className="mt-1 text-sm">
            {item.quantity} × {formatPrice(item.unit_price_cents)}
            {item.discount_percent > 0 && (
              <span className="ml-2 text-muted">
                <s>{formatPrice(item.original_price_cents)}</s> {item.deal_label} −{item.discount_percent}%
              </span>
            )}
          </p>
        </div>
      </div>
      {item.keys && item.keys.length > 0 && (
        <div className="mt-4 space-y-2">
          {item.keys.map((code, i) => (
            <KeyRow key={code} code={code} label={`${item.product_name} key${item.keys!.length > 1 ? ` ${i + 1}` : ''}`} />
          ))}
          <p className="text-xs text-muted">Activate it in {platformName(item.platform)} under "Redeem a code".</p>
        </div>
      )}
    </li>
  )
}

// Keys are hidden until the buyer asks, so they don't leak in a screenshot or
// over someone's shoulder.
function KeyRow({ code, label }: { code: string; label: string }) {
  const [shown, setShown] = useState(false)
  const [copied, setCopied] = useState(false)

  useEffect(() => {
    if (!copied) return
    const t = setTimeout(() => setCopied(false), 1800)
    return () => clearTimeout(t)
  }, [copied])

  async function copy() {
    try {
      await navigator.clipboard.writeText(code)
      setCopied(true)
    } catch {
      setShown(true) // no clipboard access (e.g. plain http): show it so it can be selected
    }
  }

  return (
    <div className="flex flex-wrap items-center gap-2 bg-black/30 p-2 pl-3">
      <KeyIcon className="h-5 w-5 shrink-0 text-teal" />
      <code aria-label={shown ? `${label}: ${code}` : `${label}, hidden`} className="min-w-0 flex-1 font-mono text-base tracking-wider break-all select-all sm:text-lg">
        {shown ? code : code.replace(/[A-Za-z0-9]/g, '•')}
      </code>
      <div className="flex gap-2">
        <button type="button" onClick={() => setShown((s) => !s)} aria-pressed={shown} className="btn-secondary h-10 px-3 text-sm">
          {shown ? 'Hide' : 'Reveal key'}
        </button>
        <button type="button" onClick={copy} className="btn-secondary h-10 px-3 text-sm">
          {copied ? <CheckIcon className="h-4 w-4" /> : <CopyIcon className="h-4 w-4" />}
          {copied ? 'Copied' : 'Copy'}
        </button>
      </div>
    </div>
  )
}
