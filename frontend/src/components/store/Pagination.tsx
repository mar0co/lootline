import { Link } from 'react-router'
import { pageList } from '../../lib/storeParams'
import { ChevronLeftIcon, ChevronRightIcon } from '../icons'

type Props = {
  page: number
  totalPages: number
  hrefFor: (page: number) => string
}

// Real links (not buttons), so pages can be opened in a new tab and the back
// button steps through them.
export function Pagination({ page, totalPages, hrefFor }: Props) {
  if (totalPages <= 1) return null
  const box = 'grid h-11 min-w-11 place-items-center px-2 text-[15px] font-bold transition-colors'
  return (
    <nav aria-label="Pagination" className="mt-10 flex items-center justify-center gap-1">
      {page > 1 ? (
        <Link to={hrefFor(page - 1)} aria-label="Previous page" className={`${box} bg-black/25 hover:bg-black/40`}>
          <ChevronLeftIcon />
        </Link>
      ) : (
        <span className={`${box} bg-black/10 text-white/30`} aria-hidden="true">
          <ChevronLeftIcon />
        </span>
      )}
      {pageList(page, totalPages).map((p, i) =>
        p === null ? (
          <span key={`gap-${i}`} className="px-1 text-muted" aria-hidden="true">
            …
          </span>
        ) : (
          <Link
            key={p}
            to={hrefFor(p)}
            aria-label={`Page ${p}`}
            aria-current={p === page ? 'page' : undefined}
            className={`${box} ${p === page ? 'bg-yellow text-black' : 'bg-black/25 hover:bg-black/40'}`}
          >
            {p}
          </Link>
        ),
      )}
      {page < totalPages ? (
        <Link to={hrefFor(page + 1)} aria-label="Next page" className={`${box} bg-black/25 hover:bg-black/40`}>
          <ChevronRightIcon />
        </Link>
      ) : (
        <span className={`${box} bg-black/10 text-white/30`} aria-hidden="true">
          <ChevronRightIcon />
        </span>
      )}
    </nav>
  )
}
