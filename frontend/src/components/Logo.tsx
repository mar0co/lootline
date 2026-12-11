import { APP_NAME } from '../config'

// Our own mark: a yellow "L" tile. Deliberately not Eneba's logo.
export function Logo() {
  return (
    <span className="flex items-center gap-2">
      <svg viewBox="0 0 32 32" className="h-8 w-8" aria-hidden="true">
        <rect width="32" height="32" fill="#1f0a4d" />
        <path d="M8 6h5v15h11v5H8z" fill="#fad318" />
      </svg>
      <span className="text-2xl font-extrabold tracking-tight">{APP_NAME.toLowerCase()}</span>
    </span>
  )
}
