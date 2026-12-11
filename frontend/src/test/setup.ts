import '@testing-library/jest-dom/vitest'
import { cleanup } from '@testing-library/react'
import { afterEach, vi } from 'vitest'

afterEach(() => {
  cleanup()
  localStorage.clear()
})

// jsdom does not implement scrolling. Like newer Chrome, these return a
// promise: an effect that passes it on to React crashes the app.
window.scrollTo = vi.fn(() => Promise.resolve()) as unknown as typeof window.scrollTo
Element.prototype.scrollBy = vi.fn(() => Promise.resolve()) as unknown as typeof Element.prototype.scrollBy
