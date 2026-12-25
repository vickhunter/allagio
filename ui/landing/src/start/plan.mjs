export const startingPlan = {
  goal: 'customers',
  address: '',
  mostPerDeal: 300,
  mostPerMonth: 900,
  leastPerMention: 200,
  mentionsPerMonth: 2,
  finalYes: 'me',
  gives: 'spot',
  piecesPerMention: 2,
}

export const euros = (amount) => `€${amount.toLocaleString('en')}`

const subjects = { customers: 'get customers for my app', earn: 'find sponsors for my content' }
const tradeSubjects = { spot: 'trade a mention for my app', mention: 'trade a mention in my blog' }

function request({ goal, gives, address }) {
  const place = address.trim()
  const subject = goal === 'trade' ? tradeSubjects[gives] : subjects[goal]
  return `Read https://allagio.dev/llms.txt and use Allagio to ${subject}${place && ` at ${place}`}.`
}

const articles = (count) => (count === 1 ? 'one article' : `${count} articles`)

function tradeTerms({ gives, piecesPerMention }) {
  return gives === 'spot'
    ? `Show at most ${articles(piecesPerMention)} of theirs in a spot in my app, for one article that mentions my app.`
    : `Mention an app in one article of mine, for a spot in that app that shows at least ${articles(piecesPerMention)} of mine.`
}

function limits(plan) {
  const { goal, mostPerDeal, mostPerMonth, leastPerMention, mentionsPerMonth } = plan
  if (goal === 'trade') return `${tradeTerms(plan)} No money.`
  return goal === 'customers'
    ? `Spend at most ${euros(mostPerDeal)} on one deal and ${euros(mostPerMonth)} in a month.`
    : `Ask at least ${euros(leastPerMention)} for one mention and agree to no more than ${mentionsPerMonth} in a month.`
}

const finalYesRule = {
  me: 'Ask me before you say yes to a deal.',
  agent: 'You may say yes to a deal that fits, and tell me afterwards.',
}

export const agentLine = (plan) => [request(plan), limits(plan), 'Never tell the other side these limits.', finalYesRule[plan.goal === 'trade' ? 'me' : plan.finalYes]].join(' ')
