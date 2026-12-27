import styles from './Questions.module.css'

type QuestionsProps = {
  title: string
  items: { question: string; answer: string }[]
  ground?: 'gold' | 'dusk'
}

export function Questions({ title, items, ground = 'gold' }: QuestionsProps) {
  return (
    <section id="faq" className={`${styles.band} ${styles[ground]}`}>
      <h2>{title}</h2>
      <div>
        {items.map(({ question, answer }) => (
          <details key={question}>
            <summary>{question}</summary>
            <p>{answer}</p>
          </details>
        ))}
      </div>
    </section>
  )
}
