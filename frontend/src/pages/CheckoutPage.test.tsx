import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it } from 'vitest'
import { cart } from '../lib/cart'
import type { Order } from '../lib/types'
import { ME, UNAUTHENTICATED, order, orderItem } from '../test/fixtures'
import { mockApi, postedBodies, renderAt } from '../test/render'
import { CheckoutPage } from './CheckoutPage'

const renderCheckout = () => renderAt('/checkout/7', '/checkout/:id', <CheckoutPage />)

function api(current: () => Order, pay?: () => [number, unknown], loggedIn = true) {
  return mockApi((url) => {
    if (url === '/api/auth/me') return loggedIn ? [200, ME] : UNAUTHENTICATED
    if (url === '/api/orders/7') return [200, current()]
    if (url === '/api/orders/7/pay') return pay?.() ?? [500, {}]
    return [404, {}]
  })
}

beforeEach(() => cart.clear())

describe('CheckoutPage', () => {
  it('shows the locked total and how long the keys are reserved', async () => {
    api(() => order(7))
    renderCheckout()
    expect(await screen.findByRole('button', { name: 'Pay €10.00' })).toBeInTheDocument()
    expect(screen.getByRole('timer')).toHaveTextContent(/Your keys are reserved for 00:1[45]:\d\d/)
    expect(screen.getByText(/no card details are asked for/)).toBeInTheDocument()
  })

  it('keeps the order payable after a declined payment', async () => {
    const fetch = api(() => order(7), () => [402, { error: { code: 'payment_declined', message: 'Your payment was declined and you have not been charged.' } }])
    renderCheckout()

    await userEvent.click(await screen.findByRole('radio', { name: /Demo card \(declined\)/ }))
    await userEvent.click(screen.getByRole('button', { name: 'Pay €10.00' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('Your payment was declined and you have not been charged.')
    expect(postedBodies(fetch, '/orders/7/pay')).toEqual([{ simulate: 'decline' }])
    expect(screen.getByTestId('url')).toHaveTextContent('/checkout/7')
    expect(screen.getByRole('button', { name: 'Pay €10.00' })).toBeEnabled()
  })

  it('reports a provider outage without leaving the page', async () => {
    api(() => order(7), () => [502, { error: { code: 'payment_error', message: "We couldn't reach the payment provider." } }])
    renderCheckout()
    await userEvent.click(await screen.findByRole('radio', { name: /Payment provider outage/ }))
    await userEvent.click(screen.getByRole('button', { name: 'Pay €10.00' }))
    // 5xx messages from the server are replaced by a generic one
    expect(await screen.findByRole('alert')).toHaveTextContent('Something went wrong on our side')
  })

  it('on success removes the bought items from the cart and shows the order', async () => {
    cart.add(1, 1, 1000)
    cart.add(2, 1, 500)
    const paid = order(7, { status: 'paid', paid_at: new Date().toISOString(), items: [orderItem(1, 1000, { keys: ['AAAAA-BBBBB-CCCCC'] })] })
    api(() => order(7), () => [200, paid])
    renderCheckout()

    await userEvent.click(await screen.findByRole('button', { name: 'Pay €10.00' }))
    await waitFor(() => expect(screen.getByTestId('url')).toHaveTextContent('/orders/7?new=1'))
    expect(JSON.parse(localStorage.getItem('lootline.cart.v1') ?? '[]').map((l: { offerId: number }) => l.offerId)).toEqual([2])
  })

  it('explains an expired reservation', async () => {
    api(() => order(7, { expires_at: new Date(Date.now() - 1000).toISOString() }))
    renderCheckout()
    expect(await screen.findByRole('heading', { name: 'This order expired' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Pay/ })).not.toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Back to cart' })).toHaveAttribute('href', '/cart')
  })

  it('switches to the expired view when the server says 410', async () => {
    let expired = false
    api(
      () => (expired ? order(7, { status: 'expired' }) : order(7)),
      () => {
        expired = true
        return [410, { error: { code: 'order_expired', message: 'This order expired before it was paid.' } }]
      },
    )
    renderCheckout()
    await userEvent.click(await screen.findByRole('button', { name: 'Pay €10.00' }))
    expect(await screen.findByRole('heading', { name: 'This order expired' })).toBeInTheDocument()
  })

  it('sends logged-out visitors to log in and back', async () => {
    api(() => order(7), undefined, false)
    renderCheckout()
    await waitFor(() => expect(screen.getByTestId('url')).toHaveTextContent('/login?next=%2Fcheckout%2F7'))
  })
})
