import type { ReactNode } from 'react'
import { Navigate, useLocation } from 'react-router'
import { useMe } from '../lib/auth'

// Wraps pages that need a logged-in user (checkout, orders). Logged-out
// visitors are sent to the login page and brought back here afterwards.
// This is only for a nice flow: the API checks the session on every request.
export function RequireAuth({ children }: { children: ReactNode }) {
  const me = useMe()
  const location = useLocation()

  if (me.isPending) return <div className="container-page py-16 text-muted-light">Loading…</div>
  if (me.isError) {
    return (
      <div role="alert" className="container-page py-16 text-muted-light">
        Could not check your login. Please reload the page.
      </div>
    )
  }
  if (!me.data) return <Navigate to={`/login?next=${encodeURIComponent(location.pathname + location.search)}`} replace />
  return children
}
