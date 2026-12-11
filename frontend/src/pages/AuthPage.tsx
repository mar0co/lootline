import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useEffect, useId, useState, type FormEvent } from 'react'
import { Link, Navigate, useNavigate, useSearchParams } from 'react-router'
import { apiPost, errorMessage } from '../lib/api'
import { ME_KEY, safeNext, useMe } from '../lib/auth'
import type { User } from '../lib/types'

type Mode = 'login' | 'register'

const COPY = {
  login: { title: 'Log in', submit: 'Log in', busy: 'Logging in…', switchText: 'New to Lootline?', switchLink: 'Create an account' },
  register: { title: 'Create your account', submit: 'Create account', busy: 'Creating account…', switchText: 'Already have an account?', switchLink: 'Log in' },
}

// One form for both login and registration. After success we go back to
// wherever the visitor was heading (?next=/cart when they hit checkout).
export function AuthPage({ mode }: { mode: Mode }) {
  const [params] = useSearchParams()
  const next = safeNext(params.get('next'))
  const navigate = useNavigate()
  const qc = useQueryClient()
  const me = useMe()
  const id = useId()
  const copy = COPY[mode]

  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [showPassword, setShowPassword] = useState(false)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    document.title = `${copy.title} · Lootline`
  }, [copy.title])

  const submit = useMutation({
    mutationFn: () => apiPost<User>(`/auth/${mode}`, { email: email.trim(), password }),
    onSuccess: (user) => {
      qc.setQueryData(ME_KEY, user)
      navigate(next, { replace: true })
    },
    onError: (err) => setError(errorMessage(err)),
  })

  if (me.data && !submit.isPending && !submit.isSuccess) return <Navigate to={next} replace />

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    setError(null)
    if (mode === 'register' && password.length < 8) {
      setError('Use a password of at least 8 characters.')
      return
    }
    submit.mutate()
  }

  const otherMode = mode === 'login' ? 'register' : 'login'
  const otherHref = `/${otherMode}${params.get('next') ? `?next=${encodeURIComponent(next)}` : ''}`

  return (
    <div className="container-page grid place-items-center py-10 md:py-16">
      <div className="w-full max-w-md bg-brand-900/90 p-6 shadow-2xl shadow-black/30 md:p-8">
        <h1 className="text-2xl font-extrabold md:text-3xl">{copy.title}</h1>
        {next === '/cart' && <p className="mt-2 text-muted-light">Log in or create an account to finish your purchase. Your cart is saved.</p>}

        <form onSubmit={onSubmit} noValidate className="mt-6 space-y-5">
          <div>
            <label htmlFor={`${id}-email`} className="block text-sm font-bold text-muted-light">
              Email
            </label>
            <input
              id={`${id}-email`}
              type="email"
              autoComplete="email"
              required
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              className="mt-1.5 h-12 w-full border border-white/15 bg-black/25 px-4 text-base text-white placeholder:text-muted focus:border-teal focus:outline-none"
              placeholder="you@example.com"
            />
          </div>
          <div>
            <label htmlFor={`${id}-password`} className="block text-sm font-bold text-muted-light">
              Password
            </label>
            <div className="mt-1.5 flex border border-white/15 bg-black/25 focus-within:border-teal">
              <input
                id={`${id}-password`}
                type={showPassword ? 'text' : 'password'}
                autoComplete={mode === 'login' ? 'current-password' : 'new-password'}
                required
                minLength={mode === 'register' ? 8 : undefined}
                maxLength={128}
                aria-describedby={mode === 'register' ? `${id}-hint` : undefined}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                className="h-12 w-full bg-transparent px-4 text-base text-white focus:outline-none"
              />
              <button
                type="button"
                onClick={() => setShowPassword((s) => !s)}
                aria-pressed={showPassword}
                className="px-4 text-sm font-bold text-muted-light hover:text-white"
              >
                {showPassword ? 'Hide' : 'Show'}
              </button>
            </div>
            {mode === 'register' && (
              <p id={`${id}-hint`} className="mt-1.5 text-sm text-muted">
                At least 8 characters.
              </p>
            )}
          </div>

          {error && (
            <p role="alert" className="border-l-4 border-pink bg-pink/10 px-4 py-3 text-sm font-semibold text-white">
              {error}
            </p>
          )}

          <button type="submit" disabled={submit.isPending} className="btn-primary h-12 w-full text-base">
            {submit.isPending ? copy.busy : copy.submit}
          </button>
        </form>

        <p className="mt-6 text-sm text-muted-light">
          {copy.switchText}{' '}
          <Link to={otherHref} className="font-bold text-teal hover:underline">
            {copy.switchLink}
          </Link>
        </p>
        {mode === 'register' && <p className="mt-3 text-xs text-muted">Demo shop: we never send emails, so any address you own or make up works.</p>}
      </div>
    </div>
  )
}
