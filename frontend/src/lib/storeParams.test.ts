import { describe, expect, it } from 'vitest'
import { eurosToCents, filtersToParams, pageList, parseFilters } from './storeParams'

describe('store URL state', () => {
  it('round-trips filters through the URL', () => {
    const f = parseFilters(new URLSearchParams('q=witcher&platform=steam&sort=price_asc&max_price=1000&page=3'))
    expect(f).toMatchObject({ q: 'witcher', platform: 'steam', sort: 'price_asc', maxPrice: 1000, page: 3 })
    expect(filtersToParams(f).toString()).toBe('q=witcher&platform=steam&sort=price_asc&max_price=1000&page=3')
  })

  it('leaves defaults out and ignores garbage', () => {
    const f = parseFilters(new URLSearchParams('page=-4&min_price=abc'))
    expect(f).toMatchObject({ sort: 'popular', page: 1, minPrice: 0 })
    expect(filtersToParams(f).toString()).toBe('')
  })

  it('defaults to relevance when searching', () => {
    expect(parseFilters(new URLSearchParams('q=elden')).sort).toBe('relevance')
  })
})

describe('eurosToCents', () => {
  it('accepts comma or dot decimals', () => {
    expect(eurosToCents('12,50')).toBe(1250)
    expect(eurosToCents('9.99')).toBe(999)
    expect(eurosToCents(' 10 ')).toBe(1000)
  })
  it('returns 0 for empty or invalid input', () => {
    expect(eurosToCents('')).toBe(0)
    expect(eurosToCents('abc')).toBe(0)
    expect(eurosToCents('-5')).toBe(0)
  })
})

describe('pageList', () => {
  it('shows every page when there are few', () => {
    expect(pageList(2, 5)).toEqual([1, 2, 3, 4, 5])
  })
  it('collapses long ranges around the current page', () => {
    expect(pageList(10, 20)).toEqual([1, null, 9, 10, 11, null, 20])
    expect(pageList(1, 20)).toEqual([1, 2, null, 20])
  })
})
