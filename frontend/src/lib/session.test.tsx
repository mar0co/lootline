import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { App } from '../App'
import { mockApi } from '../test/render'
import { ME_KEY } from './auth'

afterEach(() => vi.unstubAllGlobals())

/** A browser where Ana has just looked at her orders. */
function browserUsedByAna() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false, staleTime: 30_000 } } })
  client.setQueryData(['orders'], { orders: [{ id: 99 }] })
  client.setQueryData(['order', 99], { id: 99, items: [{ keys: ['ANAS-SECRET-KEY'] }] })
  return client
}

const open = (client: QueryClient, url: string) =>
  render(
    <QueryClientProvider client={client}>
      <MemoryRouter initialEntries={[url]}>
        <App />
      </MemoryRouter>
    </QueryClientProvider>,
  )

describe('a shared computer', () => {
  it('forgets the orders when someone logs out', async () => {
    mockApi((url) => (url === '/api/auth/logout' ? [204, null] : [200, { blocks: [], orders: [] }]))
    const client = browserUsedByAna()
    client.setQueryData(ME_KEY, { id: 1, email: 'ana@example.com' })
    open(client, '/cart')
    fireEvent.click((await screen.findAllByRole('button', { name: /log out/i }))[0])
    await waitFor(() => expect(client.getQueryData(['order', 99])).toBeUndefined())
    expect(client.getQueryData(['orders'])).toBeUndefined()
  })

  it("does not show Ana's orders to Bob when her session expired and Bob logs in", async () => {
    mockApi((url) => {
      if (url === '/api/auth/me') return [401, { error: { code: 'unauthorized', message: 'log in' } }]
      if (url === '/api/auth/login') return [200, { id: 2, email: 'bob@example.com' }]
      return [200, { orders: [] }]
    })
    const client = browserUsedByAna()
    open(client, '/login?next=/cart')
    fireEvent.change(await screen.findByLabelText('Email'), { target: { value: 'bob@example.com' } })
    fireEvent.change(screen.getByLabelText('Password'), { target: { value: 'long enough' } })
    fireEvent.click(screen.getAllByRole('button', { name: 'Log in' }).at(-1)!)
    await waitFor(() => expect(client.getQueryData(ME_KEY)).toMatchObject({ id: 2 }))
    expect(client.getQueryData(['order', 99])).toBeUndefined()
    expect(client.getQueryData(['orders'])).toBeUndefined()
  })
})
