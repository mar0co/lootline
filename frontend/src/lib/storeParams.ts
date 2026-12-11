// The store page keeps ALL its state in the URL (?q=&platform=&sort=&page=).
// That makes every result page shareable and bookmarkable, and the browser's
// back button undoes a filter change, exactly as users expect.

export type StoreFilters = {
  q: string
  platform: string
  region: string
  sort: string
  minPrice: number // cents, 0 = none
  maxPrice: number // cents, 0 = none
  page: number
}

export const PLATFORMS = ['steam', 'playstation', 'xbox', 'nintendo', 'epic', 'gog'] as const
export const REGIONS = ['global', 'europe', 'north-america', 'united-kingdom'] as const

export const SORTS: { value: string; label: string }[] = [
  { value: 'popular', label: 'Most popular' },
  { value: 'best_selling', label: 'Best selling' },
  { value: 'price_asc', label: 'Price: low to high' },
  { value: 'price_desc', label: 'Price: high to low' },
  { value: 'release_desc', label: 'Newest' },
  { value: 'rating_desc', label: 'Top rated' },
  { value: 'name_asc', label: 'Name A–Z' },
]

const toInt = (v: string | null) => {
  const n = Number(v)
  return Number.isInteger(n) && n > 0 ? n : 0
}

export function parseFilters(params: URLSearchParams): StoreFilters {
  const q = (params.get('q') ?? '').trim()
  return {
    q,
    platform: params.get('platform') ?? '',
    region: params.get('region') ?? '',
    sort: params.get('sort') ?? (q ? 'relevance' : 'popular'),
    minPrice: toInt(params.get('min_price')),
    maxPrice: toInt(params.get('max_price')),
    page: Math.max(1, toInt(params.get('page'))),
  }
}

/** Builds the URL query; default values are left out to keep URLs short. */
export function filtersToParams(f: StoreFilters): URLSearchParams {
  const p = new URLSearchParams()
  if (f.q) p.set('q', f.q)
  if (f.platform) p.set('platform', f.platform)
  if (f.region) p.set('region', f.region)
  const defaultSort = f.q ? 'relevance' : 'popular'
  if (f.sort && f.sort !== defaultSort) p.set('sort', f.sort)
  if (f.minPrice > 0) p.set('min_price', String(f.minPrice))
  if (f.maxPrice > 0) p.set('max_price', String(f.maxPrice))
  if (f.page > 1) p.set('page', String(f.page))
  return p
}

/** "12,50" or "12.5" (euros, as typed) -> 1250 cents; empty or invalid -> 0. */
export function eurosToCents(input: string): number {
  const n = Number(input.trim().replace(',', '.'))
  return Number.isFinite(n) && n > 0 ? Math.round(n * 100) : 0
}

/** Page numbers to show, with null for "…": 1 … 4 5 6 … 20 */
export function pageList(current: number, total: number): (number | null)[] {
  if (total <= 7) return Array.from({ length: total }, (_, i) => i + 1)
  const pages = new Set([1, total, current - 1, current, current + 1].filter((p) => p >= 1 && p <= total))
  const sorted = [...pages].sort((a, b) => a - b)
  const out: (number | null)[] = []
  sorted.forEach((p, i) => {
    if (i > 0 && p - sorted[i - 1] > 1) out.push(null)
    out.push(p)
  })
  return out
}
