import type { ReactNode } from 'react'
import { audienceRanges } from '@/directory/client.mjs'
import { categorySlugs, groupLabel } from '@/directory/EntryLine'
import type { DirectoryKind } from '@/directory/types'
import { commonLanguages, languageLabel } from '@/lib/languages'
import type { EntryText } from './listing'
import styles from './ListingPage.module.css'

type FormProps = {
  kind: DirectoryKind
  text: EntryText
  onChange: (changes: Partial<EntryText>) => void
  onSubmit: () => void
  children: ReactNode
}

type TextKey = 'name' | 'summary' | 'website'

const mostWishes = 5
const wishFields: { key: 'welcomes' | 'refuses'; label: string }[] = [
  { key: 'welcomes', label: 'What you like to mention, one per line (optional)' },
  { key: 'refuses', label: 'What you never mention, one per line (optional)' },
]

type ChoicesProps = {
  legend: string
  values: string[]
  chosen: string[]
  most: number
  label: (value: string) => string
  onChange: (values: string[]) => void
}

function Choices({ legend, values, chosen, most, label, onChange }: ChoicesProps) {
  const options = [...new Set([...values, ...chosen])].sort((a, b) => label(a).localeCompare(label(b)))
  return (
    <fieldset className={styles.choices}>
      <legend>{legend}</legend>
      {options.map((option) => {
        const checked = chosen.includes(option)
        return (
          <label key={option}>
            <input
              type="checkbox"
              checked={checked}
              disabled={!checked && chosen.length >= most}
              onChange={() => onChange(checked ? chosen.filter((value) => value !== option) : [...chosen, option])}
            />
            {label(option)}
          </label>
        )
      })}
    </fieldset>
  )
}

export function EntryForm({ kind, text, onChange, onSubmit, children }: FormProps) {
  const field = (key: TextKey, label: string, limits: { maxLength: number; required?: boolean; type?: string; pattern?: string }) => (
    <label key={key} className={styles.field}>
      <span>{label}</span>
      <input {...limits} value={text[key] ?? ''} onChange={({ target }) => onChange({ [key]: target.value })} />
    </label>
  )
  return (
    <form className={styles.form} onSubmit={(event) => { event.preventDefault(); onSubmit() }}>
      {field('name', 'Public name', { maxLength: 80, required: true })}
      {field('summary', kind === 'maker' ? 'What you make, in one sentence' : 'What you publish, in one sentence', { maxLength: 200, required: true })}
      {field('website', 'Website, starting with https://', { maxLength: 200, required: true, type: 'url', pattern: 'https://.*' })}
      <Choices legend={kind === 'maker' ? 'Category, three at most' : 'Subject, three at most'} values={categorySlugs} chosen={text.groups} most={3} label={groupLabel} onChange={(groups) => onChange({ groups })} />
      <Choices legend="Languages, five at most" values={commonLanguages} chosen={text.languages} most={5} label={languageLabel} onChange={(languages) => onChange({ languages })} />
      {kind === 'publisher' && (
        <>
          <label className={styles.field}>
            <span>Readers a month</span>
            <select required value={text.audience ?? ''} onChange={({ target }) => onChange({ audience: target.value })}>
              <option value="" disabled>Choose a range</option>
              {[...audienceRanges].map(([size, range]) => <option key={size} value={size}>{range}</option>)}
            </select>
          </label>
          {wishFields.map(({ key, label }) => (
            <label key={key} className={styles.field}>
              <span>{label}</span>
              <textarea rows={3} value={(text[key] ?? []).join('\n')} onChange={({ target }) => onChange({ [key]: target.value.split('\n').slice(0, mostWishes) })} />
            </label>
          ))}
        </>
      )}
      {children}
    </form>
  )
}
