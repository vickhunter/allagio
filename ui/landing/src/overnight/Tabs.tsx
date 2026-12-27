import styles from './Tabs.module.css'

type TabsProps = {
  label: string
  options: { id: string; name: string }[]
  selected: string
  onSelect: (id: string) => void
  ground?: 'white' | 'day'
}

export function Tabs({ label, options, selected, onSelect, ground = 'white' }: TabsProps) {
  return (
    <div className={`${styles.tabs} ${styles[ground]}`} role="radiogroup" aria-label={label}>
      {options.map(({ id, name }) => (
        <label key={id}>
          <input type="radio" name={label} checked={id === selected} onChange={() => onSelect(id)} />
          {name}
        </label>
      ))}
    </div>
  )
}
