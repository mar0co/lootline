import { Outlet } from 'react-router'
import { Footer } from './Footer'
import { Header } from './Header'

// Every page shares the header (with search) and footer; <Outlet/> is the page.
export function Layout() {
  return (
    <div className="flex min-h-screen flex-col">
      <Header />
      <main className="flex-1">
        <Outlet />
      </main>
      <Footer />
    </div>
  )
}
