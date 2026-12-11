import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { mockApi } from '../test/render'
import { apiFetch } from '../lib/api'
import { Layout } from './layout/Layout'

afterEach(() => {
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

function BrokenPage(): never {
  throw new TypeError('reading .items of null')
}

describe('when a page crashes', () => {
  it('keeps the header, offers a way out, and other pages still work', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => {}) // React logs the crash
    mockApi(() => [200, null])
    render(
      <QueryClientProvider client={new QueryClient()}>
        <MemoryRouter initialEntries={['/broken']}>
          <Routes>
            <Route element={<Layout />}>
              <Route path="broken" element={<BrokenPage />} />
              <Route path="cart" element={<p>The cart page</p>} />
            </Route>
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>,
    )
    expect(screen.getByRole('alert')).toHaveTextContent('Something went wrong')
    expect(screen.getByRole('link', { name: 'Back to the homepage' })).toHaveAttribute('href', '/')

    fireEvent.click(screen.getAllByRole('link', { name: /cart/i })[0])
    expect(await screen.findByText('The cart page')).toBeInTheDocument()
    expect(screen.queryByText('Something went wrong')).not.toBeInTheDocument()
  })
})

describe('a broken reply from the server', () => {
  it('is an error the page can show, not missing data that crashes it', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => new Response('<!doctype html><title>oops</title>', { status: 200 })))
    await expect(apiFetch('/products')).rejects.toMatchObject({ status: 502, code: 'bad_response' })
  })

  it('but an empty 204 reply is fine', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => new Response(null, { status: 204 })))
    await expect(apiFetch('/auth/logout')).resolves.toBeNull()
  })
})
