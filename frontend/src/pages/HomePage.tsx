import { useQuery } from '@tanstack/react-query'
import { HomepageBlockView } from '../components/home/HomepageBlocks'
import { apiFetch } from '../lib/api'
import type { Homepage } from '../lib/types'

export function HomePage() {
  const homepage = useQuery({
    queryKey: ['homepage'],
    queryFn: () => apiFetch<Homepage>('/homepage'),
  })

  if (homepage.isPending) return <HomeSkeleton />

  if (homepage.isError) {
    return (
      <div className="container-page py-20 text-center">
        <h1 className="text-3xl font-extrabold">We couldn’t load the store right now</h1>
        <p className="mt-2 text-muted-light">Please try again in a moment.</p>
        <button type="button" className="btn-primary mt-6" onClick={() => homepage.refetch()}>
          Try again
        </button>
      </div>
    )
  }

  return (
    <div className="container-page space-y-12 py-6">
      <h1 className="sr-only">Lootline – game keys, cheaper</h1>
      {homepage.data.blocks.map((block, i) => (
        <HomepageBlockView key={`${block.type}-${i}`} block={block} />
      ))}
    </div>
  )
}

function HomeSkeleton() {
  return (
    <div className="container-page space-y-12 py-6" aria-busy="true" aria-label="Loading">
      <div className="h-[280px] animate-pulse bg-brand-900 md:h-[420px]" />
      {[0, 1].map((row) => (
        <div key={row}>
          <div className="mb-4 h-8 w-56 animate-pulse bg-brand-900" />
          <div className="flex gap-4 overflow-hidden">
            {Array.from({ length: 6 }, (_, i) => (
              <div key={i} className="aspect-[264/460] w-[160px] shrink-0 animate-pulse bg-brand-900 sm:w-[180px] lg:w-[200px]" />
            ))}
          </div>
        </div>
      ))}
    </div>
  )
}
