import { useId, type ComponentProps, type ReactNode } from 'react'
import styles from './FormParts.module.css'

export type FieldProblem = { field: string; message: string }

type Described = { id: string; name: string; 'aria-invalid'?: true; 'aria-describedby'?: string }
type FieldProps = { name: string; label: string; hint?: string; problem?: FieldProblem; children: (described: Described) => ReactNode }

export function Field({ name, label, hint, problem, children }: FieldProps) {
  const id = useId()
  const wrong = problem?.field === name ? problem.message : ''
  const about = [wrong && `${id}-problem`, hint && `${id}-hint`].filter(Boolean).join(' ')
  return (
    <div className={styles.field}>
      <label htmlFor={id}>{label}</label>
      {children({ id, name, 'aria-invalid': wrong ? true : undefined, 'aria-describedby': about || undefined })}
      {wrong && <p id={`${id}-problem`} className={styles.wrong}>{wrong}</p>}
      {hint && <p id={`${id}-hint`} className={styles.hint}>{hint}</p>}
    </div>
  )
}

type TextFieldProps = Omit<FieldProps, 'children'> & Omit<ComponentProps<'input'>, 'name' | 'onChange'> & { value: string; onChange: (value: string) => void }

export function TextField({ name, label, hint, problem, onChange, ...input }: TextFieldProps) {
  return (
    <Field name={name} label={label} hint={hint} problem={problem}>
      {(described) => <input {...input} {...described} onChange={({ target }) => onChange(target.value)} />}
    </Field>
  )
}

type ChipsProps = {
  name: string
  legend: string
  values: string[]
  chosen: string[]
  label: (value: string) => string
  problem?: FieldProblem
  most?: number
  onChange: (values: string[]) => void
  children?: ReactNode
}

export function Chips({ name, legend, values, chosen, label, problem, most = Infinity, onChange, children }: ChipsProps) {
  const id = useId()
  const wrong = problem?.field === name ? problem.message : ''
  return (
    <fieldset className={styles.chips} aria-describedby={wrong ? id : undefined}>
      <legend>{legend}</legend>
      {[...new Set([...values, ...chosen])].map((value) => {
        const checked = chosen.includes(value)
        return (
          <label key={value}>
            <input
              type="checkbox"
              name={name}
              checked={checked}
              disabled={!checked && chosen.length >= most}
              aria-invalid={wrong ? true : undefined}
              onChange={() => onChange(checked ? chosen.filter((other) => other !== value) : [...chosen, value])}
            />
            {label(value)}
          </label>
        )
      })}
      {children}
      {wrong && <p id={id} className={styles.wrong}>{wrong}</p>}
    </fieldset>
  )
}

export type Card = { value: string; name: string; text: string }

export function Cards({ name, legend, cards, chosen, onChange }: { name: string; legend: string; cards: Card[]; chosen: string; onChange: (value: string) => void }) {
  return (
    <fieldset className={styles.cards}>
      <legend>{legend}</legend>
      {cards.map((card) => (
        <label key={card.value}>
          <input type="radio" name={name} checked={card.value === chosen} onChange={() => onChange(card.value)} />
          <b>{card.name}</b>
          <span>{card.text}</span>
        </label>
      ))}
    </fieldset>
  )
}

export function Facts({ facts }: { facts: [string, string][] }) {
  return (
    <dl className={styles.facts}>
      {facts.map(([name, value]) => value && <div key={name}><dt>{name}</dt><dd>{value}</dd></div>)}
    </dl>
  )
}
