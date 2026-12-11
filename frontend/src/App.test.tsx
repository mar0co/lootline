import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, expect, it, vi } from 'vitest'
import { App } from './App'
import { ErrorBoundary } from './components/ErrorBoundary'
import { UNAUTHENTICATED } from './test/fixtures'
import { mockApi } from './test/render'

afterEach(() => {
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

// Moving between pages runs the old page's clean-up code, which testing each
// page on its own never does. (Leaving the store once crashed the whole site.)
it('can be browsed from page to page without crashing', async () => {
  const logged = vi.spyOn(console, 'error').mockImplementation(() => {})
  mockApi((url) => {
    if (url === '/api/auth/me') return UNAUTHENTICATED
    if (url.startsWith('/api/products')) return [200, { products: [], items: [], total: 0, page: 1, page_size: 24 }]
    if (url.startsWith('/api/homepage')) return [200, { blocks: [] }]
    return [404, { error: { code: 'not_found', message: 'not found' } }]
  })
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={['/']}>
        <ErrorBoundary>
          <App />
        </ErrorBoundary>
      </MemoryRouter>
    </QueryClientProvider>,
  )
  for (const path of ['/store', '/cart', '/', '/store', '/login', '/cart', '/store', '/register', '/']) {
    const link = screen.getAllByRole('link').find((a) => a.getAttribute('href')?.split('?')[0] === path)
    expect(link, `a link to ${path}`).toBeDefined()
    fireEvent.click(link!)
    await new Promise((r) => setTimeout(r, 20)) // let the clean-up code run
    expect(screen.queryByText('Something went wrong'), `after going to ${path}`).not.toBeInTheDocument()
  }
  expect(logged).not.toHaveBeenCalled()
})
