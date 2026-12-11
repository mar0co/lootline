import { useState, type FormEvent } from 'react'
import { Link, NavLink, useNavigate, useSearchParams } from 'react-router'
import { useLogout, useMe } from '../../lib/auth'
import { useCartCount } from '../../lib/cart'
import { Logo } from '../Logo'
import { CartIcon, SearchIcon, UserIcon } from '../icons'

const NAV_LINKS = [
  { to: '/store', label: 'All games' },
  { to: '/store?platform=steam', label: 'Steam' },
  { to: '/store?platform=xbox', label: 'Xbox' },
  { to: '/store?platform=playstation', label: 'PlayStation' },
  { to: '/store?platform=nintendo', label: 'Nintendo' },
  { to: '/store?sort=best_selling', label: 'Best sellers' },
  { to: '/store?max_price=1000&sort=price_asc', label: 'Under €10' },
]

// The search box lives in the header, so visitors can search from any page.
// Submitting goes to the store page with ?q=..., which does the actual search.
//
// Mobile: logo and icons on the first row, a full-width search box below.
// From md up everything sits on one row (the form's `order` changes).
export function Header() {
  const navigate = useNavigate()
  const [params] = useSearchParams()
  const [query, setQuery] = useState(params.get('q') ?? '')
  const cartCount = useCartCount()
  const me = useMe()
  const logout = useLogout()

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    const q = query.trim()
    navigate(q ? `/store?q=${encodeURIComponent(q)}` : '/store')
  }

  return (
    <header>
      <div className="container-page flex flex-wrap items-center gap-x-3 gap-y-3 py-3 md:h-20 md:flex-nowrap md:gap-6 md:py-0">
        <Link to="/" aria-label="Lootline home" className="shrink-0">
          <Logo />
        </Link>

        <form
          role="search"
          onSubmit={onSubmit}
          className="order-last flex h-11 w-full items-center bg-black/25 px-4 transition-colors focus-within:bg-black/40 md:order-none md:h-12 md:w-auto md:flex-1"
        >
          <SearchIcon className="h-5 w-5 shrink-0 text-muted" />
          <input
            type="search"
            name="q"
            aria-label="Search"
            enterKeyHint="search"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Search for games, top-ups and more"
            className="ml-3 w-full bg-transparent text-base font-bold text-white placeholder:font-semibold placeholder:text-muted focus:outline-none md:text-[17px]"
          />
        </form>

        <div className="ml-auto flex shrink-0 items-center gap-1 sm:gap-3 md:ml-0">
          <span className="hidden text-sm font-semibold text-muted-light xl:inline">English · EUR</span>
          <Link
            to="/cart"
            aria-label={cartCount > 0 ? `Cart, ${cartCount} ${cartCount === 1 ? 'item' : 'items'}` : 'Cart'}
            className="relative grid h-11 w-11 place-items-center transition-colors hover:text-yellow"
          >
            <CartIcon />
            {cartCount > 0 && (
              <span className="absolute top-0.5 right-0 grid h-5 min-w-5 place-items-center rounded-full bg-yellow px-1 text-xs font-extrabold text-black">
                {cartCount}
              </span>
            )}
          </Link>
          {me.data ? (
            <>
              <Link to="/orders" className="flex h-11 min-w-11 items-center justify-center gap-2 text-[15px] font-bold transition-colors hover:text-yellow">
                <UserIcon className="h-6 w-6" />
                <span className="sr-only sm:not-sr-only">My orders</span>
              </Link>
              <button
                type="button"
                onClick={() => logout.mutate(undefined, { onSuccess: () => navigate('/') })}
                className="hidden h-11 items-center px-2 text-[15px] font-bold text-muted-light transition-colors hover:text-white md:inline-flex"
              >
                Log out
              </button>
            </>
          ) : (
            <>
              <Link to="/login" className="flex h-11 min-w-11 items-center justify-center text-[15px] font-bold transition-colors hover:text-yellow">
                <UserIcon className="h-6 w-6 sm:hidden" />
                <span className="sr-only sm:not-sr-only">Log in</span>
              </Link>
              <Link to="/register" className="btn-primary hidden sm:inline-flex">
                Register
              </Link>
            </>
          )}
        </div>
      </div>

      <nav aria-label="Categories" className="bg-black/25">
        <ul className="no-scrollbar container-page flex h-12 items-center gap-6 overflow-x-auto md:h-[50px] md:gap-7">
          {NAV_LINKS.map((link) => (
            <li key={link.label} className="shrink-0">
              <NavLink to={link.to} className="text-[15px] font-semibold text-muted-light transition-colors hover:text-white md:text-base">
                {link.label}
              </NavLink>
            </li>
          ))}
        </ul>
      </nav>
    </header>
  )
}
