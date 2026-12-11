import type { ReactNode } from 'react'
import { Link } from 'react-router'
import { formatPrice } from '../../lib/format'

type GameCardProps = {
  href: string
  name: string
  coverUrl: string
  badge: string // platform, shown on the cover (e.g. "Steam")
  subline: string // shown in teal under the name (e.g. region)
  priceCents: number
  originalPriceCents: number
  discountPercent: number
  showFrom?: boolean // "From €X" when the price is the cheapest of several offers
  footer?: ReactNode
}

// The game tile used everywhere (rails, deals, store grid), modelled on
// Eneba's: portrait cover, platform badge, name, teal region line, big price.
export function GameCard(props: GameCardProps) {
  const discounted = props.discountPercent > 0 && props.originalPriceCents > props.priceCents
  return (
    <Link
      to={props.href}
      className="group flex h-full w-full flex-col bg-brand-900 transition-colors hover:bg-brand-800"
    >
      <div className="relative aspect-[264/374] overflow-hidden bg-brand-950">
        {props.coverUrl && (
          <img
            src={props.coverUrl}
            alt=""
            loading="lazy"
            width={264}
            height={374}
            className="h-full w-full object-cover transition-transform duration-300 group-hover:scale-105"
          />
        )}
        {discounted && (
          <span className="absolute top-2 left-2 bg-green px-1.5 py-0.5 text-xs font-extrabold text-black">
            -{props.discountPercent}%
          </span>
        )}
        <span className="absolute bottom-2 left-2 bg-black/70 px-2 py-1 text-[11px] font-bold">{props.badge}</span>
      </div>

      <div className="flex flex-1 flex-col gap-1 p-3">
        <h3 className="line-clamp-2 min-h-[2.5em] text-sm leading-tight font-semibold">{props.name}</h3>
        {props.subline && <span className="text-xs font-bold text-teal uppercase">{props.subline}</span>}
        <div className="mt-auto pt-2">
          {props.showFrom && <span className="block text-xs text-muted">From</span>}
          <div className="flex flex-wrap items-baseline gap-x-2">
            <span className="text-[22px] font-extrabold">{formatPrice(props.priceCents)}</span>
            {discounted && <s className="text-xs text-muted">{formatPrice(props.originalPriceCents)}</s>}
          </div>
          {props.footer}
        </div>
      </div>
    </Link>
  )
}
