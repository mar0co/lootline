import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { HomePage } from './HomePage'

const product = (id: number, name: string, price: number) => ({
  id, slug: `game-${id}`, name, cover_url: '', genres: ['RPG'], rating: 90,
  platforms: ['epic', 'xbox', 'steam'], price_cents: price, original_price_cents: price, discount_percent: 0,
})

const homepage = {
  degraded: false,
  blocks: [
    { type: 'banner_carousel', items: [
      { id: 1, title: 'Elden Ring', subtitle: 'RPG', image_url: 'a.jpg', link_url: '/product/elden-ring', cta_label: 'Shop now' },
      { id: 2, title: 'Hades II', subtitle: 'Roguelike', image_url: 'b.jpg', link_url: '/product/hades-2', cta_label: 'Buy' },
    ] },
    { type: 'deals', title: 'Deals ending soon', items: [{
      offer_id: 7, slug: 'the-witcher-3', name: 'The Witcher 3', cover_url: '', platform: 'playstation', region: 'europe',
      price_cents: 1000, original_price_cents: 2000, discount_percent: 50, label: 'Flash deal',
      ends_at: new Date(Date.now() + 2 * 3600_000).toISOString(),
    }] },
    { type: 'some_future_block', title: 'Should not render', items: [] },
    { type: 'best_sellers', title: 'Best sellers', see_all_url: '/store?sort=best_selling', items: [product(1, 'Portal 2', 499)] },
  ],
}

function mockFetch(status: number, body: unknown) {
  vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })))
}

function renderHome() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  render(
    <QueryClientProvider client={client}>
      <MemoryRouter>
        <HomePage />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

afterEach(() => vi.unstubAllGlobals())

describe('HomePage', () => {
  it('renders the blocks the API sends, in that order, skipping unknown types', async () => {
    mockFetch(200, homepage)
    renderHome()

    const headings = await screen.findAllByRole('heading', { level: 2 })
    expect(headings.map((h) => h.textContent)).toEqual(['Elden Ring', 'Deals ending soon', 'Best sellers'])
    expect(screen.queryByText('Should not render')).not.toBeInTheDocument()
    expect(fetch).toHaveBeenCalledWith('/api/homepage', expect.anything())
  })

  it('shows deal prices, the discount and a countdown', async () => {
    mockFetch(200, homepage)
    renderHome()

    const deals = await screen.findByRole('region', { name: 'Deals ending soon' })
    expect(within(deals).getByText('€10.00')).toBeInTheDocument()
    expect(within(deals).getByText('€20.00')).toBeInTheDocument()
    expect(within(deals).getByText('-50%')).toBeInTheDocument()
    expect(within(deals).getByText('PSN')).toBeInTheDocument()
    expect(within(deals).getByText(/^0[12]:\d\d:\d\d$/)).toBeInTheDocument()
  })

  it('links product cards and "See all" to the right pages', async () => {
    mockFetch(200, homepage)
    renderHome()

    const rail = await screen.findByRole('region', { name: 'Best sellers' })
    expect(within(rail).getByRole('link', { name: 'See all' })).toHaveAttribute('href', '/store?sort=best_selling')
    expect(within(rail).getByRole('link', { name: /Portal 2/ })).toHaveAttribute('href', '/product/game-1')
    expect(within(rail).getByText('Steam +2')).toBeInTheDocument()
  })

  it('lets the user move through banners', async () => {
    mockFetch(200, homepage)
    renderHome()

    await screen.findByRole('heading', { name: 'Elden Ring' })
    await userEvent.click(screen.getByRole('button', { name: /Show banner 2/ }))
    expect(screen.getByRole('heading', { name: 'Hades II' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Buy' })).toHaveAttribute('href', '/product/hades-2')
  })

  it('shows a friendly error with a retry button when the API fails', async () => {
    mockFetch(500, { error: { code: 'internal', message: 'boom' } })
    renderHome()

    expect(await screen.findByText(/couldn’t load the store/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Try again' })).toBeInTheDocument()
  })
})
