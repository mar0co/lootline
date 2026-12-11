import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { mockApi, renderAt } from '../../test/render'
import { Header } from './Header'

function renderHeaderAt(url: string) {
  renderAt(url, '*', <Header />)
}

describe('Header search', () => {
  it('sends the query to the store page, URL-encoded and trimmed', async () => {
    renderHeaderAt('/')
    await userEvent.type(screen.getByRole('searchbox', { name: 'Search' }), '  witcher 3 & dlc {enter}')
    expect(screen.getByTestId('url')).toHaveTextContent('/store?q=witcher%203%20%26%20dlc')
  })

  it('goes to the full store when the query is empty', async () => {
    renderHeaderAt('/product/x')
    await userEvent.type(screen.getByRole('searchbox', { name: 'Search' }), '{enter}')
    expect(screen.getByTestId('url')).toHaveTextContent(/^\/store$/)
  })

  it('pre-fills the box from the current ?q= so the search is not lost', () => {
    renderHeaderAt('/store?q=elden')
    expect(screen.getByRole('searchbox', { name: 'Search' })).toHaveValue('elden')
  })
})

describe('Header account links', () => {
  it('offers log in and register to guests', async () => {
    mockApi(() => [401, { error: { code: 'unauthenticated', message: 'Log in to continue.' } }])
    renderHeaderAt('/')
    expect(await screen.findByRole('link', { name: 'Register' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Log in' })).toHaveAttribute('href', '/login')
  })

  it('shows My orders and Log out when logged in', async () => {
    mockApi(() => [200, { id: 1, email: 'ana@example.com' }])
    renderHeaderAt('/')
    expect(await screen.findByRole('link', { name: 'My orders' })).toHaveAttribute('href', '/orders')
    expect(screen.getByRole('button', { name: 'Log out' })).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'Register' })).not.toBeInTheDocument()
  })
})
