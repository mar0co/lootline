import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { ME, order, orderItem } from '../test/fixtures'
import { mockApi, renderAt } from '../test/render'
import { OrderPage } from './OrderPage'
import { OrdersPage } from './OrdersPage'

const KEY = 'AAAAA-BBBBB-CCCCC'
const paid = order(7, { status: 'paid', paid_at: new Date().toISOString(), items: [orderItem(1, 1000, { keys: [KEY] })] })

describe('OrderPage', () => {
  it('hides keys until revealed, and copies them', async () => {
    const user = userEvent.setup() // provides a clipboard
    mockApi((url) => (url === '/api/auth/me' ? [200, ME] : [200, paid]))
    renderAt('/orders/7?new=1', '/orders/:id', <OrderPage />)

    expect(await screen.findByText('Payment successful.')).toBeInTheDocument()
    expect(screen.queryByText(KEY)).not.toBeInTheDocument()
    expect(screen.getByText('•••••-•••••-•••••')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Reveal key' }))
    expect(screen.getByText(KEY)).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Copy' }))
    expect(await navigator.clipboard.readText()).toBe(KEY)
    expect(screen.getByRole('button', { name: 'Copied' })).toBeInTheDocument()
  })

  it('links an unpaid order back to payment', async () => {
    mockApi((url) => (url === '/api/auth/me' ? [200, ME] : [200, order(7)]))
    renderAt('/orders/7', '/orders/:id', <OrderPage />)
    expect(await screen.findByRole('link', { name: 'Continue to payment' })).toHaveAttribute('href', '/checkout/7')
  })

  it("shows a not-found page for someone else's order", async () => {
    mockApi((url) => (url === '/api/auth/me' ? [200, ME] : [404, { error: { code: 'not_found', message: 'order not found' } }]))
    renderAt('/orders/9', '/orders/:id', <OrderPage />)
    expect(await screen.findByRole('heading', { name: 'Page not found' })).toBeInTheDocument()
  })
})

describe('OrdersPage', () => {
  it('lists orders with their status, linking pending ones to payment', async () => {
    const orders = [paid, order(8), order(9, { status: 'expired' })]
    mockApi((url) => (url === '/api/auth/me' ? [200, ME] : [200, { orders }]))
    renderAt('/orders', '/orders', <OrdersPage />)

    await screen.findByText('Order #7')
    const links = within(screen.getByRole('list')).getAllByRole('link')
    expect(links.map((l) => l.getAttribute('href'))).toEqual(['/orders/7', '/checkout/8', '/orders/9'])
    expect(links[0]).toHaveTextContent('Paid')
    expect(links[1]).toHaveTextContent('Awaiting payment')
    expect(links[2]).toHaveTextContent('Expired')
    expect(screen.getByText(`Signed in as ${ME.email}`)).toBeInTheDocument()
  })

  it('shows an empty state', async () => {
    mockApi((url) => (url === '/api/auth/me' ? [200, ME] : [200, { orders: [] }]))
    renderAt('/orders', '/orders', <OrdersPage />)
    expect(await screen.findByText('No orders yet')).toBeInTheDocument()
  })
})
