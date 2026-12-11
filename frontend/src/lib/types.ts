// Shapes of the JSON the API returns (see backend/internal/api).

export type ProductCardData = {
  id: number
  slug: string
  name: string
  cover_url: string
  genres: string[]
  release_date?: string
  rating: number | null
  platforms: string[]
  price_cents: number
  original_price_cents: number
  discount_percent: number
}

export type DealCardData = {
  offer_id: number
  slug: string
  name: string
  cover_url: string
  platform: string
  region: string
  price_cents: number
  original_price_cents: number
  discount_percent: number
  label: string
  ends_at: string
}

export type BannerData = {
  id: number
  title: string
  subtitle: string
  image_url: string
  link_url: string
  cta_label: string
  product?: ProductCardData // live price for banners that link to a game
}

export type ProductListPage = {
  items: ProductCardData[]
  total: number
  page: number
  page_size: number
  deals_available: boolean
}

export type OfferData = {
  id: number
  seller: { name: string; rating: number }
  platform: string
  region: string
  price_cents: number
  original_price_cents: number
  discount_percent: number
  deal?: { label: string; ends_at: string }
  stock: number
}

export type ProductDetail = {
  id: number
  slug: string
  name: string
  description: string
  cover_url: string
  hero_url: string
  genres: string[]
  release_date?: string
  rating: number | null
  rating_count: number
  offers: OfferData[] // in-stock first, then cheapest first
  deals_available: boolean
}

export type HomepageBlock =
  | { type: 'banner_carousel'; title?: string; items: BannerData[] }
  | { type: 'deals'; title?: string; items: DealCardData[] }
  | { type: 'best_sellers' | 'product_rail'; title?: string; see_all_url?: string; items: ProductCardData[] }

export type Homepage = {
  blocks: HomepageBlock[]
  degraded: boolean
}

export type User = { id: number; email: string }

export type QuoteLineStatus = 'ok' | 'insufficient_stock' | 'sold_out' | 'unavailable'

/** One cart line priced by the server right now. */
export type QuoteLine = {
  offer_id: number
  status: QuoteLineStatus
  quantity: number
  available: number
  product_slug: string
  product_name: string
  cover_url: string
  seller_name: string
  platform: string
  region: string
  unit_price_cents: number
  original_price_cents: number
  discount_percent: number
  deal_label?: string
  deal_ends_at?: string
}

export type Quote = {
  lines: QuoteLine[]
  total_cents: number
  deals_available: boolean
  purchasable: boolean
}

export type OrderStatus = 'pending' | 'paid' | 'expired'

export type OrderItem = {
  id: number
  offer_id: number
  product_slug: string
  product_name: string
  cover_url: string
  seller_name: string
  platform: string
  region: string
  quantity: number
  unit_price_cents: number
  original_price_cents: number
  discount_percent: number
  deal_label?: string
  keys?: string[] // only on paid orders, only on the order's own page
}

export type Order = {
  id: number
  status: OrderStatus
  total_cents: number
  created_at: string
  expires_at: string
  paid_at?: string
  items: OrderItem[]
}
