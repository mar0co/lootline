import { useRef, useState, type ReactNode } from 'react'
import { Link } from 'react-router'
import { formatPrice } from '../../lib/format'
import type { BannerData, ProductCardData } from '../../lib/types'
import { ChevronLeftIcon, ChevronRightIcon } from '../icons'

// The homepage hero. Big artwork with a slow zoom, the game's cover and live
// price, and (on desktop) a column of the other featured games to jump to.
//
// Autoplay is driven by the yellow progress bar itself: when its CSS
// animation ends we move to the next banner. So hovering (which pauses the
// animation) pauses the carousel at exactly the same point, and users who
// asked their OS for reduced motion get no animation and therefore no autoplay.
export function BannerCarousel({ items }: { items: BannerData[] }) {
  const [index, setIndex] = useState(0)
  const [paused, setPaused] = useState(false)
  const touchStartX = useRef<number | null>(null)
  const count = items.length
  const go = (i: number) => setIndex(((i % count) + count) % count)
  const current = items[index]
  const product = current.product

  function onTouchEnd(x: number) {
    if (touchStartX.current === null) return
    const dx = x - touchStartX.current
    touchStartX.current = null
    if (Math.abs(dx) > 50) go(index + (dx < 0 ? 1 : -1)) // swipe left = next
  }

  return (
    <section
      aria-roledescription="carousel"
      aria-label="Featured games"
      className="grid gap-3 lg:grid-cols-[minmax(0,1fr)_300px] xl:grid-cols-[minmax(0,1fr)_340px]"
      onMouseEnter={() => setPaused(true)}
      onMouseLeave={() => setPaused(false)}
      onFocus={() => setPaused(true)}
      onBlur={() => setPaused(false)}
    >
      <div
        className="relative h-[440px] overflow-hidden bg-brand-950 sm:h-[420px] lg:h-[480px]"
        onTouchStart={(e) => (touchStartX.current = e.touches[0].clientX)}
        onTouchEnd={(e) => onTouchEnd(e.changedTouches[0].clientX)}
      >
        {items.map((b, i) => (
          <img
            key={b.id}
            src={b.image_url}
            alt=""
            loading={i === 0 ? 'eager' : 'lazy'}
            style={{ transition: 'opacity 700ms ease, transform 7000ms ease-out' }}
            className={`absolute inset-0 h-full w-full object-cover motion-reduce:transform-none ${
              i === index ? 'scale-[1.08] opacity-100' : 'scale-100 opacity-0'
            }`}
          />
        ))}
        <div className="absolute inset-0 bg-linear-to-t from-brand-950 via-brand-950/45 to-transparent" />
        <div className="absolute inset-0 hidden bg-linear-to-r from-brand-950/90 via-brand-950/35 to-transparent md:block" />
        <div className="pointer-events-none absolute -bottom-32 -left-24 h-80 w-80 rounded-full bg-brand-500/40 blur-3xl" />

        {product?.cover_url && (
          <img
            key={`cover-${current.id}`}
            src={product.cover_url}
            alt=""
            className="absolute right-6 bottom-6 hidden aspect-[264/374] w-[150px] object-cover shadow-2xl shadow-black/60 ring-1 ring-white/15 motion-safe:animate-fade-up md:block lg:right-8 lg:bottom-8 lg:w-[180px] xl:w-[200px]"
          />
        )}

        <div
          key={current.id}
          aria-live="polite"
          className="relative flex h-full max-w-2xl flex-col justify-end gap-3 p-5 pb-6 motion-safe:animate-fade-up sm:p-8 md:pr-[200px] lg:p-10 lg:pr-[240px]"
        >
          <div className="flex flex-wrap gap-2 text-xs font-extrabold uppercase">
            <span className="bg-teal px-2 py-1 text-black">Featured</span>
            {product?.genres[0] && <span className="bg-white/15 px-2 py-1">{product.genres[0]}</span>}
          </div>
          <h2 className="text-3xl leading-[1.05] font-extrabold text-balance sm:text-4xl lg:text-5xl xl:text-6xl">{current.title}</h2>
          {current.subtitle && <p className="max-w-lg text-sm font-semibold text-muted-light sm:text-base">{current.subtitle}</p>}
          <div className="mt-2 flex flex-wrap items-center gap-x-6 gap-y-3">
            {product && <BannerPrice product={product} />}
            <BannerLink href={current.link_url} className="btn-primary h-12 px-7 text-base">
              {current.cta_label}
            </BannerLink>
          </div>
        </div>

        {count > 1 && (
          <div className="absolute top-4 right-4 hidden gap-2 md:flex">
            <button type="button" aria-label="Previous banner" onClick={() => go(index - 1)} className="grid h-11 w-11 place-items-center bg-black/40 transition-colors hover:bg-black/70">
              <ChevronLeftIcon />
            </button>
            <button type="button" aria-label="Next banner" onClick={() => go(index + 1)} className="grid h-11 w-11 place-items-center bg-black/40 transition-colors hover:bg-black/70">
              <ChevronRightIcon />
            </button>
          </div>
        )}
      </div>

      {count > 1 && (
        // Phones: a row of thin progress bars. Desktop: a column of thumbnails.
        // Same buttons, styled per breakpoint, so there is one set to tab through.
        <div role="group" aria-label="Featured games list" className="flex gap-2 lg:flex-col">
          {items.map((b, i) => (
            <button
              key={b.id}
              type="button"
              aria-label={`Show banner ${i + 1}: ${b.title}`}
              aria-current={i === index}
              onClick={() => go(i)}
              className={`relative h-8 flex-1 transition-colors lg:flex lg:h-auto lg:items-center lg:gap-3 lg:p-2 lg:text-left ${
                i === index ? 'lg:bg-brand-800' : 'lg:bg-black/20 lg:hover:bg-black/35'
              }`}
            >
              <img src={b.image_url} alt="" loading="lazy" className="hidden aspect-video w-24 shrink-0 object-cover lg:block xl:w-28" />
              <span className="hidden min-w-0 lg:block">
                <span className={`line-clamp-2 text-sm font-bold ${i === index ? 'text-white' : 'text-muted-light'}`}>{b.title}</span>
                {b.product && <span className="mt-0.5 block text-xs font-semibold text-muted">From {formatPrice(b.product.price_cents)}</span>}
              </span>
              <span className="absolute inset-x-0 bottom-0 h-1 overflow-hidden bg-white/20 lg:h-0.5 lg:bg-transparent">
                {i === index && (
                  <span
                    key={index}
                    onAnimationEnd={() => go(index + 1)}
                    style={{ animationPlayState: paused ? 'paused' : 'running' }}
                    className="block h-full origin-left animate-progress bg-yellow motion-reduce:animate-none motion-reduce:scale-x-100"
                  />
                )}
              </span>
            </button>
          ))}
        </div>
      )}
    </section>
  )
}

function BannerPrice({ product }: { product: ProductCardData }) {
  const discounted = product.discount_percent > 0
  return (
    <div className="flex items-baseline gap-2">
      <span className="text-sm font-semibold text-muted-light">From</span>
      <span className="text-3xl font-extrabold">{formatPrice(product.price_cents)}</span>
      {discounted && (
        <>
          <s className="text-sm text-muted">{formatPrice(product.original_price_cents)}</s>
          <span className="self-center bg-green px-1.5 py-0.5 text-xs font-extrabold text-black">-{product.discount_percent}%</span>
        </>
      )}
    </div>
  )
}

// Banner links come from the content service: internal paths use the router,
// anything else is a normal link.
function BannerLink({ href, className, children }: { href: string; className: string; children: ReactNode }) {
  if (href.startsWith('/')) {
    return (
      <Link to={href} className={className}>
        {children}
      </Link>
    )
  }
  return (
    <a href={href} className={className} rel="noopener noreferrer">
      {children}
    </a>
  )
}
