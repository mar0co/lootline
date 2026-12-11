import { useEffect, useState } from 'react'
import { cart } from '../../lib/cart'
import { CartIcon, CheckIcon } from '../icons'

type Props = {
  offerId: number
  priceCents: number // the price on screen, remembered for "price changed" notices
  inStock: boolean
  className: string
  label?: string
}

// Adds one key from a specific seller's offer to the guest cart, then shows
// "Added" for a moment. The cart count in the header updates by itself.
export function AddToCartButton({ offerId, priceCents, inStock, className, label = 'Add to cart' }: Props) {
  const [added, setAdded] = useState(false)

  useEffect(() => {
    if (!added) return
    const t = setTimeout(() => setAdded(false), 1800)
    return () => clearTimeout(t)
  }, [added])

  return (
    <>
      <button
        type="button"
        disabled={!inStock}
        onClick={() => {
          cart.add(offerId, 1, priceCents)
          setAdded(true)
        }}
        className={className}
      >
        {!inStock ? (
          'Out of stock'
        ) : added ? (
          <>
            <CheckIcon className="h-4 w-4" />
            Added
          </>
        ) : (
          <>
            <CartIcon className="h-5 w-5" />
            {label}
          </>
        )}
      </button>
      <span role="status" className="sr-only">
        {added ? 'Added to cart' : ''}
      </span>
    </>
  )
}
