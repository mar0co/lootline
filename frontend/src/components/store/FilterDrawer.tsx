import { useEffect, useRef, type ReactNode } from 'react'
import { CloseIcon } from '../icons'

type Props = {
  open: boolean
  onClose: () => void
  footer: ReactNode
  children: ReactNode
}

// Slide-in filters for phones and tablets. Closes on Escape or a tap on the
// backdrop, stops the page behind it from scrolling, and moves focus into the
// panel so keyboard and screen-reader users land in the right place.
export function FilterDrawer({ open, onClose, footer, children }: Props) {
  const panel = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!open) return
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && onClose()
    document.addEventListener('keydown', onKey)
    const overflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    panel.current?.focus()
    return () => {
      document.removeEventListener('keydown', onKey)
      document.body.style.overflow = overflow
    }
  }, [open, onClose])

  if (!open) return null
  return (
    <div className="fixed inset-0 z-40 lg:hidden">
      <div className="absolute inset-0 bg-black/60" onClick={onClose} aria-hidden="true" />
      <div
        ref={panel}
        role="dialog"
        aria-modal="true"
        aria-label="Filters"
        tabIndex={-1}
        className="absolute inset-y-0 right-0 flex w-[88%] max-w-sm flex-col bg-brand-900 shadow-2xl focus:outline-none"
      >
        <div className="flex h-16 shrink-0 items-center justify-between border-b border-white/10 px-5">
          <span className="text-lg font-extrabold">Filters</span>
          <button type="button" aria-label="Close filters" onClick={onClose} className="-mr-2 grid h-11 w-11 place-items-center hover:text-yellow">
            <CloseIcon className="h-6 w-6" />
          </button>
        </div>
        <div className="flex-1 overflow-y-auto px-5 py-6">{children}</div>
        <div className="shrink-0 border-t border-white/10 p-4">{footer}</div>
      </div>
    </div>
  )
}
