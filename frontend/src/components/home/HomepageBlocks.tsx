import type { HomepageBlock } from '../../lib/types'
import { BannerCarousel } from './BannerCarousel'
import { DealsBlock } from './DealsBlock'
import { ProductRailBlock } from './ProductRailBlock'

// The only homepage knowledge in the frontend: which component draws which
// block type. What blocks exist, their order, titles and content all come
// from the API. A type we don't know yet is skipped, not an error.
export function HomepageBlockView({ block }: { block: HomepageBlock }) {
  switch (block.type) {
    case 'banner_carousel':
      return <BannerCarousel items={block.items} />
    case 'deals':
      return <DealsBlock title={block.title} items={block.items} />
    case 'best_sellers':
    case 'product_rail':
      return <ProductRailBlock title={block.title} seeAllUrl={block.see_all_url} items={block.items} />
    default:
      return null
  }
}
