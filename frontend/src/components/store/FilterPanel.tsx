import { useState, type FormEvent } from 'react'
import { platformName, regionLabel } from '../../lib/format'
import { PLATFORMS, REGIONS, eurosToCents, type StoreFilters } from '../../lib/storeParams'
import { CheckIcon } from '../icons'

type Props = {
  idPrefix: string // the panel can be on screen twice (sidebar + drawer)
  filters: StoreFilters
  update: (patch: Partial<StoreFilters>) => void
}

const PRICE_PRESETS = [500, 1000, 2000]

export function FilterPanel({ idPrefix, filters, update }: Props) {
  return (
    <div className="space-y-8">
      <OptionList
        legend="Platform"
        name={`${idPrefix}-platform`}
        value={filters.platform}
        options={[{ value: '', label: 'All platforms' }, ...PLATFORMS.map((p) => ({ value: p, label: platformName(p) }))]}
        onChange={(platform) => update({ platform })}
      />
      <OptionList
        legend="Region"
        name={`${idPrefix}-region`}
        value={filters.region}
        options={[{ value: '', label: 'All regions' }, ...REGIONS.map((r) => ({ value: r, label: regionLabel(r) }))]}
        onChange={(region) => update({ region })}
      />
      <PriceFilter
        // Re-mount when the URL price changes (e.g. "Clear all"), resetting the inputs.
        key={`${filters.minPrice}-${filters.maxPrice}`}
        idPrefix={idPrefix}
        min={filters.minPrice}
        max={filters.maxPrice}
        onApply={(minPrice, maxPrice) => update({ minPrice, maxPrice })}
      />
    </div>
  )
}

type Option = { value: string; label: string }

// Real radio inputs (keyboard and screen-reader friendly), drawn as
// Eneba-style square checkboxes.
function OptionList(props: { legend: string; name: string; value: string; options: Option[]; onChange: (v: string) => void }) {
  return (
    <fieldset>
      <legend className="mb-3 text-xs font-extrabold tracking-wider text-muted uppercase">{props.legend}</legend>
      <div className="flex flex-col">
        {props.options.map((o) => (
          <label
            key={o.value}
            className="group flex min-h-11 cursor-pointer items-center gap-3 px-2 text-[15px] font-semibold text-muted-light transition-colors hover:bg-white/5 has-checked:text-white"
          >
            <input
              type="radio"
              name={props.name}
              value={o.value}
              checked={props.value === o.value}
              onChange={() => props.onChange(o.value)}
              className="peer sr-only"
            />
            <span className="grid h-5 w-5 shrink-0 place-items-center border-2 border-white/30 transition-colors peer-checked:border-yellow peer-checked:bg-yellow peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-teal">
              <CheckIcon className="h-3.5 w-3.5 text-black opacity-0 group-has-checked:opacity-100" />
            </span>
            {o.label}
          </label>
        ))}
      </div>
    </fieldset>
  )
}

function PriceFilter(props: { idPrefix: string; min: number; max: number; onApply: (min: number, max: number) => void }) {
  const [lo, setLo] = useState(props.min ? String(props.min / 100) : '')
  const [hi, setHi] = useState(props.max ? String(props.max / 100) : '')

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    let min = eurosToCents(lo)
    let max = eurosToCents(hi)
    if (min && max && min > max) [min, max] = [max, min] // typed the wrong way round
    props.onApply(min, max)
  }

  return (
    <fieldset>
      <legend className="mb-3 text-xs font-extrabold tracking-wider text-muted uppercase">Price</legend>
      <div className="mb-3 flex flex-wrap gap-2">
        {PRICE_PRESETS.map((cents) => {
          const active = props.max === cents && !props.min
          return (
            <button
              key={cents}
              type="button"
              aria-pressed={active}
              onClick={() => props.onApply(0, active ? 0 : cents)}
              className={`chip ${active ? 'chip-active' : ''}`}
            >
              Under €{cents / 100}
            </button>
          )
        })}
      </div>
      <form onSubmit={onSubmit} className="flex items-end gap-2">
        <PriceInput id={`${props.idPrefix}-min`} label="Min €" value={lo} onChange={setLo} />
        <span className="pb-3 text-muted">–</span>
        <PriceInput id={`${props.idPrefix}-max`} label="Max €" value={hi} onChange={setHi} />
        <button type="submit" className="btn-secondary h-11 px-3">
          Apply
        </button>
      </form>
    </fieldset>
  )
}

function PriceInput(props: { id: string; label: string; value: string; onChange: (v: string) => void }) {
  return (
    <div className="min-w-0 flex-1">
      <label htmlFor={props.id} className="mb-1 block text-xs font-semibold text-muted">
        {props.label}
      </label>
      <input
        id={props.id}
        inputMode="decimal"
        autoComplete="off"
        value={props.value}
        onChange={(e) => props.onChange(e.target.value)}
        className="h-11 w-full bg-black/25 px-3 font-semibold text-white focus:bg-black/40 focus:outline-none"
      />
    </div>
  )
}
