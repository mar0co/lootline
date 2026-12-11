import { useRef, type ReactNode } from 'react'
import { Link } from 'react-router'
import { ChevronLeftIcon, ChevronRightIcon } from '../icons'

type RailProps = {
  title?: string
  seeAllUrl?: string
  children: ReactNode
}

// A titled, horizontally scrolling row of cards. Scrolls natively on touch;
// arrow buttons on wider screens.
export function Rail({ title, seeAllUrl, children }: RailProps) {
  const track = useRef<HTMLDivElement>(null)
  const scroll = (dir: 1 | -1) =>
    track.current?.scrollBy({ left: dir * track.current.clientWidth * 0.9, behavior: 'smooth' })

  return (
    <section aria-label={title}>
      <div className="mb-4 flex items-end justify-between gap-4">
        {title && <h2 className="text-2xl font-bold md:text-[30px]">{title}</h2>}
        <div className="flex items-center gap-2">
          {seeAllUrl && (
            <Link to={seeAllUrl} className="btn-secondary h-9 text-sm">
              See all
            </Link>
          )}
          <button type="button" aria-label="Scroll left" onClick={() => scroll(-1)} className="hidden h-9 w-9 place-items-center bg-black/25 transition-colors hover:bg-black/40 md:grid">
            <ChevronLeftIcon />
          </button>
          <button type="button" aria-label="Scroll right" onClick={() => scroll(1)} className="hidden h-9 w-9 place-items-center bg-black/25 transition-colors hover:bg-black/40 md:grid">
            <ChevronRightIcon />
          </button>
        </div>
      </div>
      <div ref={track} className="no-scrollbar flex snap-x gap-4 overflow-x-auto pb-1">
        {children}
      </div>
    </section>
  )
}

export function RailItem({ children }: { children: ReactNode }) {
  return <div className="w-[160px] shrink-0 snap-start sm:w-[180px] lg:w-[200px]">{children}</div>
}
