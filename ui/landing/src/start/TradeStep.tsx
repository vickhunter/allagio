import { ButtonLink } from '@/overnight/ButtonLink'
import { TradePair } from '@/overnight/TradePair'
import type { Plan } from '@/start/plan.mjs'
import styles from './TradeStep.module.css'

const gifts: { id: Plan['gives']; name: string; detail: string; asks: string }[] = [
  { id: 'spot', name: 'A spot in my app', detail: 'You want an article that mentions your app. Your coding agent adds the spot once.', asks: 'The most of their articles you’ll show for one mention' },
  { id: 'mention', name: 'A mention in my article', detail: 'You want your articles shown in an app. You write and publish the article yourself.', asks: 'The fewest of your articles they must show for one mention' },
]
const ratios = [1, 2, 3]
const spelled = ['', 'one', 'two', 'three']

type TradeStepProps = { plan: Plan; onChange: (changes: Partial<Plan>) => void }

export function TradeStep({ plan: { gives, piecesPerMention }, onChange }: TradeStepProps) {
  const pieces = `${spelled[piecesPerMention]} ${piecesPerMention === 1 ? 'article' : 'articles'}`
  const { asks } = gifts.find(({ id }) => id === gives) ?? gifts[0]
  return (
    <div className={styles.step}>
      <h1>What will you trade?</h1>
      <h2 id="you-give">You give</h2>
      <div className={styles.gifts} role="radiogroup" aria-labelledby="you-give">
        {gifts.map(({ id, name, detail }) => (
          <label key={id}>
            <input type="radio" name="gives" checked={gives === id} onChange={() => onChange({ gives: id })} />
            <b>{name}</b>
            {detail}
          </label>
        ))}
      </div>
      <h2 id="ratio">{asks}</h2>
      <div className={styles.ratios} role="radiogroup" aria-labelledby="ratio">
        {ratios.map((count) => (
          <label key={count}>
            <input type="radio" name="ratio" checked={piecesPerMention === count} onChange={() => onChange({ piecesPerMention: count })} />
            {count} for 1
          </label>
        ))}
      </div>
      <div className={styles.next}>
        <p>
          <b>Your agent will look for</b>{' '}
          {gives === 'spot'
            ? `an article that mentions your app, for up to ${pieces} of theirs shown in your app.`
            : `an app that shows at least ${pieces} of yours, for a mention in one of your articles.`}
          {' '}No money. Both sides are marked as advertising.
        </p>
        <ButtonLink href="#connect" track="start_trade" tone="ink" primary>Next</ButtonLink>
      </div>
      <h2>How it looks</h2>
      <p className={styles.invented}>Tidy Ledger and Freelance Contracts are made up. Anyone can close the card, and you can empty the spot at any moment.</p>
      <TradePair />
    </div>
  )
}
