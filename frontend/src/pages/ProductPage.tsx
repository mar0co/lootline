import { useQuery } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { Link, useParams, useSearchParams } from 'react-router'
import { BoltIcon, ChevronRightIcon, ClockIcon, GlobeIcon, ShieldIcon, StarIcon } from '../components/icons'
import { AddToCartButton } from '../components/product/AddToCartButton'
import { APP_NAME } from '../config'
import { ApiError, apiFetch } from '../lib/api'
import { formatCountdown, formatDate, formatPrice, platformName, regionLabel } from '../lib/format'
import type { OfferData, ProductDetail } from '../lib/types'
import { useNow } from '../lib/useNow'
import { NotFoundPage } from './NotFoundPage'

export function ProductPage() {
  const { slug = '' } = useParams()
  const product = useQuery({
    queryKey: ['product', slug],
    queryFn: () => apiFetch<ProductDetail>(`/products/${encodeURIComponent(slug)}`),
  })

  if (product.isPending) return <ProductSkeleton />
  if (product.isError) {
    if (product.error instanceof ApiError && product.error.status === 404) return <NotFoundPage />
    return (
      <div className="container-page py-20 text-center">
        <h1 className="text-3xl font-extrabold">We couldn’t load this game</h1>
        <button type="button" className="btn-primary mt-6" onClick={() => product.refetch()}>
          Try again
        </button>
      </div>
    )
  }
  // key: switching to another game starts with fresh offer filters.
  return <ProductView key={product.data.id} product={product.data} />
}

const unique = <T,>(xs: T[]) => [...new Set(xs)]

function ProductView({ product }: { product: ProductDetail }) {
  const platforms = unique(product.offers.map((o) => o.platform))
  const regions = unique(product.offers.map((o) => o.region))
  // Coming from a filtered store page (?platform=xbox), start on that platform.
  const [params] = useSearchParams()
  const wanted = params.get('platform') ?? ''
  const [platform, setPlatform] = useState(platforms.includes(wanted) ? wanted : '')
  const [region, setRegion] = useState('')

  useEffect(() => {
    document.title = `${product.name} | ${APP_NAME}`
  }, [product.name])

  const visible = product.offers.filter((o) => (!platform || o.platform === platform) && (!region || o.region === region))
  // The API sorts offers in-stock first, then cheapest, so the first in-stock
  // offer is the best price for the current selection.
  const best = visible.find((o) => o.stock > 0)

  return (
    <div className="relative">
      <div aria-hidden="true" className="pointer-events-none absolute inset-x-0 top-0 h-[360px] overflow-hidden md:h-[480px]">
        <img
          src={product.hero_url || product.cover_url}
          alt=""
          className={`h-full w-full object-cover opacity-40 mask-b-from-20% ${product.hero_url ? '' : 'scale-110 blur-2xl'}`}
        />
      </div>

      <div className="container-page relative pt-4 pb-12 md:pt-6">
        <nav aria-label="Breadcrumb" className="mb-5 flex items-center gap-1.5 text-sm font-semibold text-muted-light">
          <Link to="/" className="hover:text-white">
            Home
          </Link>
          <ChevronRightIcon className="h-3.5 w-3.5" />
          <Link to="/store" className="hover:text-white">
            Store
          </Link>
          <ChevronRightIcon className="h-3.5 w-3.5" />
          <span className="truncate text-white" aria-current="page">
            {product.name}
          </span>
        </nav>

        {/* Phones: header, buy box, then offers. Desktop: buy box in a sticky right column. */}
        <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_360px] lg:gap-x-10 xl:grid-cols-[minmax(0,1fr)_400px]">
          <ProductHeader product={product} platforms={platforms} />

          <aside className="lg:col-start-2 lg:row-span-2 lg:row-start-1">
            <div className="lg:sticky lg:top-6">
              <BuyBox best={best} />
            </div>
          </aside>

          <div className="min-w-0 space-y-10">
            <section aria-labelledby="offers-heading">
              <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
                <h2 id="offers-heading" className="text-2xl font-extrabold">
                  {product.offers.length} {product.offers.length === 1 ? 'offer' : 'offers'} from sellers
                </h2>
                {regions.length > 1 && (
                  <select
                    aria-label="Region"
                    value={region}
                    onChange={(e) => setRegion(e.target.value)}
                    className="h-11 cursor-pointer bg-black/25 px-3 text-[15px] font-semibold focus:bg-black/40 focus:outline-none"
                  >
                    <option value="" className="bg-brand-900">
                      All regions
                    </option>
                    {regions.map((r) => (
                      <option key={r} value={r} className="bg-brand-900">
                        {regionLabel(r)}
                      </option>
                    ))}
                  </select>
                )}
              </div>
              {platforms.length > 1 && (
                <div className="no-scrollbar -mx-4 mb-4 flex gap-2 overflow-x-auto px-4 md:mx-0 md:flex-wrap md:px-0" role="group" aria-label="Platform">
                  {['', ...platforms].map((p) => (
                    <button key={p || 'all'} type="button" aria-pressed={platform === p} onClick={() => setPlatform(p)} className={`chip shrink-0 ${platform === p ? 'chip-active' : ''}`}>
                      {p ? platformName(p) : 'All platforms'}
                    </button>
                  ))}
                </div>
              )}
              {visible.length === 0 ? (
                <p className="bg-black/20 px-5 py-8 text-center text-muted-light">No offers for this platform and region.</p>
              ) : (
                <ol className="space-y-2" aria-label="Offers">
                  {visible.map((o) => (
                    <OfferRow key={o.id} offer={o} isBest={o.id === best?.id} />
                  ))}
                </ol>
              )}
            </section>

            {product.description && <About text={product.description} />}
          </div>
        </div>
      </div>
    </div>
  )
}

function ProductHeader({ product, platforms }: { product: ProductDetail; platforms: string[] }) {
  return (
    <div className="flex gap-4 sm:gap-6">
      <img
        src={product.cover_url}
        alt={`${product.name} cover`}
        width={264}
        height={374}
        className="aspect-[264/374] w-[110px] shrink-0 self-start object-cover shadow-2xl shadow-black/50 ring-1 ring-white/10 sm:w-[160px] lg:w-[200px]"
      />
      <div className="min-w-0 pt-1">
        <h1 className="text-2xl leading-tight font-extrabold text-balance sm:text-3xl lg:text-[40px]">{product.name}</h1>
        <div className="mt-3 flex flex-wrap gap-1.5">
          {platforms.map((p) => (
            <span key={p} className="bg-black/40 px-2 py-1 text-xs font-bold">
              {platformName(p)}
            </span>
          ))}
        </div>
        <dl className="mt-4 grid gap-x-8 gap-y-3 text-sm sm:flex sm:flex-wrap">
          {product.rating !== null && (
            <Fact label="Rating">
              <span className="inline-flex items-center gap-1">
                <StarIcon className="h-4 w-4 text-yellow" />
                {Math.round(product.rating)}/100
                <span className="font-semibold text-muted">({product.rating_count.toLocaleString('en')})</span>
              </span>
            </Fact>
          )}
          {product.release_date && <Fact label="Released">{formatDate(product.release_date)}</Fact>}
          {product.genres.length > 0 && <Fact label="Genres">{product.genres.slice(0, 3).join(', ')}</Fact>}
        </dl>
      </div>
    </div>
  )
}

function Fact({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div>
      <dt className="text-xs font-bold tracking-wider text-muted uppercase">{label}</dt>
      <dd className="mt-0.5 font-bold">{children}</dd>
    </div>
  )
}

function BuyBox({ best }: { best?: OfferData }) {
  return (
    <div className="bg-brand-900 p-5 shadow-xl shadow-black/20 sm:p-6" aria-label="Best offer" role="region">
      {best ? (
        <>
          <div className="flex items-center justify-between gap-3">
            <span className="text-sm font-extrabold text-teal uppercase">
              {platformName(best.platform)} · {regionLabel(best.region)}
            </span>
            {best.discount_percent > 0 && <span className="bg-green px-1.5 py-0.5 text-xs font-extrabold text-black">-{best.discount_percent}%</span>}
          </div>
          <div className="mt-3 flex flex-wrap items-baseline gap-x-3">
            <span className="text-[40px] leading-none font-extrabold">{formatPrice(best.price_cents)}</span>
            {best.discount_percent > 0 && <s className="text-muted">{formatPrice(best.original_price_cents)}</s>}
          </div>
          {best.deal && <DealTimer label={best.deal.label} endsAt={best.deal.ends_at} />}
          <p className="mt-3 text-sm text-muted-light">
            Sold by <span className="font-bold text-white">{best.seller.name}</span>{' '}
            <span className="inline-flex items-center gap-0.5 font-bold text-white">
              <StarIcon className="h-3.5 w-3.5 text-yellow" />
              {best.seller.rating.toFixed(1)}
            </span>
          </p>
          <AddToCartButton offerId={best.id} priceCents={best.price_cents} inStock className="btn-primary mt-5 h-12 w-full text-base" />
          {best.stock <= 5 && <p className="mt-2 text-sm font-bold text-pink">Only {best.stock} left at this price</p>}
        </>
      ) : (
        <p className="py-4 text-center font-bold text-muted-light">Out of stock for this selection.</p>
      )}
      <ul className="mt-5 space-y-3 border-t border-white/10 pt-5 text-sm text-muted-light">
        <Perk icon={<BoltIcon className="h-5 w-5 text-teal" />}>Instant digital delivery after payment</Perk>
        <Perk icon={<ShieldIcon className="h-5 w-5 text-teal" />}>Every key checked and guaranteed to work</Perk>
        <Perk icon={<GlobeIcon className="h-5 w-5 text-teal" />}>
          {best ? `Activate on ${platformName(best.platform)}, ${regionLabel(best.region)} region` : 'Check the region before you buy'}
        </Perk>
      </ul>
    </div>
  )
}

function Perk({ icon, children }: { icon: React.ReactNode; children: React.ReactNode }) {
  return (
    <li className="flex items-center gap-3">
      <span className="shrink-0">{icon}</span>
      {children}
    </li>
  )
}

function DealTimer({ label, endsAt }: { label: string; endsAt: string }) {
  const now = useNow(1000)
  const left = new Date(endsAt).getTime() - now
  return (
    <p className="mt-3 inline-flex items-center gap-1.5 bg-pink/15 px-2 py-1 text-xs font-bold text-pink">
      <ClockIcon />
      {label} · {left > 0 ? <>ends in <time dateTime={endsAt}>{formatCountdown(left)}</time></> : 'ended'}
    </p>
  )
}

function OfferRow({ offer, isBest }: { offer: OfferData; isBest: boolean }) {
  const inStock = offer.stock > 0
  return (
    <li
      aria-label={`${offer.seller.name}, ${formatPrice(offer.price_cents)}`}
      className={`grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-4 gap-y-3 bg-brand-900 p-4 sm:grid-cols-[minmax(0,1fr)_auto_160px] ${
        isBest ? 'ring-2 ring-yellow ring-inset' : ''
      } ${inStock ? '' : 'opacity-60'}`}
    >
      <div className="min-w-0">
        <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
          <span className="font-bold">{offer.seller.name}</span>
          <span className="inline-flex items-center gap-0.5 text-sm font-bold text-muted-light">
            <StarIcon className="h-3.5 w-3.5 text-yellow" />
            {offer.seller.rating.toFixed(1)}
          </span>
          {isBest && <span className="bg-yellow px-1.5 py-0.5 text-[11px] font-extrabold text-black uppercase">Best price</span>}
        </div>
        <div className="mt-1 text-xs font-bold text-teal uppercase">
          {platformName(offer.platform)} · {regionLabel(offer.region)}
        </div>
        {inStock && offer.stock <= 5 && <div className="mt-1 text-xs font-bold text-pink">Only {offer.stock} left</div>}
        {offer.deal && <div className="mt-1 text-xs font-bold text-pink">{offer.deal.label}</div>}
      </div>
      <div className="text-right">
        <div className="text-[22px] leading-none font-extrabold">{formatPrice(offer.price_cents)}</div>
        {offer.discount_percent > 0 && (
          <div className="mt-1 text-xs">
            <s className="text-muted">{formatPrice(offer.original_price_cents)}</s> <span className="font-extrabold text-green">-{offer.discount_percent}%</span>
          </div>
        )}
      </div>
      <AddToCartButton offerId={offer.id} priceCents={offer.price_cents} inStock={inStock} label="Add" className="btn-primary col-span-2 h-11 w-full text-sm sm:col-span-1" />
    </li>
  )
}

function About({ text }: { text: string }) {
  const [open, setOpen] = useState(false)
  const long = text.length > 450
  return (
    <section aria-labelledby="about-heading">
      <h2 id="about-heading" className="mb-3 text-2xl font-extrabold">
        About the game
      </h2>
      <p id="about-text" className={`max-w-3xl leading-relaxed whitespace-pre-line text-muted-light ${long && !open ? 'line-clamp-5' : ''}`}>
        {text}
      </p>
      {long && (
        <button type="button" aria-expanded={open} aria-controls="about-text" onClick={() => setOpen(!open)} className="mt-2 min-h-11 font-bold text-yellow hover:underline">
          {open ? 'Show less' : 'Read more'}
        </button>
      )}
    </section>
  )
}

function ProductSkeleton() {
  return (
    <div className="container-page grid gap-6 pt-14 lg:grid-cols-[minmax(0,1fr)_360px] xl:grid-cols-[minmax(0,1fr)_400px]" aria-busy="true" aria-label="Loading game">
      <div className="flex gap-6">
        <div className="aspect-[264/374] w-[110px] shrink-0 animate-pulse bg-brand-900 sm:w-[160px] lg:w-[200px]" />
        <div className="flex-1 space-y-3 pt-2">
          <div className="h-9 w-3/4 animate-pulse bg-brand-900" />
          <div className="h-5 w-1/3 animate-pulse bg-brand-900" />
        </div>
      </div>
      <div className="h-72 animate-pulse bg-brand-900" />
    </div>
  )
}
