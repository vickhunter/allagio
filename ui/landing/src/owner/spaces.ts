import { audienceRanges } from '../directory/client.mjs'
import { categories, categoryLabelOf } from '../marketplace/categories.mjs'
import { languageLabel } from '../lib/languages.ts'
import type { Space } from './types'

export type SpaceText = {
  title: string
  kind: string
  url: string
  topics: string[]
  languages: string[]
  audience: string
  welcomes: string[]
  label: string
  house_rules: string
}

export type OwnerSpace = Omit<SpaceText, 'topics' | 'languages' | 'welcomes'> & {
  id: string
  owner_id?: string
  status: 'listed' | 'waiting' | 'withdrawn'
  withdrawn_at?: string
  verified?: string[]
  proof_line?: string
  version?: string
  topics?: string[]
  languages?: string[]
  welcomes?: string[]
}

export const writingKinds = [
  { value: 'web.article', name: 'Blog', text: 'Articles that anyone can open.' },
  { value: 'newsletter.issue', name: 'Newsletter', text: 'Issues you send by email.' },
]

export const commonTopics = ['ai-agents-automation', 'dev-tools', 'design', 'marketing-seo', 'productivity-notes', 'finance-invoicing', 'creator-tools', 'education-courses']
export const openTo = ['sponsored', 'swap']
export const mostTags = 5

export const emptySpace: SpaceText = { title: '', kind: 'web.article', url: '', topics: [], languages: [], audience: '', welcomes: ['sponsored'], label: 'Sponsored', house_rules: '' }

const dealNames: Record<string, string> = { sponsored: 'Paid mentions', swap: 'Swaps without money' }

const capital = (text: string) => text.charAt(0).toUpperCase() + text.slice(1)
const small = (text: string) => (/^.[a-z]/.test(text) ? text.charAt(0).toLowerCase() + text.slice(1) : text)
const together = (words: string[]) => new Intl.ListFormat('en-GB').format(words)

export const spaceName = (kind: string) => writingKinds.find(({ value }) => value === kind)?.name ?? 'Place'
export const noun = (kind: string) => spaceName(kind).toLowerCase()
export const needsAddress = (kind: string) => kind.startsWith('web.')
export const topicLabel = (slug: string) => categoryLabelOf(slug) || capital(slug.replace(/[.-]/g, ' '))
export const dealName = (kind: string) => dealNames[kind] ?? capital(kind.replace(/_/g, ' '))
export const openToLine = (welcomes: string[]) => together(welcomes.map((kind, index) => (index > 0 ? small(dealName(kind)) : dealName(kind))))
export const readersLine = (audience: string) => audienceRanges.get(audience) ?? ''

export function topicSlug(words: string) {
  const known = categories.find(({ label }) => label.toLowerCase() === words.trim().toLowerCase())
  return known?.slug ?? words.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '')
}

export function aboutLine({ kind, languages = [], topics = [] }: Pick<OwnerSpace, 'kind' | 'languages' | 'topics'>) {
  const written = languages.length > 0 ? ` in ${together(languages.map(languageLabel))}` : ''
  const about = topics.length > 0 ? `${written && ','} about ${together(topics.map((topic) => small(topicLabel(topic))))}` : ''
  return `${spaceName(kind)}${written}${about}`
}

export function textOf(space: OwnerSpace): SpaceText {
  const { title, kind, url, topics = [], languages = [], audience, welcomes = [], label, house_rules: rules } = space
  return { title, kind, url: url ?? '', topics, languages, audience: audience ?? '', welcomes, label: label || 'Sponsored', house_rules: rules ?? '' }
}

export function textOfAsked({ title = '', kind = '', locator = '', topics = [], languages = [], audience, accepts = [], disclosure, house_rules: rules = '' }: Space): SpaceText {
  return { title, kind, url: locator, topics, languages, audience: audience?.size ?? '', welcomes: accepts, label: disclosure?.label ?? '', house_rules: rules }
}

export function readyToSend(text: SpaceText): SpaceText {
  const url = text.url.trim()
  return { ...text, title: text.title.trim(), url: url && !/^[a-z]+:\/\//i.test(url) ? `https://${url}` : url, label: text.label.trim() || emptySpace.label, house_rules: text.house_rules.trim() }
}

function isAddress(url: string) {
  if (!URL.canParse(url)) return false
  const { protocol, hostname, username } = new URL(url)
  return protocol === 'https:' && hostname.includes('.') && !username
}

export function formProblem({ url }: SpaceText) {
  return url && !isAddress(url) ? { field: 'url', message: 'That isn’t a full web address. It looks like https://your-blog.com.' } : undefined
}

export function spacePath({ id, owner_id: owner }: OwnerSpace, action = '') {
  return `/spaces/${encodeURIComponent(id)}${action}${owner ? `?${new URLSearchParams({ owner_id: owner })}` : ''}`
}

export const spacePage = (space: OwnerSpace) => `/owner${spacePath(space).replace('owner_id=', 'owner=')}`

export type SpaceState = 'waiting' | 'withdrawn' | 'unproved' | 'listed'

export function spaceState({ status, verified = [], proof_line: line }: OwnerSpace): SpaceState {
  if (status !== 'listed') return status
  return line && verified.length === 0 ? 'unproved' : 'listed'
}

export function spacesNews(spaces: OwnerSpace[]) {
  const listed = spaces.filter(({ status }) => status === 'listed').length
  if (listed > 0) return `${listed} listed`
  return spaces.length > 0 ? 'Nothing listed now' : 'List your blog or newsletter'
}

export const waitingFirst = (spaces: OwnerSpace[]) => spaces.toSorted((a, b) => Number(b.status === 'waiting') - Number(a.status === 'waiting'))

const counts = ['', 'One', 'Two', 'Three', 'Four', 'Five']

export function listHeadline(spaces: OwnerSpace[]) {
  const waiting = spaces.filter(({ status }) => status === 'waiting').length
  const listed = spaces.filter(({ status }) => status === 'listed').length
  if (waiting === 1) return { headline: 'One listing waits for your yes.', text: 'Your agent wrote it. Sponsors don’t see it until you’ve looked.' }
  if (waiting > 1) return { headline: `${counts[waiting] ?? waiting} listings wait for your yes.`, text: 'Your agent wrote them. Sponsors don’t see them until you’ve looked.' }
  if (listed === 0) return { headline: 'Sponsors can’t find you now.', text: 'Your deals go on. List a place, and sponsors can find it again.' }
  return { headline: `Sponsors can find ${listed === 1 ? 'one' : (counts[listed] ?? String(listed)).toLowerCase()} of your places.`, text: 'They see what each one is about. They don’t see your name or the web address.' }
}
