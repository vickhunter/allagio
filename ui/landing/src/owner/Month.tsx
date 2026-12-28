import { meterOf, monthName, total, type MonthMoney } from './month'
import type { Rules } from './permissions'
import type { Deal } from './types'
import { money } from './wording'
import styles from './Month.module.css'

function Spent({ spent, rules }: { spent: MonthMoney['spent']; rules: Rules }) {
  const meter = meterOf(spent, rules)
  return (
    <>
      {meter ? (
        <>
          <p className={styles.sum}><b>{money(meter.used)}</b> of {money(meter.limit)} used</p>
          <div className={styles.bar} aria-hidden="true"><div style={{ width: `${meter.percent}%` }} /></div>
          {meter.others.length > 0 && <p>Also agreed: {total(meter.others)}.</p>}
        </>
      ) : (
        <p className={styles.sum}>{spent.length > 0 ? <><b>{total(spent)}</b> agreed</> : 'You haven’t agreed to pay anything.'}</p>
      )}
      <p>
        {!meter && 'No monthly limit set here. '}
        {rules.max_per_deal && `${money(rules.max_per_deal)} at most for one deal. `}
        <a href="/owner/permissions">Change</a>
      </p>
    </>
  )
}

function Earned({ earned, rules }: { earned: MonthMoney['earned']; rules: Rules }) {
  return (
    <>
      <p className={styles.sum}>{earned.length > 0 ? <><b>{total(earned)}</b> earned</> : 'Nothing earned yet.'}</p>
      <p>
        It counts what you confirmed as received. {rules.min_price && `${money(rules.min_price)} at least for one mention. `}
        <a href="/owner/permissions">{rules.min_price ? 'Change' : 'Set your lowest price'}</a>
      </p>
    </>
  )
}

export function Month({ now, side, month, rules }: { now: Date; side?: Deal['side']; month?: MonthMoney; rules: Rules }) {
  if (!month) return <div><h2>{monthName(now)}</h2><p>This could not be loaded. <a href="/owner/permissions">See your limits</a></p></div>

  const earns = side === 'earning' || (!side && month.earned.length > 0)
  return (
    <div>
      <h2>{monthName(now)}</h2>
      {side !== 'earning' && <Spent spent={month.spent} rules={rules} />}
      {earns && <Earned earned={month.earned} rules={rules} />}
    </div>
  )
}
