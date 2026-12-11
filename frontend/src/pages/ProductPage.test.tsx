import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { fetchedUrls, mockApi, renderAt } from '../test/render'
import { ProductPage } from './ProductPage'

const offer = (id: number, seller: string, platform: string, price: number, stock: number, extra = {}) => ({
  id, seller: { name: seller, rating: 4.5 }, platform, region: 'europe',
  price_cents: price, original_price_cents: price, discount_percent: 0, stock, ...extra,
})

// Ordered the way the API returns them: in stock first, then cheapest.
const witcher = {
  id: 1, slug: 'the-witcher-3', name: 'The Witcher 3: Wild Hunt', description: 'Geralt hunts monsters.',
  cover_url: 'c.jpg', hero_url: 'h.jpg', genres: ['RPG'], release_date: '2015-05-19', rating: 93, rating_count: 2500,
  deals_available: true,
  offers: [
    offer(10, 'KeyKing', 'steam', 1000, 3, { original_price_cents: 2000, discount_percent: 50, deal: { label: 'Flash deal', ends_at: new Date(Date.now() + 3600_000).toISOString() } }),
    offer(11, 'PixelVault', 'xbox', 1500, 40),
    offer(12, 'GameHub', 'steam', 1800, 12),
    offer(13, 'NoKeys Ltd', 'steam', 900, 0),
  ],
}

const renderProduct = (slug: string) => renderAt(`/product/${slug}`, '/product/:slug', <ProductPage />)
const buyBox = () => screen.getByRole('region', { name: 'Best offer' })
const cartInStorage = () => JSON.parse(localStorage.getItem('lootline.cart.v1') ?? '[]')

afterEach(() => vi.unstubAllGlobals())

describe('ProductPage', () => {
  it('shows the game and the best in-stock offer in the buy box', async () => {
    const api = mockApi(() => [200, witcher])
    renderProduct('the-witcher-3')

    expect(await screen.findByRole('heading', { level: 1, name: 'The Witcher 3: Wild Hunt' })).toBeInTheDocument()
    expect(fetchedUrls(api)).toEqual(['/api/products/the-witcher-3'])
    // €9.00 is cheaper but out of stock, so the best offer is the €10.00 deal.
    expect(within(buyBox()).getByText('€10.00')).toBeInTheDocument()
    expect(within(buyBox()).getByText('-50%')).toBeInTheDocument()
    expect(within(buyBox()).getByText(/Flash deal · ends in/)).toBeInTheDocument()
    expect(within(buyBox()).getByText('Only 3 left at this price')).toBeInTheDocument()
  })

  it('lists every seller, marks the best price and disables sold-out offers', async () => {
    mockApi(() => [200, witcher])
    renderProduct('the-witcher-3')

    const offers = within(await screen.findByRole('list', { name: 'Offers' })).getAllByRole('listitem')
    expect(offers.map((o) => o.getAttribute('aria-label'))).toEqual([
      'KeyKing, €10.00', 'PixelVault, €15.00', 'GameHub, €18.00', 'NoKeys Ltd, €9.00',
    ])
    expect(within(offers[0]).getByText('Best price')).toBeInTheDocument()
    expect(within(offers[3]).getByRole('button', { name: 'Out of stock' })).toBeDisabled()
  })

  it('adds the chosen seller’s offer to the cart', async () => {
    mockApi(() => [200, witcher])
    renderProduct('the-witcher-3')

    const offers = within(await screen.findByRole('list', { name: 'Offers' })).getAllByRole('listitem')
    await userEvent.click(within(offers[1]).getByRole('button', { name: 'Add' }))
    await userEvent.click(within(buyBox()).getByRole('button', { name: 'Add to cart' }))

    expect(cartInStorage()).toEqual([
      { offerId: 11, quantity: 1, seenPriceCents: 1500 },
      { offerId: 10, quantity: 1, seenPriceCents: 1000 },
    ])
    expect(within(buyBox()).getByRole('button', { name: 'Added' })).toBeInTheDocument()
  })

  it('filters offers by platform and updates the best offer', async () => {
    mockApi(() => [200, witcher])
    renderProduct('the-witcher-3')
    await screen.findByRole('list', { name: 'Offers' })

    await userEvent.click(screen.getByRole('button', { name: 'Xbox' }))
    expect(within(screen.getByRole('list', { name: 'Offers' })).getAllByRole('listitem')).toHaveLength(1)
    expect(within(buyBox()).getByText('€15.00')).toBeInTheDocument()
  })

  it('starts on the platform the visitor filtered the store by', async () => {
    mockApi(() => [200, witcher])
    renderAt('/product/the-witcher-3?platform=xbox', '/product/:slug', <ProductPage />)

    expect(await screen.findByRole('button', { name: 'Xbox' })).toHaveAttribute('aria-pressed', 'true')
    expect(within(buyBox()).getByText('€15.00')).toBeInTheDocument()
  })

  it('shows "not found" for an unknown game', async () => {
    const api = mockApi(() => [404, { error: { code: 'not_found', message: 'product not found' } }])
    renderProduct('nope')

    expect(await screen.findByRole('heading', { name: 'Page not found' })).toBeInTheDocument()
    expect(api).toHaveBeenCalledTimes(1)
  })
})
