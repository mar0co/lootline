import { platformLabel } from '../../lib/format'
import type { ProductCardData } from '../../lib/types'
import { GameCard } from './GameCard'

// Most recognisable platform first on the badge: "Steam +2", not "Epic Games +3".
const PLATFORM_ORDER = ['steam', 'playstation', 'xbox', 'nintendo', 'epic', 'gog', 'ea-app', 'ubisoft']
const rank = (p: string) => {
  const i = PLATFORM_ORDER.indexOf(p)
  return i === -1 ? PLATFORM_ORDER.length : i // unknown platforms last
}

// `platform`: the store's platform filter, if any. The card's price is then the
// cheapest offer on that platform, so the badge must lead with it too, and the
// product page opens with that platform already selected.
export function ProductCard({ product, platform }: { product: ProductCardData; platform?: string }) {
  const order = (p: string) => (p === platform ? -1 : rank(p))
  const [first, ...rest] = [...product.platforms].sort((a, b) => order(a) - order(b))
  const badge = first ? platformLabel(first) + (rest.length ? ` +${rest.length}` : '') : 'Digital key'
  return (
    <GameCard
      href={`/product/${product.slug}${platform ? `?platform=${encodeURIComponent(platform)}` : ''}`}
      name={product.name}
      coverUrl={product.cover_url}
      badge={badge}
      subline={product.genres[0] ?? ''}
      priceCents={product.price_cents}
      originalPriceCents={product.original_price_cents}
      discountPercent={product.discount_percent}
      showFrom
    />
  )
}
