import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useCallback, useEffect, useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { CloseIcon, FilterIcon } from '../components/icons'
import { ProductCard } from '../components/product/ProductCard'
import { FilterDrawer } from '../components/store/FilterDrawer'
import { FilterPanel } from '../components/store/FilterPanel'
import { Pagination } from '../components/store/Pagination'
import { APP_NAME } from '../config'
import { apiFetch } from '../lib/api'
import { formatPrice, platformName, regionLabel } from '../lib/format'
import { SORTS, filtersToParams, parseFilters, type StoreFilters } from '../lib/storeParams'
import type { ProductListPage } from '../lib/types'

const PAGE_SIZE = 24 // divides evenly into rows of 2, 3, 4 and 6

export function StorePage() {
  const [params, setParams] = useSearchParams()
  const filters = parseFilters(params)
  const [drawerOpen, setDrawerOpen] = useState(false)
  const closeDrawer = useCallback(() => setDrawerOpen(false), [])

  const apiParams = filtersToParams(filters)
  apiParams.set('page_size', String(PAGE_SIZE))
  const apiQuery = apiParams.toString()

  const result = useQuery({
    queryKey: ['products', apiQuery],
    queryFn: () => apiFetch<ProductListPage>(`/products?${apiQuery}`),
    // Keep showing the old results while the new ones load, instead of
    // flashing a skeleton on every filter click.
    placeholderData: keepPreviousData,
  })

  // Any filter change goes back to page 1; the URL is the single source of truth.
  function update(patch: Partial<StoreFilters>) {
    setParams(filtersToParams({ ...filters, page: 1, ...patch }))
  }
  const hrefFor = (page: number) => `/store?${filtersToParams({ ...filters, page })}`

  const title = storeTitle(filters)
  useEffect(() => {
    document.title = `${title} | ${APP_NAME}`
  }, [title])
  useEffect(() => {
    // The braces matter: newer browsers return a promise from scrollTo, and
    // React would try to run whatever an effect returns as its clean-up.
    window.scrollTo({ top: 0 })
  }, [filters.page])

  const data = result.data
  const totalPages = data ? Math.max(1, Math.ceil(data.total / PAGE_SIZE)) : 1
  const chips = activeChips(filters, update)
  const filterCount = chips.filter((c) => c.key !== 'q').length

  return (
    <div className="container-page py-6 md:py-8">
      <div className="mb-6 flex flex-wrap items-end justify-between gap-x-6 gap-y-2">
        <div>
          <h1 className="text-[28px] leading-tight font-extrabold md:text-4xl">{title}</h1>
          <p className="mt-1 text-sm font-semibold text-muted" aria-live="polite">
            {data ? `${data.total.toLocaleString('en')} ${data.total === 1 ? 'game' : 'games'}` : ' '}
          </p>
        </div>
      </div>

      <div className="lg:grid lg:grid-cols-[260px_minmax(0,1fr)] lg:gap-8 xl:gap-10">
        <aside className="hidden lg:block" aria-label="Filters">
          <FilterPanel idPrefix="side" filters={filters} update={update} />
        </aside>

        <div>
          <div className="mb-4 flex items-center gap-2">
            <button type="button" onClick={() => setDrawerOpen(true)} className="btn-secondary h-11 flex-1 sm:flex-none lg:hidden">
              <FilterIcon />
              Filters{filterCount > 0 && ` (${filterCount})`}
            </button>
            <label className="flex flex-1 items-center gap-3 sm:flex-none lg:ml-auto">
              <span className="hidden text-sm font-semibold whitespace-nowrap text-muted sm:inline">Sort by</span>
              <select
                aria-label="Sort by"
                value={filters.sort}
                onChange={(e) => update({ sort: e.target.value })}
                className="h-11 w-full cursor-pointer bg-black/25 px-3 text-[15px] font-semibold text-white focus:bg-black/40 focus:outline-none sm:w-auto"
              >
                {filters.q && (
                  <option value="relevance" className="bg-brand-900">
                    Best match
                  </option>
                )}
                {SORTS.map((s) => (
                  <option key={s.value} value={s.value} className="bg-brand-900">
                    {s.label}
                  </option>
                ))}
              </select>
            </label>
          </div>

          {chips.length > 0 && (
            <ul className="mb-5 flex flex-wrap gap-2" aria-label="Active filters">
              {chips.map((c) => (
                <li key={c.key}>
                  <button type="button" onClick={c.remove} aria-label={`Remove filter: ${c.label}`} className="chip border-white/30 text-white">
                    {c.label}
                    <CloseIcon className="h-4 w-4" />
                  </button>
                </li>
              ))}
              {chips.length > 1 && (
                <li>
                  <Link to="/store" className="chip border-transparent underline underline-offset-4">
                    Clear all
                  </Link>
                </li>
              )}
            </ul>
          )}

          {result.isPending ? (
            <GridSkeleton />
          ) : result.isError ? (
            <Message title="We couldn’t load the games" body="Please try again in a moment.">
              <button type="button" className="btn-primary" onClick={() => result.refetch()}>
                Try again
              </button>
            </Message>
          ) : data!.items.length === 0 ? (
            <Message
              title={filters.q ? `No games found for “${filters.q}”` : 'No games match these filters'}
              body="Try a different spelling, or remove some filters."
            >
              <Link to="/store" className="btn-primary">
                Browse all games
              </Link>
            </Message>
          ) : (
            <>
              {!data!.deals_available && (
                <p className="mb-4 bg-black/25 px-4 py-3 text-sm text-muted-light">
                  Discounts are temporarily unavailable, so prices below are shown without deals.
                </p>
              )}
              <ul
                className={`grid grid-cols-2 gap-3 transition-opacity sm:grid-cols-3 sm:gap-4 md:grid-cols-4 lg:grid-cols-3 xl:grid-cols-4 2xl:grid-cols-6 ${
                  result.isPlaceholderData ? 'opacity-60' : ''
                }`}
                aria-busy={result.isFetching}
              >
                {data!.items.map((p) => (
                  <li key={p.id}>
                    <ProductCard product={p} platform={filters.platform || undefined} />
                  </li>
                ))}
              </ul>
              <Pagination page={filters.page} totalPages={totalPages} hrefFor={hrefFor} />
            </>
          )}
        </div>
      </div>

      <FilterDrawer
        open={drawerOpen}
        onClose={closeDrawer}
        footer={
          <button type="button" className="btn-primary w-full" onClick={closeDrawer}>
            {data ? `Show ${data.total.toLocaleString('en')} ${data.total === 1 ? 'game' : 'games'}` : 'Show results'}
          </button>
        }
      >
        <FilterPanel idPrefix="drawer" filters={filters} update={update} />
      </FilterDrawer>
    </div>
  )
}

function storeTitle(f: StoreFilters): string {
  if (f.q) return `Results for “${f.q}”`
  if (f.platform) return `${platformName(f.platform)} games`
  if (f.sort === 'best_selling') return 'Best sellers'
  if (f.maxPrice && !f.minPrice) return `Games under ${formatPrice(f.maxPrice)}`
  return 'All games'
}

function activeChips(f: StoreFilters, update: (p: Partial<StoreFilters>) => void) {
  const chips: { key: string; label: string; remove: () => void }[] = []
  if (f.q) chips.push({ key: 'q', label: `“${f.q}”`, remove: () => update({ q: '', sort: f.sort === 'relevance' ? '' : f.sort }) })
  if (f.platform) chips.push({ key: 'platform', label: platformName(f.platform), remove: () => update({ platform: '' }) })
  if (f.region) chips.push({ key: 'region', label: regionLabel(f.region), remove: () => update({ region: '' }) })
  if (f.minPrice || f.maxPrice) {
    const label =
      f.minPrice && f.maxPrice
        ? `${formatPrice(f.minPrice)} – ${formatPrice(f.maxPrice)}`
        : f.maxPrice
          ? `Under ${formatPrice(f.maxPrice)}`
          : `Over ${formatPrice(f.minPrice)}`
    chips.push({ key: 'price', label, remove: () => update({ minPrice: 0, maxPrice: 0 }) })
  }
  return chips
}

function Message({ title, body, children }: { title: string; body: string; children: React.ReactNode }) {
  return (
    <div className="flex flex-col items-center bg-black/20 px-6 py-16 text-center">
      <h2 className="text-2xl font-extrabold">{title}</h2>
      <p className="mt-2 mb-6 text-muted-light">{body}</p>
      {children}
    </div>
  )
}

function GridSkeleton() {
  return (
    <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 sm:gap-4 md:grid-cols-4 lg:grid-cols-3 xl:grid-cols-4 2xl:grid-cols-6" aria-busy="true" aria-label="Loading games">
      {Array.from({ length: 12 }, (_, i) => (
        <div key={i} className="aspect-[264/480] animate-pulse bg-brand-900" />
      ))}
    </div>
  )
}
