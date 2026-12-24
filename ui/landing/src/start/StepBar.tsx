import { Logo } from '@/overnight/Logo'
import type { Plan } from '@/start/plan.mjs'
import { steps, type Step } from './useStep'
import styles from './StepBar.module.css'

export function StepBar({ current, goal }: { current: Step; goal: Plan['goal'] }) {
  const names: Record<Step, string> = {
    need: 'What you need',
    limits: goal === 'earn' ? 'Your terms' : 'Your limits',
    connect: 'Connect',
  }
  const reached = steps.indexOf(current)
  return (
    <header className={styles.bar}>
      <Logo />
      <nav aria-label="Steps">
        <ol>
          {steps.map((step, index) => (
            <li key={step} className={index <= reached ? styles.reached : undefined}>
              {goal === 'trade' && step !== current
                ? <span>{names[step]}</span>
                : <a href={`#${step}`} aria-current={step === current ? 'step' : undefined}>{names[step]}</a>}
            </li>
          ))}
        </ol>
      </nav>
    </header>
  )
}
