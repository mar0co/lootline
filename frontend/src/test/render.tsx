import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render } from '@testing-library/react'
import type { ReactElement } from 'react'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router'
import { vi } from 'vitest'

/** Renders `element` at `url`, with a fresh query cache and a visible current URL. */
export function renderAt(url: string, path: string, element: ReactElement) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={client}>
      <MemoryRouter initialEntries={[url]}>
        <Routes>
          <Route path={path} element={element} />
          <Route path="*" element={null} />
        </Routes>
        <CurrentUrl />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

function CurrentUrl() {
  const l = useLocation()
  return <output data-testid="url">{l.pathname + l.search}</output>
}

/** Stubs fetch; `respond` gets the request URL (and init) and returns [status, body]. */
export function mockApi(respond: (url: string, init?: RequestInit) => [number, unknown]) {
  const fn = vi.fn(async (url: string, init?: RequestInit) => {
    const [status, body] = respond(url, init)
    if (status === 204) return new Response(null, { status })
    return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
  })
  vi.stubGlobal('fetch', fn)
  return fn
}

/** The URLs fetch was called with, in order. */
export const fetchedUrls = (fn: ReturnType<typeof mockApi>) => fn.mock.calls.map((c) => String(c[0]))

/** The parsed JSON bodies of POSTs to `path`, in order. */
export const postedBodies = (fn: ReturnType<typeof mockApi>, path: string) =>
  fn.mock.calls.filter((c) => String(c[0]) === `/api${path}` && c[1]?.method === 'POST').map((c) => JSON.parse(String(c[1]?.body ?? 'null')))
