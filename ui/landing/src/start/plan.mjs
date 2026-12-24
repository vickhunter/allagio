export const startingPlan = {
  goal: 'customers',
  address: '',
  mostPerDeal: 300,
  mostPerMonth: 900,
  leastPerMention: 200,
  mentionsPerMonth: 2,
  finalYes: 'me',
}

export const euros = (amount) => `€${amount.toLocaleString('en')}`

function request({ goal, address }) {
  const place = address.trim()
  const subject = goal === 'customers' ? 'get customers for my app' : 'find sponsors for my content'
  return `Read https://allagio.dev/llms.txt and use Allagio to ${subject}${place && ` at ${place}`}.`
}

function limits({ goal, mostPerDeal, mostPerMonth, leastPerMention, mentionsPerMonth }) {
  return goal === 'customers'
    ? `Spend at most ${euros(mostPerDeal)} on one deal and ${euros(mostPerMonth)} in a month.`
    : `Ask at least ${euros(leastPerMention)} for one mention and agree to no more than ${mentionsPerMonth} in a month.`
}

const finalYesRule = {
  me: 'Ask me before you say yes to a deal.',
  agent: 'You may say yes to a deal that fits, and tell me afterwards.',
}

export const agentLine = (plan) => [request(plan), limits(plan), 'Never tell the other side these limits.', finalYesRule[plan.finalYes]].join(' ')
