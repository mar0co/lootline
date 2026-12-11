import { Component, type ReactNode } from 'react'

// If a page crashes while drawing itself, React removes the whole app and
// leaves a blank screen. This catches the crash and shows a way out instead.
// (React only supports this as a class component.)
export class ErrorBoundary extends Component<{ children: ReactNode }, { crashed: boolean }> {
  state = { crashed: false }

  static getDerivedStateFromError() {
    return { crashed: true }
  }

  render() {
    if (!this.state.crashed) return this.props.children
    return (
      <div role="alert" className="container-page py-20 text-center">
        <h1 className="text-4xl font-extrabold">Something went wrong</h1>
        <p className="mt-3 text-muted-light">This page couldn’t be shown. Your cart is saved.</p>
        {/* A plain link, not <Link>: loading the site from scratch clears whatever broke. */}
        <a href="/" className="btn-primary mt-6">
          Back to the homepage
        </a>
      </div>
    )
  }
}
