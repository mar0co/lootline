import { formatCountdown, platformLabel, regionLabel } from '../../lib/format'
import type { DealCardData } from '../../lib/types'
import { useNow } from '../../lib/useNow'
import { ClockIcon } from '../icons'
import { GameCard } from '../product/GameCard'
import { Rail, RailItem } from './Rail'

export function DealsBlock({ title, items }: { title?: string; items: DealCardData[] }) {
  const now = useNow(1000)
  return (
    <Rail title={title}>
      {items.map((d) => {
        const left = new Date(d.ends_at).getTime() - now
        return (
          <RailItem key={d.offer_id}>
            <GameCard
              href={`/product/${d.slug}`}
              name={d.name}
              coverUrl={d.cover_url}
              badge={platformLabel(d.platform)}
              subline={regionLabel(d.region)}
              priceCents={d.price_cents}
              originalPriceCents={d.original_price_cents}
              discountPercent={d.discount_percent}
              footer={
                <span
                  className={`mt-2 inline-flex items-center gap-1 px-2 py-1 text-xs font-bold ${
                    left < 6 * 3600_000 ? 'bg-pink/15 text-pink' : 'bg-white/10 text-muted-light'
                  }`}
                >
                  <ClockIcon />
                  {left > 0 ? <>Ends in <time dateTime={d.ends_at}>{formatCountdown(left)}</time></> : 'Ended'}
                </span>
              }
            />
          </RailItem>
        )
      })}
    </Rail>
  )
}
