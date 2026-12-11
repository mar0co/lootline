import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { ME, UNAUTHENTICATED } from '../test/fixtures'
import { mockApi, postedBodies, renderAt } from '../test/render'
import { AuthPage } from './AuthPage'

async function fillAndSubmit(email: string, password: string, submit: string) {
  await userEvent.type(screen.getByLabelText('Email'), email)
  await userEvent.type(screen.getByLabelText('Password'), password)
  await userEvent.click(screen.getByRole('button', { name: submit }))
}

describe('AuthPage', () => {
  it('logs in and returns to where the visitor was going', async () => {
    const fetch = mockApi((url) => (url === '/api/auth/me' ? UNAUTHENTICATED : [200, ME]))
    renderAt('/login?next=/cart', '/login', <AuthPage mode="login" />)

    expect(screen.getByText(/Your cart is saved/)).toBeInTheDocument()
    await fillAndSubmit(' ana@example.com ', 'correct horse', 'Log in')

    await waitFor(() => expect(screen.getByTestId('url')).toHaveTextContent('/cart'))
    expect(postedBodies(fetch, '/auth/login')).toEqual([{ email: 'ana@example.com', password: 'correct horse' }])
  })

  it('shows the server error for bad credentials', async () => {
    mockApi((url) => (url === '/api/auth/me' ? UNAUTHENTICATED : [401, { error: { code: 'invalid_credentials', message: 'Email or password is incorrect.' } }]))
    renderAt('/login', '/login', <AuthPage mode="login" />)
    await fillAndSubmit('ana@example.com', 'wrong password', 'Log in')
    expect(await screen.findByRole('alert')).toHaveTextContent('Email or password is incorrect.')
    expect(screen.getByTestId('url')).toHaveTextContent('/login')
  })

  it('never redirects to another site after login', async () => {
    mockApi((url) => (url === '/api/auth/me' ? UNAUTHENTICATED : [200, ME]))
    renderAt('/login?next=//evil.example', '/login', <AuthPage mode="login" />)
    await fillAndSubmit('ana@example.com', 'correct horse', 'Log in')
    await waitFor(() => expect(screen.getByTestId('url').textContent).toBe('/'))
  })

  it('checks the password length before registering', async () => {
    const fetch = mockApi((url) => (url === '/api/auth/me' ? UNAUTHENTICATED : [201, ME]))
    renderAt('/register', '/register', <AuthPage mode="register" />)
    await fillAndSubmit('ana@example.com', 'short', 'Create account')
    expect(screen.getByRole('alert')).toHaveTextContent('at least 8 characters')
    expect(postedBodies(fetch, '/auth/register')).toHaveLength(0)
  })

  it('shows a taken email from the server', async () => {
    mockApi((url) => (url === '/api/auth/me' ? UNAUTHENTICATED : [409, { error: { code: 'email_taken', message: 'An account with this email already exists. Log in instead.' } }]))
    renderAt('/register', '/register', <AuthPage mode="register" />)
    await fillAndSubmit('ana@example.com', 'long enough', 'Create account')
    expect(await screen.findByRole('alert')).toHaveTextContent('already exists')
  })
})
