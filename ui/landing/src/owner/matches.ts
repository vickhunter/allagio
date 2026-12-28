import { audienceRanges } from '../directory/client.mjs'
import { topicLabel } from './spaces.ts'
import type { AskFacts, Money } from './types'
import { counted, money, placeName } from './wording.ts'

export type Reason = { code: string; words?: string[]; kinds?: string[]; amount?: Money; size?: string }

export type Match = {
  id: string
  level: 'close' | 'near' | 'far'
  score: number
  title: string
  for: Reason[]
  against: Reason[]
  request?: AskFacts
  place?: { party: string; kind: string; topics?: string[]; languages?: string[]; audience?: string }
}

export type MatchGroup = {
  kind: 'request' | 'space'
  id: string
  owner_id: string
  title: string
  looked_at: number
  hidden: number
  matches: Match[]
}

export const levelNames: Record<Match['level'], string> = { close: 'Very close', near: 'Within reach', far: 'Far off' }

const quoted = (words: string[]) => new Intl.ListFormat('en-GB').format(words.map((word) => `“${word}”`))
const topics = (words: string[]) => new Intl.ListFormat('en-GB').format(words.map(topicLabel))
const oneOf = (kinds: string[]) => kinds.map(placeName).join(' or ')

type Say = (reason: Required<Reason>) => string

const aboutPlaces: Record<string, Say> = {
  words: ({ words }) => `It shares ${quoted(words)} with your request.`,
  kind: () => 'It’s the kind of place you want.',
  proved: () => 'Its owner proved that it’s theirs.',
  other_kind: ({ kinds }) => `You want ${oneOf(kinds)}.`,
  topics: ({ words }) => `Not on its list of subjects: ${topics(words)}.`,
  not_welcome: () => 'It isn’t open to paid mentions.',
  not_proved: () => 'Nobody has proved yet that it’s theirs.',
  no_audience: () => 'It doesn’t say how many people it reaches.',
}

const aboutRequests: Record<string, Say> = {
  words: ({ words }) => `It shares ${quoted(words)} with your place.`,
  kind: () => 'They want this kind of place.',
  price: ({ amount }) => `They name a price to discuss: ${money(amount)}.`,
  other_kind: ({ kinds }) => `They want ${oneOf(kinds)}.`,
  topics: ({ words }) => `Not on your place’s list of subjects: ${topics(words)}.`,
  not_welcome: () => 'Your place isn’t open to paid mentions.',
  no_price: () => 'They name no price.',
  below_lowest: ({ amount }) => `${money(amount)} is below your lowest price. Only you see this.`,
}

export function reasonsLine(kind: MatchGroup['kind'], reasons: Reason[]) {
  const say = kind === 'request' ? aboutPlaces : aboutRequests
  return reasons.flatMap((reason) => say[reason.code]?.(reason as Required<Reason>) ?? []).join(' ')
}

export function factsLine({ place, request }: Match) {
  if (place) {
    const reaches = place.audience && audienceRanges.get(place.audience)
    return `A mention in ${placeName(place.kind)}.${reaches ? ` It reaches ${reaches.toLowerCase()} people.` : ''}`
  }
  return [request?.looking_for, request?.gives && `In return: ${request.gives}`].filter(Boolean).join(' ')
}

export function agentLine(group: MatchGroup, match: Match) {
  const start = 'Read https://allagio.dev/llms.txt'
  if (match.place) return `${start}, then make an offer to ${match.id} for my request “${group.title}”. Show me the offer before you send it.`
  return `${start} and https://allagio.dev/v1/requests/${match.id}, then answer that request for “${group.title}”. Show me the offer before you send it.`
}

const allMatches = (groups: MatchGroup[]) => groups.flatMap(({ matches }) => matches)

export function matchesHeadline(groups: MatchGroup[]) {
  const found = allMatches(groups).length
  if (groups.length === 0) return 'Nothing to match yet.'
  if (found === 0) return 'No boat in sight yet.'
  return `${counted(found, 'boat')} could reach you.`
}

export function matchesNews(groups: MatchGroup[]) {
  const found = allMatches(groups)
  if (found.length === 0) return groups.length === 0 ? 'Nothing to match yet' : 'Nothing fits yet'
  const close = found.filter(({ level }) => level === 'close').length
  const fits = `${counted(found.length)} could fit`
  if (close === 0) return fits
  return `${fits}, ${counted(close).toLowerCase()} ${close === 1 ? 'is' : 'are'} very close`
}

export function lookedAt(groups: MatchGroup[]) {
  const most = (kind: MatchGroup['kind']) => Math.max(0, ...groups.filter((group) => group.kind === kind).map(({ looked_at: count }) => count))
  const looked = [
    groups.some(({ kind }) => kind === 'request') && counted(most('request'), 'place').toLowerCase(),
    groups.some(({ kind }) => kind === 'space') && counted(most('space'), 'request').toLowerCase(),
  ].filter((part): part is string => Boolean(part))
  return `Allagio compared ${new Intl.ListFormat('en-GB').format(looked)} from others with yours.`
}
