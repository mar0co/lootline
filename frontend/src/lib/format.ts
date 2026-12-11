// Display helpers. Prices travel as integer cents everywhere; they only
// become "€9.08" here, at the very last moment, for display.

const eur = new Intl.NumberFormat('en-IE', { style: 'currency', currency: 'EUR' })

export function formatPrice(cents: number): string {
  return eur.format(cents / 100)
}

const PLATFORM_LABELS: Record<string, string> = {
  steam: 'Steam',
  playstation: 'PSN',
  xbox: 'Xbox Live',
  nintendo: 'Nintendo eShop',
  gog: 'GOG',
  epic: 'Epic Games',
  'ea-app': 'EA app',
  ubisoft: 'Ubisoft Connect',
}

export function platformLabel(platform: string): string {
  return PLATFORM_LABELS[platform] ?? platform
}

// Full names, for filters and headings ("PlayStation games", not "PSN games").
const PLATFORM_NAMES: Record<string, string> = {
  steam: 'Steam',
  playstation: 'PlayStation',
  xbox: 'Xbox',
  nintendo: 'Nintendo',
  gog: 'GOG',
  epic: 'Epic Games',
  'ea-app': 'EA app',
  ubisoft: 'Ubisoft Connect',
}

export function platformName(platform: string): string {
  return PLATFORM_NAMES[platform] ?? platform
}

const dateFormat = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'UTC' })

/** "2026-11-19" -> "19 Nov 2026" */
export function formatDate(iso: string): string {
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? '' : dateFormat.format(d)
}

const REGION_LABELS: Record<string, string> = {
  global: 'Global',
  europe: 'Europe',
  'north-america': 'North America',
  'united-kingdom': 'United Kingdom',
}

export function regionLabel(region: string): string {
  return REGION_LABELS[region] ?? region
}

/** "2d 04:12:09", "03:12:44" or "Ended". */
export function formatCountdown(msLeft: number): string {
  if (msLeft <= 0) return 'Ended'
  const total = Math.floor(msLeft / 1000)
  const days = Math.floor(total / 86_400)
  const pad = (n: number) => String(n).padStart(2, '0')
  const clock = `${pad(Math.floor((total % 86_400) / 3600))}:${pad(Math.floor((total % 3600) / 60))}:${pad(total % 60)}`
  return days > 0 ? `${days}d ${clock}` : clock
}
