import { describe, expect, it } from 'vitest'
import { formatCountdown, formatPrice, platformLabel } from './format'

describe('formatPrice', () => {
  it('formats integer cents as euros', () => {
    expect(formatPrice(908)).toBe('€9.08')
    expect(formatPrice(99)).toBe('€0.99')
    expect(formatPrice(123456)).toBe('€1,234.56')
  })
})

describe('formatCountdown', () => {
  it('shows hours, minutes and seconds', () => {
    expect(formatCountdown((3 * 3600 + 12 * 60 + 44) * 1000)).toBe('03:12:44')
  })
  it('adds days when more than a day is left', () => {
    expect(formatCountdown((2 * 86_400 + 4 * 3600 + 9) * 1000)).toBe('2d 04:00:09')
  })
  it('says Ended at or after zero', () => {
    expect(formatCountdown(0)).toBe('Ended')
    expect(formatCountdown(-5000)).toBe('Ended')
  })
})

describe('platformLabel', () => {
  it('maps known platforms and passes unknown ones through', () => {
    expect(platformLabel('playstation')).toBe('PSN')
    expect(platformLabel('stadia')).toBe('stadia')
  })
})
