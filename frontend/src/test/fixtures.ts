import type { Order, OrderItem, Quote, QuoteLine } from '../lib/types'

export const ME = { id: 1, email: 'ana@example.com' }
export const UNAUTHENTICATED: [number, unknown] = [401, { error: { code: 'unauthenticated', message: 'Log in to continue.' } }]

export function quoteLine(offerId: number, price: number, extra: Partial<QuoteLine> = {}): QuoteLine {
  return {
    offer_id: offerId,
    status: 'ok',
    quantity: 1,
    available: 5,
    product_slug: `game-${offerId}`,
    product_name: `Game ${offerId}`,
    cover_url: 'c.jpg',
    seller_name: 'KeyKing',
    platform: 'steam',
    region: 'global',
    unit_price_cents: price,
    original_price_cents: price,
    discount_percent: 0,
    ...extra,
  }
}

export function quote(...lines: QuoteLine[]): Quote {
  return {
    lines,
    total_cents: lines.reduce((s, l) => s + l.unit_price_cents * l.quantity, 0),
    deals_available: true,
    purchasable: lines.every((l) => l.status === 'ok'),
  }
}

export function orderItem(offerId: number, price: number, extra: Partial<OrderItem> = {}): OrderItem {
  return {
    id: offerId * 10,
    offer_id: offerId,
    product_slug: `game-${offerId}`,
    product_name: `Game ${offerId}`,
    cover_url: 'c.jpg',
    seller_name: 'KeyKing',
    platform: 'steam',
    region: 'global',
    quantity: 1,
    unit_price_cents: price,
    original_price_cents: price,
    discount_percent: 0,
    ...extra,
  }
}

export function order(id: number, extra: Partial<Order> = {}): Order {
  const items = extra.items ?? [orderItem(1, 1000)]
  return {
    id,
    status: 'pending',
    total_cents: items.reduce((s, i) => s + i.unit_price_cents * i.quantity, 0),
    created_at: new Date().toISOString(),
    expires_at: new Date(Date.now() + 15 * 60_000).toISOString(),
    items,
    ...extra,
  }
}
