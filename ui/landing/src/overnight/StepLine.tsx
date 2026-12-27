import styles from './StepLine.module.css'

type StepLineProps = {
  title: string
  steps: { name: string; detail: string }[]
  note: string
}

export function StepLine({ title, steps, note }: StepLineProps) {
  return (
    <section id="how" className={styles.band}>
      <h2>{title}</h2>
      <ol>
        {steps.map(({ name, detail }) => <li key={name}><h3>{name}</h3><p>{detail}</p></li>)}
      </ol>
      <p className={styles.note}>{note}</p>
    </section>
  )
}
