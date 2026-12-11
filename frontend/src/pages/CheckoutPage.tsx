import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useId, useRef, useState } from 'react'
import { Link, Navigate, useParams } from 'react-router'
import { RequireAuth } from '../components/RequireAuth'
import { AlertIcon, ClockIcon, ShieldIcon } from '../components/icons'
import { ApiError, apiFetch, apiPost, errorMessage } from '../lib/api'
import { cart } from '../lib/cart'
import { formatCountdown, formatPrice, platformName, regionLabel } from '../lib/format'
import type { Order } from '../lib/types'
import { useNow } from '../lib/useNow'
import { NotFoundPage } from './NotFoundPage'

type Outcome = 'approve' | 'decline' | 'error'

// The demo has no real payment provider, so the buyer picks what the
// "provider" does. No card number is ever asked for.
const OUTCOMES: { value: Outcome; title: string; description: string }[] = [
  { value: 'approve', title: 'Demo card', description: 'The payment goes through and your keys appear right away.' },
  { value: 'decline', title: 'Demo card (declined)', description: 'The bank declines it. Your keys stay reserved, so you can try again.' },
  { value: 'error', title: 'Payment provider outage', description: "The provider doesn't answer. Nothing is charged; you can retry." },
]

export function CheckoutPage() {
  return (
    <RequireAuth>
      <Checkout />
    </RequireAuth>
  )
}

export function useOrder(id: number) {
  return useQuery({
    queryKey: ['order', id],
    queryFn: () => apiFetch<Order>(`/orders/${id}`),
    enabled: Number.isInteger(id) && id > 0,
  })
}

function Checkout() {
  const id = Number(useParams().id)
  const order = useOrder(id)
  const now = useNow()
  const qc = useQueryClient()
  const radioName = useId()
  const [outcome, setOutcome] = useState<Outcome>('approve')
  const [payError, setPayError] = useState<string | null>(null)
  const justPaid = useRef(false)

  useEffect(() => {
    document.title = 'Payment · Lootline'
  }, [])

  const pay = useMutation({
    mutationFn: () => apiPost<Order>(`/orders/${id}/pay`, { simulate: outcome }),
    onSuccess: (paid) => {
      paid.items.forEach((item) => cart.remove(item.offer_id))
      // The order is now "paid", which makes this page redirect to the order
      // (below); the flag adds the "Payment successful" banner there.
      justPaid.current = true
      qc.setQueryData(['order', id], paid)
      qc.invalidateQueries({ queryKey: ['orders'] })
    },
    onError: (err) => {
      setPayError(errorMessage(err))
      if (err instanceof ApiError && err.status === 410) qc.invalidateQueries({ queryKey: ['order', id] })
    },
  })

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
  if (o.status === 'paid') return <Navigate to={`/orders/${o.id}${justPaid.current ? '?new=1' : ''}`} replace />
  const msLeft = Date.parse(o.expires_at) - now
  const expired = o.status === 'expired' || msLeft <= 0

  if (expired) {
    return (
      <div className="container-page max-w-2xl py-16">
        <h1 className="text-3xl font-extrabold">This order expired</h1>
        <p className="mt-3 text-muted-light">
          Keys are held for 15 minutes while you pay. This order wasn't paid in time, so its keys went back on sale. No money was taken, and your cart
          still has the items.
        </p>
        <Link to="/cart" className="btn-primary mt-6">
          Back to cart
        </Link>
      </div>
    )
  }

  return (
    <div className="container-page py-6 md:py-10">
      <h1 className="text-2xl font-extrabold md:text-3xl">Payment</h1>
      <p className="mt-2 flex items-center gap-2 font-semibold text-yellow" role="timer" aria-live="off">
        <ClockIcon className="h-4 w-4" />
        Your keys are reserved for <span className="tabular-nums">{formatCountdown(msLeft)}</span>
      </p>

      <div className="mt-6 grid items-start gap-6 lg:grid-cols-[minmax(0,1fr)_380px]">
        <section aria-labelledby={`${radioName}-legend`} className="bg-brand-900/70 p-5 md:p-6">
          <p className="flex gap-3 border-l-4 border-teal bg-teal/10 p-4 text-sm">
            <ShieldIcon className="h-5 w-5 shrink-0 text-teal" />
            <span>
              <strong>Simulated payment.</strong> Lootline is a demo shop: no card details are asked for and no real money is taken. Pick how the payment
              should go.
            </span>
          </p>

          <fieldset className="mt-5">
            <legend id={`${radioName}-legend`} className="text-lg font-extrabold">
              Payment outcome
            </legend>
            <div className="mt-3 space-y-2">
              {OUTCOMES.map((opt) => (
                <label
                  key={opt.value}
                  className={`flex cursor-pointer gap-3 border p-4 transition-colors ${outcome === opt.value ? 'border-yellow bg-yellow/5' : 'border-white/15 hover:border-white/40'}`}
                >
                  <input
                    type="radio"
                    name={radioName}
                    value={opt.value}
                    checked={outcome === opt.value}
                    onChange={() => setOutcome(opt.value)}
                    className="mt-1 h-4 w-4 accent-yellow"
                  />
                  <span>
                    <span className="block font-bold">{opt.title}</span>
                    <span className="block text-sm text-muted-light">{opt.description}</span>
                  </span>
                </label>
              ))}
            </div>
          </fieldset>
        </section>

        <aside aria-label="Order summary" className="bg-brand-900/90 p-5 lg:sticky lg:top-4 md:p-6">
          <h2 className="text-xl font-extrabold">Order #{o.id}</h2>
          <ul className="mt-4 space-y-3">
            {o.items.map((item) => (
              <li key={item.id} className="flex gap-3">
                <img src={item.cover_url} alt="" className="aspect-[3/4] w-12 shrink-0 bg-brand-800 object-cover" />
                <div className="min-w-0 flex-1 text-sm">
                  <p className="line-clamp-2 font-bold">{item.product_name}</p>
                  <p className="text-muted-light">
                    {platformName(item.platform)} · {regionLabel(item.region)}
                    {item.quantity > 1 && ` · ×${item.quantity}`}
                  </p>
                </div>
                <p className="shrink-0 font-bold">{formatPrice(item.unit_price_cents * item.quantity)}</p>
              </li>
            ))}
          </ul>
          <div className="mt-4 flex items-baseline justify-between border-t border-white/10 pt-3">
            <span className="font-bold">Total</span>
            <span className="text-2xl font-extrabold">{formatPrice(o.total_cents)}</span>
          </div>
          <p className="mt-1 text-xs text-muted">This price is locked for this order, even if a deal ends meanwhile.</p>

          {payError && (
            <p role="alert" className="mt-4 flex gap-2 border-l-4 border-pink bg-pink/10 px-3 py-2 text-sm font-semibold">
              <AlertIcon className="mt-0.5 h-4 w-4 shrink-0 text-pink" />
              {payError}
            </p>
          )}

          <button
            type="button"
            onClick={() => {
              setPayError(null)
              pay.mutate()
            }}
            disabled={pay.isPending}
            aria-busy={pay.isPending}
            className="btn-primary mt-5 h-12 w-full text-base"
          >
            {pay.isPending ? 'Processing payment…' : `Pay ${formatPrice(o.total_cents)}`}
          </button>
          <Link to="/cart" className="mt-3 block text-center text-sm font-bold text-muted-light hover:text-white">
            Back to cart
          </Link>
        </aside>
      </div>
    </div>
  )
}
