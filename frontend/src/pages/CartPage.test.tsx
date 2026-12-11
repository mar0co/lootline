import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it } from 'vitest'
import { cart } from '../lib/cart'
import type { Quote } from '../lib/types'
import { ME, UNAUTHENTICATED, order, quote, quoteLine } from '../test/fixtures'
import { mockApi, postedBodies, renderAt } from '../test/render'
import { CartPage } from './CartPage'

const renderCart = () => renderAt('/cart', '/cart', <CartPage />)
const stored = () => JSON.parse(localStorage.getItem('lootline.cart.v1') ?? '[]')
const checkoutButton = () => within(screen.getByRole('complementary', { name: 'Order summary' })).getByRole('button')

/** A fake API: a logged-in (or not) user, a quote, and order creation. */
function api(opts: { loggedIn?: boolean; quote: () => Quote; createOrder?: () => [number, unknown] }) {
  return mockApi((url, init) => {
    if (url === '/api/auth/me') return opts.loggedIn === false ? UNAUTHENTICATED : [200, ME]
    if (url === '/api/cart/quote') return [200, opts.quote()]
    if (url === '/api/orders' && init?.method === 'POST') return opts.createOrder?.() ?? [201, order(7)]
    return [404, {}]
  })
}

beforeEach(() => cart.clear())

describe('CartPage', () => {
  it('shows an empty state', () => {
    api({ quote: () => quote() })
    renderCart()
    expect(screen.getByRole('heading', { name: 'Your cart is empty' })).toBeInTheDocument()
  })

  it('shows lines and the total as quoted by the server, and sends guests to log in', async () => {
    cart.add(1, 1, 1000)
    cart.add(2, 2, 500)
    const fetch = api({ loggedIn: false, quote: () => quote(quoteLine(1, 1000, { original_price_cents: 2000, discount_percent: 50, deal_label: 'Flash deal' }), quoteLine(2, 500, { quantity: 2 })) })
    renderCart()

    await waitFor(() => expect(screen.getByTestId('cart-total')).toHaveTextContent('€20.00'))
    expect(screen.getByText('Deal savings').nextSibling).toHaveTextContent('€10.00')
    expect(postedBodies(fetch, '/cart/quote')[0]).toEqual({ items: [{ offer_id: 1, quantity: 1 }, { offer_id: 2, quantity: 2 }] })

    await userEvent.click(checkoutButton())
    expect(screen.getByTestId('url')).toHaveTextContent('/login?next=/cart')
  })

  it('places an order with the prices on screen and goes to payment', async () => {
    cart.add(1, 1, 1000)
    const fetch = api({ quote: () => quote(quoteLine(1, 1000)) })
    renderCart()

    await waitFor(() => expect(checkoutButton()).toHaveTextContent('Go to payment'))
    await userEvent.click(checkoutButton())

    await waitFor(() => expect(screen.getByTestId('url')).toHaveTextContent('/checkout/7'))
    const [body] = postedBodies(fetch, '/orders')
    expect(body.items).toEqual([{ offer_id: 1, quantity: 1, unit_price_cents: 1000 }])
    expect(body.idempotency_key).toMatch(/^[0-9a-f]{32}$/)
  })

  it('makes the buyer accept a price that changed since they added the item', async () => {
    cart.add(1, 1, 1000) // seen at €10 on the product page; the deal has since ended
    const fetch = api({ quote: () => quote(quoteLine(1, 2000)) })
    renderCart()

    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('Game 1: price changed from €10.00 to €20.00')
    expect(checkoutButton()).toHaveTextContent('Accept new prices')

    await userEvent.click(checkoutButton()) // accepting does not buy anything yet
    expect(postedBodies(fetch, '/orders')).toHaveLength(0)
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(stored()[0].seenPriceCents).toBe(2000)
    expect(checkoutButton()).toHaveTextContent('Go to payment')
  })

  it('handles a deal ending between the quote and the order (409 price_changed)', async () => {
    cart.add(1, 1, 1000)
    let attempt = 0
    const fetch = api({
      quote: () => quote(quoteLine(1, 1000)),
      createOrder: () =>
        ++attempt === 1
          ? [409, { error: { code: 'price_changed', message: 'Prices have changed.' }, quote: quote(quoteLine(1, 2000)) }]
          : [201, order(8)],
    })
    renderCart()

    await waitFor(() => expect(checkoutButton()).toHaveTextContent('Go to payment'))
    await userEvent.click(checkoutButton())

    expect(await screen.findByRole('alert')).toHaveTextContent('price changed from €10.00 to €20.00')
    expect(screen.getByTestId('cart-total')).toHaveTextContent('€20.00')
    expect(screen.getByTestId('url')).toHaveTextContent('/cart')

    await userEvent.click(checkoutButton()) // accept
    await userEvent.click(checkoutButton()) // pay the new price
    await waitFor(() => expect(screen.getByTestId('url')).toHaveTextContent('/checkout/8'))

    const bodies = postedBodies(fetch, '/orders')
    expect(bodies.map((b) => b.items[0].unit_price_cents)).toEqual([1000, 2000])
    expect(bodies[0].idempotency_key).not.toBe(bodies[1].idempotency_key)
  })

  it('blocks checkout while an item is sold out or short on stock', async () => {
    cart.add(1, 1, 1000)
    cart.add(2, 3, 500)
    api({ quote: () => quote(quoteLine(1, 1000, { status: 'sold_out', available: 0 }), quoteLine(2, 500, { quantity: 3, available: 1, status: 'insufficient_stock' })) })
    renderCart()

    expect(await screen.findByText('Sold out. Remove it to continue.')).toBeInTheDocument()
    expect(screen.getByText('Only 1 left. Lower the quantity to continue.')).toBeInTheDocument()
    expect(checkoutButton()).toBeDisabled()
  })

  it('shows a sold-out race at checkout on the line itself', async () => {
    cart.add(1, 1, 1000)
    api({
      quote: () => quote(quoteLine(1, 1000)),
      createOrder: () => [409, { error: { code: 'out_of_stock', message: 'Some items sold out while you were checking out.' }, quote: quote(quoteLine(1, 1000, { status: 'sold_out', available: 0 })) }],
    })
    renderCart()

    await waitFor(() => expect(checkoutButton()).toHaveTextContent('Go to payment'))
    await userEvent.click(checkoutButton())
    expect(await screen.findByRole('alert')).toHaveTextContent('Some items sold out while you were checking out.')
    expect(screen.getByText('Sold out. Remove it to continue.')).toBeInTheDocument()
    expect(checkoutButton()).toBeDisabled()
  })

  it('changes quantities and removes lines', async () => {
    cart.add(1, 1, 1000)
    const fetch = api({ quote: () => quote(quoteLine(1, 1000)) })
    renderCart()

    await userEvent.click(await screen.findByRole('button', { name: 'Increase quantity of Game 1' }))
    expect(stored()[0].quantity).toBe(2)
    await waitFor(() => expect(postedBodies(fetch, '/cart/quote').at(-1)).toEqual({ items: [{ offer_id: 1, quantity: 2 }] }))

    await userEvent.click(screen.getByRole('button', { name: 'Remove Game 1 from cart' }))
    expect(stored()).toEqual([])
    expect(screen.getByRole('heading', { name: 'Your cart is empty' })).toBeInTheDocument()
  })
})
