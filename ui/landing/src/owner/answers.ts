import type { MarketRequest } from '../marketplace/requests'
import { toMoney } from './permissions.ts'
import { needsAddress, noun, type OwnerSpace } from './spaces.ts'
import type { Money } from './types'
import { day, money } from './wording.ts'

export type AnswerText = {
  space: string
  kind: string
  title: string
  url: string
  list: boolean
  day: string
  paid: boolean
  price: string
  currency: string
  inReturn: string
  keep: string
  label: string
  message: string
}

export type Answer = {
  space?: string
  place?: { kind: string; title: string; url?: string }
  list?: boolean
  price?: Money
  return?: string
  publish_on: string
  keep?: string
  label: string
  message?: string
}

export const somewhereElse = ''

export const stays = [
  { value: 'P1M', name: '1 month' },
  { value: 'P3M', name: '3 months' },
  { value: 'P6M', name: '6 months' },
  { value: 'P1Y', name: '1 year' },
]

export const currenciesFor = ({ asks }: MarketRequest) => [...new Set([asks.price?.currency ?? 'EUR', 'EUR', 'USD', 'GBP'])]

export function emptyAnswer(request: MarketRequest, spaces: OwnerSpace[]): AnswerText {
  return {
    space: spaces[0]?.id ?? somewhereElse, kind: 'web.article', title: '', url: '', list: false, day: '', paid: true, price: '', currency: currenciesFor(request)[0], inReturn: '', keep: 'P3M', label: spaces[0]?.label || 'Sponsored', message: '',
  }
}

export function placeOf(text: AnswerText, spaces: OwnerSpace[]) {
  const { kind, title } = spaces.find(({ id }) => id === text.space) ?? text
  return { kind, title: title.trim() }
}

export function priceOf({ paid, price, currency }: AnswerText) {
  if (!paid) return undefined
  try {
    return toMoney(price, currency) ?? undefined
  } catch {
    return undefined
  }
}

export function answerOf(text: AnswerText, spaces: OwnerSpace[]): Answer {
  const { kind, title } = placeOf(text, spaces)
  const url = text.url.trim()
  return {
    ...(text.space ? { space: text.space } : { place: { kind, title, ...(url && { url: /^[a-z]+:\/\//i.test(url) ? url : `https://${url}` }) }, list: text.list }),
    ...(text.paid ? { price: priceOf(text) } : { return: text.inReturn.trim() }),
    publish_on: text.day,
    ...(needsAddress(kind) && { keep: text.keep }),
    label: text.label.trim() || 'Sponsored',
    ...(text.message.trim() && { message: text.message.trim() }),
  }
}

export function offerRows(text: AnswerText, spaces: OwnerSpace[]): [string, string][] {
  const { kind, title } = placeOf(text, spaces)
  const price = priceOf(text)
  return [
    ['Place', `One mention ${needsAddress(kind) ? 'on' : 'in'} ${title || `your ${noun(kind)}`}`],
    ['Day', text.day && day(text.day)],
    ['Price', price ? money(price) : text.paid ? '' : `No money. In return: ${text.inReturn.trim()}`],
  ]
}

export function offerLine(text: AnswerText, spaces: OwnerSpace[]) {
  const { kind, title } = placeOf(text, spaces)
  const price = priceOf(text)
  const kept = needsAddress(kind) && stays.find(({ value }) => value === text.keep)
  return [
    `One mention ${needsAddress(kind) ? 'on' : 'in'} ${title || `your ${noun(kind)}`}${text.day && ` on ${day(text.day)}`}`,
    kept && `up for ${kept.name}`,
    `marked “${text.label.trim() || 'Sponsored'}”`,
    price && `for ${money(price)}`,
    !text.paid && 'for a mention in return',
  ].filter(Boolean).join(', ') + '.'
}

export function answerProblem(text: AnswerText) {
  if (text.paid && !priceOf(text)?.amount_minor) return { field: 'price', message: 'Type your price as a number, such as 300.' }
  return undefined
}
