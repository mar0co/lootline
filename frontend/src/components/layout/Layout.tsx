import { Outlet, useLocation } from 'react-router'
import { ErrorBoundary } from '../ErrorBoundary'
import { Footer } from './Footer'
import { Header } from './Header'

// Every page shares the header (with search) and footer; <Outlet/> is the page.
export function Layout() {
  const { pathname } = useLocation()
  return (
    <div className="flex min-h-screen flex-col">
      <Header />
      <main className="flex-1">
        {/* The key gives each page a fresh boundary, so one crashed page does not block the next. */}
        <ErrorBoundary key={pathname}>
          <Outlet />
        </ErrorBoundary>
      </main>
      <Footer />
    </div>
  )
}
