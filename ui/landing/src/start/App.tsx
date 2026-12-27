import { useState } from 'react'
import { SkipLink } from '@/overnight/SkipLink'
import { startingPlan, type Plan } from '@/start/plan.mjs'
import { ConnectStep } from './ConnectStep'
import { LimitsStep } from './LimitsStep'
import { NeedStep } from './NeedStep'
import { StepBar } from './StepBar'
import { TradeStep } from './TradeStep'
import { useStep } from './useStep'
import styles from './App.module.css'

function planInAddress(): Plan {
  const goal = new URLSearchParams(location.search).get('goal')
  return goal === 'trade' || goal === 'earn' ? { ...startingPlan, goal } : startingPlan
}

export function App() {
  const [plan, setPlan] = useState<Plan>(planInAddress)
  const step = useStep()
  const change = (changes: Partial<Plan>) => setPlan((current) => ({ ...current, ...changes }))

  return (
    <div className={step === 'connect' ? `${styles.page} ${styles.night}` : styles.page}>
      <SkipLink />
      <StepBar current={step} goal={plan.goal} />
      <main id="main">
        {step === 'need' && <NeedStep plan={plan} onChange={change} />}
        {step === 'limits' && plan.goal === 'trade' && <TradeStep plan={plan} onChange={change} />}
        {step === 'limits' && plan.goal !== 'trade' && <LimitsStep plan={plan} onChange={change} />}
        {step === 'connect' && <ConnectStep plan={plan} />}
      </main>
    </div>
  )
}
