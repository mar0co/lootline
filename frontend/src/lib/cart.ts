import { useSyncExternalStore } from 'react'

// The guest cart: offer ids and quantities, kept in localStorage so it
// survives reloads. The server quotes fresh prices (with current deals)
// whenever the cart is shown, and decides the price again at checkout.
//
// seenPriceCents is only a memory of the last price the buyer was shown for
// that offer. It is never trusted as a price: the cart compares it with the
// fresh quote to tell the buyer "price changed from €X to €Y".

export type CartLine = { offerId: number; quantity: number; seenPriceCents?: number }

const KEY = 'lootline.cart.v1'
export const MAX_QUANTITY = 10

function read(): CartLine[] {
  try {
    const parsed: unknown = JSON.parse(localStorage.getItem(KEY) ?? '[]')
    if (!Array.isArray(parsed)) return []
    return parsed.filter(
      (l): l is CartLine =>
        Number.isInteger(l?.offerId) &&
        l.offerId > 0 &&
        Number.isInteger(l?.quantity) &&
        l.quantity > 0 &&
        (l.seenPriceCents === undefined || (Number.isInteger(l.seenPriceCents) && l.seenPriceCents > 0)),
    )
  } catch {
    return []
  }
}

// useSyncExternalStore needs the same array object until something changes.
let snapshot: CartLine[] = typeof localStorage === 'undefined' ? [] : read()
const listeners = new Set<() => void>()

function write(lines: CartLine[]) {
  snapshot = lines
  try {
    localStorage.setItem(KEY, JSON.stringify(lines))
  } catch {
    // Private mode or full storage: the cart still works for this page view.
  }
  listeners.forEach((l) => l())
}

if (typeof window !== 'undefined') {
  // Keep tabs in sync: adding to cart in one tab updates the others.
  window.addEventListener('storage', (e) => {
    if (e.key === KEY) {
      snapshot = read()
      listeners.forEach((l) => l())
    }
  })
}

export const cart = {
  add(offerId: number, quantity = 1, seenPriceCents?: number) {
    const existing = snapshot.find((l) => l.offerId === offerId)
    const seen = seenPriceCents ? { seenPriceCents } : {}
    write(
      existing
        ? snapshot.map((l) => (l.offerId === offerId ? { ...l, ...seen, quantity: Math.min(MAX_QUANTITY, l.quantity + quantity) } : l))
        : [...snapshot, { offerId, quantity: Math.min(MAX_QUANTITY, quantity), ...seen }],
    )
  },
  /** The buyer has now seen (and accepted) these prices: offer id -> cents. */
  acceptPrices(prices: Map<number, number>) {
    if (!snapshot.some((l) => prices.has(l.offerId) && prices.get(l.offerId) !== l.seenPriceCents)) return
    write(snapshot.map((l) => (prices.has(l.offerId) ? { ...l, seenPriceCents: prices.get(l.offerId) } : l)))
  },
  setQuantity(offerId: number, quantity: number) {
    write(
      quantity <= 0
        ? snapshot.filter((l) => l.offerId !== offerId)
        : snapshot.map((l) => (l.offerId === offerId ? { ...l, quantity: Math.min(MAX_QUANTITY, quantity) } : l)),
    )
  },
  remove(offerId: number) {
    write(snapshot.filter((l) => l.offerId !== offerId))
  },
  clear() {
    write([])
  },
}

function subscribe(listener: () => void) {
  listeners.add(listener)
  return () => listeners.delete(listener)
}

export function useCart(): CartLine[] {
  return useSyncExternalStore(subscribe, () => snapshot, () => snapshot)
}

export function useCartCount(): number {
  return useCart().reduce((n, l) => n + l.quantity, 0)
}
