import { ButtonLink } from '@/overnight/ButtonLink'
import { Scene } from '@/overnight/Scene'
import { routes } from '@/overnight/routes'
import type { Plan } from '@/start/plan.mjs'
import styles from './NeedStep.module.css'

const goals: { id: Plan['goal']; name: string; detail: string }[] = [
  { id: 'customers', name: 'Get customers', detail: 'I made something and want people to find it.' },
  { id: 'earn', name: 'Earn from my content', detail: 'I write a blog or newsletter, or post on Instagram or YouTube.' },
  { id: 'trade', name: 'Trade a mention', detail: 'No budget. I show them, they mention me. Planned.' },
]

type NeedStepProps = { plan: Plan; onChange: (changes: Partial<Plan>) => void }

export function NeedStep({ plan, onChange }: NeedStepProps) {
  return (
    <div className={styles.step}>
      <Scene />
      <div className={styles.content}>
        <h1>Good evening. What do you need?</h1>
        <div className={styles.goals} role="radiogroup" aria-label="What you need">
          {goals.map(({ id, name, detail }) => (
            <label key={id} className={styles[id]}>
              <input type="radio" name="goal" checked={plan.goal === id} onChange={() => onChange({ goal: id })} />
              <b>{name}</b>
              <span>{detail}</span>
            </label>
          ))}
        </div>
        {plan.goal === 'trade' ? (
          <p className={styles.planned} role="status">
            <b>You can’t trade a mention yet.</b> We are building it. Until then, start with one of the other two. <a href={routes.trade}>See how a trade will go</a>
          </p>
        ) : (
          <>
            <div className={styles.address}>
              <label>
                <span>{plan.goal === 'customers' ? 'Your app’s address' : 'Your blog, newsletter or Instagram'}</span>
                <input
                  type="text"
                  inputMode="url"
                  autoCapitalize="none"
                  spellCheck={false}
                  placeholder={plan.goal === 'customers' ? 'yourapp.com' : 'yourblog.com'}
                  value={plan.address}
                  onChange={(event) => onChange({ address: event.target.value })}
                />
              </label>
              <ButtonLink href="#limits" track="start_need" tone="ink" primary>Next</ButtonLink>
            </div>
            <p className={styles.note}>Doing both? Start with one. You can add the other later.</p>
          </>
        )}
      </div>
    </div>
  )
}
