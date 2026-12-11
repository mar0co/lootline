import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { ApiError, apiFetch, apiPost } from './api'
import type { User } from './types'

// Who is logged in. The session itself lives in an httpOnly cookie that
// JavaScript cannot read, so the only way to know is to ask the server.
// `null` means "logged out"; the query is shared, so the header, the cart and
// protected pages all agree without passing anything around.

export const ME_KEY = ['me'] as const

export function useMe() {
  return useQuery({
    queryKey: ME_KEY,
    queryFn: async (): Promise<User | null> => {
      try {
        return await apiFetch<User>('/auth/me')
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) return null
        throw err
      }
    },
    staleTime: 5 * 60_000,
  })
}

/**
 * Records who is logged in now, and forgets the previous person's orders and
 * keys. Logging IN needs this too: a session can expire without a log out, and
 * the next person to use the computer must not see what was left behind.
 */
export function switchUser(qc: QueryClient, user: User | null) {
  qc.removeQueries({ queryKey: ['orders'] })
  qc.removeQueries({ queryKey: ['order'] })
  qc.setQueryData(ME_KEY, user)
}

export function useLogout() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => apiPost<null>('/auth/logout'),
    onSuccess: () => {
      switchUser(qc, null)
    },
  })
}

/**
 * Where to go after logging in. Only paths on this site are allowed, so a
 * crafted link like /login?next=https://evil.example cannot redirect away.
 */
export function safeNext(next: string | null): string {
  return next && next.startsWith('/') && !next.startsWith('//') && !next.startsWith('/\\') ? next : '/'
}

/** A random id for one checkout attempt (works on plain http too, unlike randomUUID). */
export function newIdempotencyKey(): string {
  return Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) => b.toString(16).padStart(2, '0')).join('')
}
