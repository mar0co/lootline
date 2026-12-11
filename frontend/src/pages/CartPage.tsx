import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useMemo, useRef, useState } from 'react'
import { Link, useNavigate } from 'react-router'
import { AlertIcon, BoltIcon, LockIcon, MinusIcon, PlusIcon, ShieldIcon, TrashIcon } from '../components/icons'
import { ApiError, apiPost, errorMessage } from '../lib/api'
import { ME_KEY, newIdempotencyKey, useMe } from '../lib/auth'
import { MAX_QUANTITY, cart, useCart, type CartLine } from '../lib/cart'
import { formatPrice, platformName, regionLabel } from '../lib/format'
import type { Order, Quote, QuoteLine } from '../lib/types'

type PriceChange = { offerId: number; name: string; from: number; to: number }

// The cart page. What happens here, and why:
//
//  1. The browser only knows offer ids and quantities. Every time the cart is
//     shown we ask the server for a quote: current base price, current deals,
//     and current stock.
//  2. If a quoted price differs from the price the buyer last saw (a deal
//     ended, the deals service is down), we say so and make them accept the
//     new price before they can check out.
//  3. Checkout sends the prices on screen back to the server. If they no
//     longer match (the deal ended a second ago), the server answers 409 with
//     a fresh quote, which lands in step 2 again.
export function CartPage() {
  const lines = useCart()
  const me = useMe()
  const navigate = useNavigate()
  const qc = useQueryClient()

  useEffect(() => {
    document.title = 'Cart · Lootline'
  }, [])

  const items = useMemo(() => lines.map((l) => ({ offer_id: l.offerId, quantity: l.quantity })), [lines])
  const quoteKey = ['quote', items]
  const quote = useQuery({
    queryKey: quoteKey,
    queryFn: () => apiPost<Quote>('/cart/quote', { items }),
    enabled: items.length > 0,
    placeholderData: keepPreviousData,
  })
  const q = items.length > 0 ? quote.data : undefined

  // Lines added before we remembered prices: their first quote is what they saw.
  useEffect(() => {
    if (!q) return
    const unseen = new Map(
      q.lines.filter((l) => l.status !== 'unavailable' && lines.find((c) => c.offerId === l.offer_id)?.seenPriceCents === undefined).map((l) => [l.offer_id, l.unit_price_cents]),
    )
    if (unseen.size) cart.acceptPrices(unseen)
  }, [q, lines])

  const changes = useMemo(() => priceChanges(q, lines), [q, lines])

  // A deal on screen can end while the buyer looks at the cart: re-quote then.
  const refetch = quote.refetch
  useEffect(() => {
    const ends = q?.lines.map((l) => (l.deal_ends_at ? Date.parse(l.deal_ends_at) - Date.now() : Infinity)).filter((ms) => ms > 0) ?? []
    const soonest = Math.min(...ends)
    if (!Number.isFinite(soonest) || soonest > 24 * 3600_000) return
    const t = setTimeout(() => refetch(), soonest + 1000)
    return () => clearTimeout(t)
  }, [q, refetch])

  // One idempotency key per checkout attempt: a double click or a retry after
  // a network error sends the same key, so the server creates one order.
  const attempt = useRef<{ signature: string; key: string } | null>(null)
  const [checkoutError, setCheckoutError] = useState<string | null>(null)

  const placeOrder = useMutation({
    mutationFn: (quoted: Quote) => {
      const body = quoted.lines.map((l) => ({ offer_id: l.offer_id, quantity: l.quantity, unit_price_cents: l.unit_price_cents }))
      const signature = JSON.stringify(body)
      if (attempt.current?.signature !== signature) attempt.current = { signature, key: newIdempotencyKey() }
      return apiPost<Order>('/orders', { items: body, idempotency_key: attempt.current.key })
    },
    onSuccess: (order) => {
      navigate(`/checkout/${order.id}`)
      qc.setQueryData(['order', order.id], order)
    },
    onError: (err) => {
      if (err instanceof ApiError && err.status === 409) {
        const fresh = (err.body as { quote?: Quote } | null)?.quote
        if (fresh) qc.setQueryData(quoteKey, fresh)
        // A price change shows its own notice; stock problems show on the lines.
        setCheckoutError(err.code === 'price_changed' ? null : err.message)
        return
      }
      if (err instanceof ApiError && err.status === 401) {
        qc.setQueryData(ME_KEY, null)
        navigate('/login?next=/cart')
        return
      }
      setCheckoutError(errorMessage(err))
    },
  })

  function onCheckout() {
    if (!q) return
    setCheckoutError(null)
    if (changes.length > 0) {
      cart.acceptPrices(new Map(q.lines.map((l) => [l.offer_id, l.unit_price_cents])))
      return
    }
    if (!me.data) {
      navigate('/login?next=/cart')
      return
    }
    placeOrder.mutate(q)
  }

  if (lines.length === 0) {
    return (
      <div className="container-page py-16 text-center">
        <h1 className="text-3xl font-extrabold">Your cart is empty</h1>
        <p className="mt-3 text-muted-light">Find a game you like and add it to your cart.</p>
        <Link to="/store" className="btn-primary mt-6">
          Browse games
        </Link>
      </div>
    )
  }

  const itemCount = lines.reduce((n, l) => n + l.quantity, 0)
  const original = q?.lines.reduce((sum, l) => sum + l.original_price_cents * l.quantity, 0) ?? 0
  const savings = q ? original - q.total_cents : 0

  return (
    <div className="container-page py-6 md:py-10">
      <h1 className="text-2xl font-extrabold md:text-3xl">
        Cart <span className="text-muted">({itemCount})</span>
      </h1>

      <div className="mt-6 grid items-start gap-6 lg:grid-cols-[minmax(0,1fr)_380px]">
        <div className="space-y-4">
          {changes.length > 0 && (
            <div role="alert" className="border-l-4 border-yellow bg-yellow/10 p-4">
              <p className="flex items-center gap-2 font-extrabold">
                <AlertIcon className="h-5 w-5 text-yellow" />
                {changes.length === 1 ? 'A price has changed' : 'Some prices have changed'}
              </p>
              <ul className="mt-2 space-y-1 text-[15px]">
                {changes.map((c) => (
                  <li key={c.offerId}>
                    {c.name}: price changed from <s className="text-muted-light">{formatPrice(c.from)}</s> to <strong>{formatPrice(c.to)}</strong>
                  </li>
                ))}
              </ul>
              <p className="mt-2 text-sm text-muted-light">Deals can end while items sit in a cart. Check the new total and accept it to continue.</p>
            </div>
          )}
          {q && !q.deals_available && (
            <p role="status" className="border-l-4 border-white/30 bg-white/5 p-4 text-sm text-muted-light">
              Deals are temporarily unavailable, so regular prices are shown.
            </p>
          )}
          {quote.isError && !q && (
            <p role="alert" className="border-l-4 border-pink bg-pink/10 p-4">
              {errorMessage(quote.error)}{' '}
              <button type="button" onClick={() => quote.refetch()} className="font-bold text-teal underline">
                Try again
              </button>
            </p>
          )}

          <ul className="space-y-3" aria-busy={quote.isFetching}>
            {q
              ? q.lines.map((l) => <CartRow key={l.offer_id} line={l} />)
              : lines.map((l) => <li key={l.offerId} className="h-32 animate-pulse bg-brand-900/70" />)}
          </ul>
        </div>

        <aside aria-label="Order summary" className="bg-brand-900/90 p-5 lg:sticky lg:top-4 md:p-6">
          <h2 className="text-xl font-extrabold">Summary</h2>
          <dl className="mt-4 space-y-2 text-[15px]">
            <div className="flex justify-between">
              <dt className="text-muted-light">Items ({itemCount})</dt>
              <dd>{q ? formatPrice(original) : '…'}</dd>
            </div>
            {savings > 0 && (
              <div className="flex justify-between text-green">
                <dt>Deal savings</dt>
                <dd>−{formatPrice(savings)}</dd>
              </div>
            )}
            <div className="flex items-baseline justify-between border-t border-white/10 pt-3">
              <dt className="font-bold">Total</dt>
              <dd className="text-2xl font-extrabold" data-testid="cart-total">
                {q ? formatPrice(q.total_cents) : '…'}
              </dd>
            </div>
          </dl>

          {checkoutError && (
            <p role="alert" className="mt-4 border-l-4 border-pink bg-pink/10 px-3 py-2 text-sm font-semibold">
              {checkoutError}
            </p>
          )}

          <button
            type="button"
            onClick={onCheckout}
            disabled={!q || !q.purchasable || placeOrder.isPending || me.isPending}
            className="btn-primary mt-5 h-12 w-full text-base"
          >
            {placeOrder.isPending ? 'Reserving your keys…' : changes.length > 0 ? 'Accept new prices' : me.data ? 'Go to payment' : 'Log in to check out'}
          </button>
          {q && !q.purchasable && <p className="mt-2 text-sm text-muted-light">Fix the items marked above to continue.</p>}

          <ul className="mt-5 space-y-2 text-sm text-muted-light">
            <li className="flex gap-2">
              <LockIcon className="h-4 w-4 shrink-0 text-teal" /> Keys are reserved for you for 15 minutes at checkout.
            </li>
            <li className="flex gap-2">
              <BoltIcon className="h-4 w-4 shrink-0 text-teal" /> Instant delivery to your account after payment.
            </li>
            <li className="flex gap-2">
              <ShieldIcon className="h-4 w-4 shrink-0 text-teal" /> You pay the price shown here, never more.
            </li>
          </ul>
        </aside>
      </div>
    </div>
  )
}

function priceChanges(q: Quote | undefined, lines: CartLine[]): PriceChange[] {
  if (!q) return []
  return q.lines.flatMap((l) => {
    const seen = lines.find((c) => c.offerId === l.offer_id)?.seenPriceCents
    return l.status !== 'unavailable' && seen !== undefined && seen !== l.unit_price_cents
      ? [{ offerId: l.offer_id, name: l.product_name, from: seen, to: l.unit_price_cents }]
      : []
  })
}

function CartRow({ line: l }: { line: QuoteLine }) {
  const max = Math.min(MAX_QUANTITY, Math.max(l.available, 1))
  const name = l.product_name || 'Unavailable item'

  return (
    <li className="flex gap-3 bg-brand-900/70 p-3 sm:gap-4 sm:p-4">
      {l.product_slug ? (
        <Link to={`/product/${l.product_slug}`} className="w-16 shrink-0 sm:w-20" tabIndex={-1} aria-hidden="true">
          <img src={l.cover_url} alt="" className="aspect-[3/4] w-full bg-brand-800 object-cover" loading="lazy" />
        </Link>
      ) : (
        <div className="aspect-[3/4] w-16 shrink-0 bg-brand-800 sm:w-20" />
      )}
      <div className="flex min-w-0 flex-1 flex-col">
        <div className="flex items-start justify-between gap-3">
          <div className="min-w-0">
            {l.product_slug ? (
              <Link to={`/product/${l.product_slug}`} className="line-clamp-2 font-bold hover:text-yellow sm:text-lg">
                {name}
              </Link>
            ) : (
              <p className="font-bold">{name}</p>
            )}
            {l.seller_name && (
              <p className="mt-0.5 text-sm text-muted-light">
                {platformName(l.platform)} · {regionLabel(l.region)} · Sold by {l.seller_name}
              </p>
            )}
            {l.deal_label && l.discount_percent > 0 && (
              <p className="mt-1.5 inline-flex bg-pink px-1.5 py-0.5 text-xs font-extrabold text-white">
                {l.deal_label} −{l.discount_percent}%
              </p>
            )}
          </div>
          {l.status !== 'unavailable' && (
            <div className="shrink-0 text-right">
              {l.discount_percent > 0 && <s className="block text-sm text-muted">{formatPrice(l.original_price_cents * l.quantity)}</s>}
              <p className="text-lg font-extrabold">{formatPrice(l.unit_price_cents * l.quantity)}</p>
              {l.quantity > 1 && <p className="text-xs text-muted">{formatPrice(l.unit_price_cents)} each</p>}
            </div>
          )}
        </div>

        {l.status !== 'ok' && (
          <p className="mt-2 flex items-center gap-1.5 text-sm font-bold text-pink">
            <AlertIcon className="h-4 w-4" />
            {l.status === 'insufficient_stock'
              ? `Only ${l.available} left. Lower the quantity to continue.`
              : l.status === 'sold_out'
                ? 'Sold out. Remove it to continue.'
                : 'This offer is no longer available. Remove it to continue.'}
          </p>
        )}

        <div className="mt-auto flex items-center justify-between gap-3 pt-3">
          {l.status === 'unavailable' ? (
            <span />
          ) : (
            <div className="flex items-center border border-white/20" role="group" aria-label={`Quantity of ${name}`}>
              <button
                type="button"
                onClick={() => cart.setQuantity(l.offer_id, l.quantity - 1)}
                aria-label={`Decrease quantity of ${name}`}
                className="grid h-11 w-11 place-items-center hover:bg-white/10"
              >
                <MinusIcon className="h-4 w-4" />
              </button>
              <span className="w-8 text-center font-bold" aria-live="polite">
                {l.quantity}
              </span>
              <button
                type="button"
                onClick={() => cart.setQuantity(l.offer_id, l.quantity + 1)}
                disabled={l.quantity >= max}
                aria-label={`Increase quantity of ${name}`}
                className="grid h-11 w-11 place-items-center hover:bg-white/10 disabled:cursor-not-allowed disabled:opacity-30"
              >
                <PlusIcon className="h-4 w-4" />
              </button>
            </div>
          )}
          <button
            type="button"
            onClick={() => cart.remove(l.offer_id)}
            aria-label={`Remove ${name} from cart`}
            className="flex h-11 items-center gap-1.5 px-2 text-sm font-bold text-muted-light hover:text-white"
          >
            <TrashIcon className="h-4 w-4" />
            <span className="hidden sm:inline">Remove</span>
          </button>
        </div>
      </div>
    </li>
  )
}
