import { afterEach, describe, expect, it } from 'vitest'
import { MAX_QUANTITY, cart } from './cart'

const stored = () => JSON.parse(localStorage.getItem('lootline.cart.v1') ?? '[]')

afterEach(() => cart.clear())

describe('cart', () => {
  it('adds offers and merges repeats into one line', () => {
    cart.add(7)
    cart.add(7)
    cart.add(9, 3)
    expect(stored()).toEqual([
      { offerId: 7, quantity: 2 },
      { offerId: 9, quantity: 3 },
    ])
  })

  it('caps the quantity and removes lines set to zero', () => {
    cart.add(7, 50)
    expect(stored()[0].quantity).toBe(MAX_QUANTITY)
    cart.setQuantity(7, 0)
    expect(stored()).toEqual([])
  })

  it('remembers only the last price the buyer saw, and updates it when accepted', () => {
    cart.add(7, 1, 1000)
    expect(stored()).toEqual([{ offerId: 7, quantity: 1, seenPriceCents: 1000 }])
    cart.acceptPrices(new Map([[7, 2000]]))
    expect(stored()[0].seenPriceCents).toBe(2000)
  })

  it('ignores tampered storage', () => {
    localStorage.setItem('lootline.cart.v1', JSON.stringify([{ offerId: 7, quantity: 1, seenPriceCents: -5 }, { offerId: 'x' }]))
    window.dispatchEvent(new StorageEvent('storage', { key: 'lootline.cart.v1' }))
    cart.add(9)
    expect(stored()).toEqual([{ offerId: 9, quantity: 1 }])
  })
})
