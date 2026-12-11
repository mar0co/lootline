import { useEffect, useState } from 'react'

/**
 * The current time, re-rendering every `intervalMs`. One ticking clock per
 * deals block (not one timer per card) keeps all countdowns in sync.
 */
export function useNow(intervalMs = 1000): number {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const id = setInterval(() => setNow(Date.now()), intervalMs)
    return () => clearInterval(id)
  }, [intervalMs])
  return now
}
