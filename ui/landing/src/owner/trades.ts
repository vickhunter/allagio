import type { Money } from './types'

export type TradePlacement = {
  obligation: string
  title: string
  text: string
  url: string
  state: 'planned' | 'late' | 'done' | 'live' | 'removed' | 'not_settled' | 'stopped'
  due_at: string
  started_at: string | null
  ends_at: string | null
  seen_at: string | null
  proof_url?: string
  opens: number
}

export type TradeSide = {
  party: string
  name: string
  gives: 'slot' | 'mention'
  missing?: 'late' | 'removed' | 'emptied' | 'not_seen'
  paused_at: string | null
  value: Money | null
  placements: TradePlacement[]
}

export type TradeAction = 'pause' | 'resume' | 'extend' | 'end'

export type Trade = {
  id: string
  owner_id?: string
  title: string
  state: 'waiting' | 'running' | 'missing' | 'paused' | 'disputed' | 'ended'
  label: string
  started_at: string | null
  ended_at: string | null
  you: TradeSide
  partner: TradeSide
  actions: TradeAction[]
}

export type Slot = { id: string; name: string; listed: boolean; empty: boolean; loaded_at: string | null; showing: { deal_id: string; title: string } | null }

const numbers = ['None', 'One', 'Two', 'Three', 'Four', 'Five', 'Six']
const spelled = (count: number) => numbers[count] ?? String(count)
const shortDay = (value: string) => new Date(value).toLocaleDateString('en-GB', { day: 'numeric', month: 'long' })
const isDelivered = ({ placements }: TradeSide) => placements.length > 0 && placements.every(({ state }) => state === 'done')

export const partnerName = ({ name }: TradeSide) => name || 'Your partner'

export function ratioHeadline({ you, partner }: Pick<Trade, 'you' | 'partner'>, paid: boolean) {
  return `${spelled(you.placements.length)} for ${spelled(partner.placements.length).toLowerCase()}${paid ? '.' : ', and no money.'}`
}

const partnerMissing: Record<NonNullable<TradeSide['missing']>, string> = {
  late: 'You kept your side. They haven’t yet.',
  removed: 'Their side is gone.',
  emptied: 'They emptied the spot with your card.',
  not_seen: 'Your card hasn’t been on screen for a week.',
}

const yourMissing: Record<NonNullable<TradeSide['missing']>, { headline: string; detail: string }> = {
  late: { headline: 'Your side is late.', detail: 'Publish what you promised, then tell your agent to report it with the link.' },
  removed: { headline: 'Your side is gone.', detail: 'Allagio looked again and didn’t find it. Put it back, then tell your agent to report it with the link.' },
  emptied: { headline: 'Your spot is empty.', detail: 'Their card should be in it. After a day this counts as taking it down. You can fill it again in Permissions.' },
  not_seen: { headline: 'Their card hasn’t been on screen for a week.', detail: 'Check that the spot is still in your app, on a page people open.' },
}

export function tradeNews({ state, you, partner, ended_at: endedAt }: Trade): { headline: string; detail: string } {
  if (state === 'ended') {
    const when = endedAt ? ` on ${shortDay(endedAt)}` : ''
    return isDelivered(you) && isDelivered(partner)
      ? { headline: 'You both did it.', detail: `The trade ended${when}. Neither side owes anything.` }
      : { headline: 'This trade is over.', detail: `It ended${when} before both sides were done. Neither side owes anything.` }
  }
  if (state === 'paused') {
    return you.paused_at
      ? { headline: 'Your side is paused.', detail: 'Your dates stand still. It starts again by itself when theirs is found.' }
      : { headline: 'They paused their side.', detail: you.missing ? yourMissing[you.missing].detail : 'It starts again when your side is found.' }
  }
  if (state === 'missing') {
    if (partner.missing && you.missing) return { headline: 'Something is missing on both sides.', detail: yourMissing[you.missing].detail }
    if (partner.missing) return { headline: partnerMissing[partner.missing], detail: 'Allagio looked, and looks again every day.' }
    if (you.missing) return yourMissing[you.missing]
  }
  if (state === 'disputed') return { headline: 'One side says something is wrong.', detail: 'Below you see what each side promised, and what Allagio found.' }
  return { headline: 'The trade is on.', detail: 'Allagio checks both sides, and asks you only if one goes missing.' }
}

export function placementNews({ state, due_at: due, started_at: started, ends_at: ends }: TradePlacement) {
  const period = started && ends ? `${shortDay(started)} to ${shortDay(ends)}` : started ? `Since ${shortDay(started)}` : ''
  if (state === 'done') return `Done and checked${period && `. ${period}`}`
  if (state === 'live') return `Up and checked${period && `. ${period}`}`
  if (state === 'late') return `Was due by ${shortDay(due)}`
  if (state === 'removed') return 'Taken down'
  if (state === 'not_settled') return 'Not settled'
  if (state === 'stopped') return 'Stopped with the trade'
  return `Due by ${shortDay(due)}`
}

export const opened = ({ placements }: TradeSide) => placements.reduce((total, { opens }) => total + opens, 0)

export function openedNews({ gives }: TradeSide, yours: boolean) {
  if (gives === 'slot') return yours ? 'times their card was opened from your app' : 'times your card was opened from their app'
  return yours ? 'times their link was opened from your page' : 'times your link was opened from their page'
}

type ActionWords = { name: string; detail: string }

export function actionWords(action: TradeAction, { you }: Pick<Trade, 'you'>): ActionWords {
  const slot = you.gives === 'slot'
  if (action === 'pause') return slot
    ? { name: 'Pause their card', detail: 'Your spot goes empty. It fills again when their side is found.' }
    : { name: 'Pause my side', detail: 'Your dates stand still until their side is found.' }
  if (action === 'resume') return slot
    ? { name: 'Show their card again', detail: 'Your spot fills again, even though their side is still missing.' }
    : { name: 'Start my side again', detail: 'Your dates count again, even though their side is still missing.' }
  if (action === 'extend') return { name: 'Give them a week', detail: 'Your side carries on. Their new date goes on the record.' }
  return { name: 'End the trade', detail: slot ? 'Their card comes down now, and neither side owes anything.' : 'Neither side owes anything from now on.' }
}

export const needsYou = ({ state, you, partner }: Trade) => Boolean(you.missing && ['missing', 'paused'].includes(state)) || Boolean(partner.missing && state === 'missing')
