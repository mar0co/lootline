import { Link } from 'react-router'

export function NotFoundPage() {
  return (
    <div className="container-page py-20 text-center">
      <h1 className="text-4xl font-extrabold">Page not found</h1>
      <p className="mt-3 text-muted-light">This page doesn’t exist, or it moved.</p>
      <Link to="/" className="btn-primary mt-6">
        Back to the homepage
      </Link>
    </div>
  )
}
