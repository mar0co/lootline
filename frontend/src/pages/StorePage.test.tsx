import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { fetchedUrls, mockApi, renderAt } from '../test/render'
import { StorePage } from './StorePage'

const game = (id: number, name: string) => ({
  id, slug: `game-${id}`, name, cover_url: '', genres: ['Shooter'], rating: 80,
  platforms: ['steam'], price_cents: 999, original_price_cents: 999, discount_percent: 0,
})

function page(items: ReturnType<typeof game>[], total = items.length) {
  return { items, total, page: 1, page_size: 24, deals_available: true }
}

const renderStore = (url: string) => renderAt(url, '/store', <StorePage />)
const currentUrl = () => screen.getByTestId('url').textContent

afterEach(() => vi.unstubAllGlobals())

describe('StorePage', () => {
  it('asks the API for exactly what the URL says and shows the results', async () => {
    const api = mockApi(() => [200, page([game(1, 'Portal 2'), game(2, 'Half-Life 2')])])
    renderStore('/store?platform=steam&sort=price_asc')

    expect(await screen.findByRole('link', { name: /Portal 2/ })).toHaveAttribute('href', '/product/game-1?platform=steam')
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('Steam games')
    expect(screen.getByText('2 games')).toBeInTheDocument()
    expect(fetchedUrls(api)).toEqual(['/api/products?platform=steam&sort=price_asc&page_size=24'])
  })

  it('leads each card with the filtered platform and passes it to the product page', async () => {
    mockApi(() => [200, page([{ ...game(1, 'Portal 2'), platforms: ['steam', 'xbox', 'playstation'] }])])
    renderStore('/store?platform=xbox')

    const card = await screen.findByRole('link', { name: /Portal 2/ })
    expect(card).toHaveAttribute('href', '/product/game-1?platform=xbox')
    expect(within(card).getByText('Xbox Live +2')).toBeInTheDocument()
  })

  it('puts a filter change in the URL, resets to page 1 and refetches', async () => {
    const api = mockApi(() => [200, page([game(1, 'Portal 2')], 100)])
    renderStore('/store?platform=steam&page=3')
    await screen.findByRole('link', { name: /Portal 2/ })

    await userEvent.click(screen.getByRole('radio', { name: 'Xbox' }))
    expect(currentUrl()).toBe('/store?platform=xbox')
    await waitFor(() => expect(fetchedUrls(api)).toContain('/api/products?platform=xbox&page_size=24'))
  })

  it('applies a price range typed in euros as cents', async () => {
    mockApi(() => [200, page([game(1, 'Portal 2')])])
    renderStore('/store')
    await screen.findByRole('link', { name: /Portal 2/ })

    await userEvent.type(screen.getByLabelText('Min €'), '20')
    await userEvent.type(screen.getByLabelText('Max €'), '5,50')
    await userEvent.click(screen.getByRole('button', { name: 'Apply' }))
    // Typed the wrong way round, so the range is swapped.
    expect(currentUrl()).toBe('/store?min_price=550&max_price=2000')
  })

  it('shows removable chips for active filters', async () => {
    mockApi(() => [200, page([game(1, 'Portal 2')])])
    renderStore('/store?q=portal&region=europe')
    await screen.findByRole('link', { name: /Portal 2/ })

    const chips = screen.getByRole('list', { name: 'Active filters' })
    await userEvent.click(within(chips).getByRole('button', { name: 'Remove filter: Europe' }))
    expect(currentUrl()).toBe('/store?q=portal')
  })

  it('links to other pages, keeping the filters', async () => {
    mockApi(() => [200, page([game(1, 'Portal 2')], 100)])
    renderStore('/store?platform=steam')
    await screen.findByRole('link', { name: /Portal 2/ })

    const nav = screen.getByRole('navigation', { name: 'Pagination' })
    expect(within(nav).getByRole('link', { name: 'Page 1' })).toHaveAttribute('aria-current', 'page')
    expect(within(nav).getByRole('link', { name: 'Page 5' })).toHaveAttribute('href', '/store?platform=steam&page=5')
    expect(within(nav).getByRole('link', { name: 'Next page' })).toHaveAttribute('href', '/store?platform=steam&page=2')
  })

  it('says so when nothing matches a search', async () => {
    mockApi(() => [200, page([])])
    renderStore('/store?q=zzzz')
    expect(await screen.findByRole('heading', { name: 'No games found for “zzzz”' })).toBeInTheDocument()
  })

  it('opens the filter drawer on small screens and closes it with Escape', async () => {
    mockApi(() => [200, page([game(1, 'Portal 2')])])
    renderStore('/store')
    await screen.findByRole('link', { name: /Portal 2/ })

    await userEvent.click(screen.getByRole('button', { name: /^Filters/ }))
    const drawer = screen.getByRole('dialog', { name: 'Filters' })
    expect(within(drawer).getByRole('button', { name: 'Show 1 game' })).toBeInTheDocument()
    await userEvent.keyboard('{Escape}')
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })
})
