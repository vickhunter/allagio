import { Boat } from '@/overnight/Boat'
import { ButtonLink } from '@/overnight/ButtonLink'
import { euros, type Plan } from '@/start/plan.mjs'
import styles from './LimitsStep.module.css'

type SliderProps = {
  name: string
  value: number
  min: number
  max: number
  step: number
  format?: (value: number) => string
  onChange: (value: number) => void
}

function Slider({ name, value, min, max, step, format = String, onChange }: SliderProps) {
  return (
    <label>
      <span>{name}</span>
      <output>{format(value)}</output>
      <input type="range" aria-label={name} aria-valuetext={format(value)} {...{ min, max, step, value }} onChange={(event) => onChange(event.target.valueAsNumber)} />
    </label>
  )
}

type LimitsStepProps = { plan: Plan; onChange: (changes: Partial<Plan>) => void }

export function LimitsStep({ plan, onChange }: LimitsStepProps) {
  const earning = plan.goal === 'earn'
  const deciders = [
    { id: 'me', name: 'I do', detail: 'Your agent bargains, then asks you.' },
    { id: 'agent', name: earning ? 'My agent, inside these terms' : 'My agent, inside these limits', detail: 'You read about it afterwards.' },
  ] as const

  return (
    <div className={styles.step}>
      <div className={styles.columns}>
        <div>
          <h1>{earning ? 'What is a mention worth to you?' : 'How far may your agent go?'}</h1>
          <div className={styles.sliders}>
            {earning ? (
              <>
                <Slider name="Least for one mention" min={50} max={1000} step={10} format={euros} value={plan.leastPerMention} onChange={(leastPerMention) => onChange({ leastPerMention })} />
                <Slider name="Most sponsors in a month" min={1} max={8} step={1} value={plan.mentionsPerMonth} onChange={(mentionsPerMonth) => onChange({ mentionsPerMonth })} />
              </>
            ) : (
              <>
                <Slider name="Most for one deal" min={50} max={1000} step={10} format={euros} value={plan.mostPerDeal} onChange={(mostPerDeal) => onChange({ mostPerDeal, mostPerMonth: Math.max(mostPerDeal, plan.mostPerMonth) })} />
                <Slider name="Most in a month" min={50} max={3000} step={50} format={euros} value={plan.mostPerMonth} onChange={(mostPerMonth) => onChange({ mostPerMonth, mostPerDeal: Math.min(mostPerMonth, plan.mostPerDeal) })} />
              </>
            )}
          </div>
          <h2 id="final-yes">Who says the final yes?</h2>
          <div className={styles.deciders} role="radiogroup" aria-labelledby="final-yes">
            {deciders.map(({ id, name, detail }) => (
              <label key={id}>
                <input type="radio" name="final-yes" checked={plan.finalYes === id} onChange={() => onChange({ finalYes: id })} />
                <b>{name}</b>
                {detail}
              </label>
            ))}
          </div>
        </div>
        <div className={styles.boat}>
          <Boat side="yours" speaker="What your agent carries">
            {earning
              ? <>At least <b>{euros(plan.leastPerMention)}</b> for a mention. No more than <b>{plan.mentionsPerMonth}</b> a month.</>
              : <>Up to <b>{euros(plan.mostPerDeal)}</b> for one deal and <b>{euros(plan.mostPerMonth)}</b> a month.</>}
            {plan.finalYes === 'me' ? ' Ask before saying yes.' : ' Say yes if it fits.'}
          </Boat>
        </div>
      </div>
      <div className={styles.water}>
        <ButtonLink href="#connect" track="start_limits" primary>Next</ButtonLink>
        <p>{earning ? 'Your agent keeps your minimum to itself.' : 'Your agent keeps these limits to itself.'}</p>
      </div>
    </div>
  )
}
