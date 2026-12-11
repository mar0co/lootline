import { useQuery } from '@tanstack/react-query'
import { useEffect } from 'react'
import { Link, useNavigate } from 'react-router'
import { RequireAuth } from '../components/RequireAuth'
import { StatusBadge } from '../components/orders/StatusBadge'
import { apiFetch, errorMessage } from '../lib/api'
import { useLogout, useMe } from '../lib/auth'
import { formatDate, formatPrice } from '../lib/format'
import type { Order } from '../lib/types'

export function OrdersPage() {
  return (
    <RequireAuth>
      <Orders />
    </RequireAuth>
  )
}

function Orders() {
  const me = useMe()
  const logout = useLogout()
  const navigate = useNavigate()
  const orders = useQuery({
    queryKey: ['orders'],
    queryFn: () => apiFetch<{ orders: Order[] }>('/orders'),
  })

  useEffect(() => {
    document.title = 'My orders · Lootline'
  }, [])

  return (
    <div className="container-page max-w-4xl py-6 md:py-10">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-2xl font-extrabold md:text-3xl">My orders</h1>
          <p className="mt-1 text-sm text-muted-light">Signed in as {me.data?.email}</p>
        </div>
        <button type="button" onClick={() => logout.mutate(undefined, { onSuccess: () => navigate('/') })} className="btn-secondary">
          Log out
        </button>
      </div>

      {orders.isPending && <div className="mt-6 h-28 animate-pulse bg-brand-900/70" />}
      {orders.isError && (
        <p role="alert" className="mt-6">
          {errorMessage(orders.error)}
        </p>
      )}
      {orders.data?.orders.length === 0 && (
        <div className="mt-6 bg-brand-900/70 p-8 text-center">
          <p className="text-lg font-bold">No orders yet</p>
          <p className="mt-1 text-muted-light">Games you buy show up here, keys included.</p>
          <Link to="/store" className="btn-primary mt-5">
            Browse games
          </Link>
        </div>
      )}

      <ul className="mt-6 space-y-3">
        {orders.data?.orders.map((o) => {
          const first = o.items[0]
          const more = o.items.length - 1
          return (
            <li key={o.id}>
              <Link
                to={o.status === 'pending' ? `/checkout/${o.id}` : `/orders/${o.id}`}
                className="flex items-center gap-4 bg-brand-900/70 p-4 transition-colors hover:bg-brand-800"
              >
                <div className="flex shrink-0 -space-x-6">
                  {o.items.slice(0, 3).map((item) => (
                    <img key={item.id} src={item.cover_url} alt="" className="aspect-[3/4] w-12 bg-brand-800 object-cover ring-2 ring-brand-900" />
                  ))}
                </div>
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-extrabold">Order #{o.id}</span>
                    <StatusBadge status={o.status} />
                  </div>
                  <p className="mt-1 truncate text-sm text-muted-light">
                    {first?.product_name}
                    {more > 0 && ` + ${more} more`}
                  </p>
                  <p className="text-xs text-muted">{formatDate(o.created_at)}</p>
                </div>
                <div className="shrink-0 text-right">
                  <p className="font-extrabold">{formatPrice(o.total_cents)}</p>
                  <p className="text-xs font-bold text-teal">{o.status === 'pending' ? 'Pay now' : o.status === 'paid' ? 'View keys' : 'Details'}</p>
                </div>
              </Link>
            </li>
          )
        })}
      </ul>
    </div>
  )
}
