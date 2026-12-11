import type { ProductCardData } from '../../lib/types'
import { ProductCard } from '../product/ProductCard'
import { Rail, RailItem } from './Rail'

type Props = { title?: string; seeAllUrl?: string; items: ProductCardData[] }

// Used for both "best_sellers" and "product_rail" blocks: the backend
// already decided which products and in what order.
export function ProductRailBlock({ title, seeAllUrl, items }: Props) {
  return (
    <Rail title={title} seeAllUrl={seeAllUrl}>
      {items.map((p) => (
        <RailItem key={p.id}>
          <ProductCard product={p} />
        </RailItem>
      ))}
    </Rail>
  )
}
