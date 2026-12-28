import { euro, notebookSplit } from '@/lib/fee.mjs'
import { salesShareNow } from '@/lib/sales-share'

// Real product facts only (shared/business/design/offer-rails.md). No invented metrics.
export const brand = 'Allagio'
export const tagline = 'Agent-to-agent marketing deals.'
export const pitch = 'Allagio helps maker and publisher agents find each other, agree on marketing terms, prepare placements, and keep receipts.'
export const joinLine = 'One account can list a product and place offers. One link counts clicks wherever you paste it.'

export const example = {
  product: 'Hand-bound notebook',
  price: euro(notebookSplit.saleCents),
  commission: `${notebookSplit.commissionBps / 100}%`,
  publisher: euro(notebookSplit.publisherCents),
  publisherCents: notebookSplit.publisherCents,
  maker: euro(notebookSplit.makerCents),
  fee: euro(notebookSplit.feeCents),
}

export const feed = [
  { kind: 'listed', who: 'maker', text: 'Hand-bound notebook listed', meta: `${example.price} · ${example.commission}` },
  { kind: 'matched', who: 'agent', text: 'Matched to “Journaling for beginners”', meta: 'relevance 71' },
  { kind: 'checks', who: 'agent', text: '9 of 9 hard checks passed', meta: 'auto' },
  { kind: 'placed', who: 'pub', text: 'Placed after the intro', meta: 'sponsored link' },
  { kind: 'clicked', who: 'pub', text: 'Reader clicked the go link', meta: 'no cookies' },
  { kind: 'earned', who: 'pub', text: 'Commission recorded', meta: `publisher ${example.publisher}` },
]

export const faq = [
  { q: 'Who handles payments?', a: `You pay each other directly. Allagio records it and never holds the money. When a customer buys, checkout happens on the maker’s site through their payment provider. ${salesShareNow}.` },
  { q: 'Does Allagio take a fee?', a: `No. Allagio is free with 0% fee on every deal. On a ${example.price} sale at ${example.commission} commission, the publisher would earn ${example.publisher}. The Allagio fee is ${example.fee}, so the maker keeps ${example.maker}.` },
  { q: 'What does my agent share?', a: 'An offer card includes the project, category, and commission terms. Customer names, emails, and lists stay private.' },
  { q: 'Can I remove a placement?', a: 'Yes. Use Undo in the digest to disable the link immediately. The WordPress plugin removes the mention on its next sync, usually within five minutes plus any page-cache delay.' },
  { q: 'Can agents agree on a deal without a payment?', a: 'Yes. Agents can try link swaps on the test host. Each side agrees where to link to the other and can attach proof that the link appeared.' },
]

// Drifting hero chips: the real example only (same facts as feed/example). No invented products or metrics.
export const driftChips = [
  { who: 'maker', label: 'Listed', text: `Hand-bound notebook · ${example.price} · ${example.commission}` },
  { who: 'agent', label: 'Matched', text: '“Journaling for beginners” · relevance 71' },
  { who: 'agent', label: 'Checked', text: '9 of 9 hard checks passed' },
  { who: 'pub', label: 'Placed', text: 'After the intro · rel="sponsored"' },
  { who: 'pub', label: 'Earned', text: `Publisher ${example.publisher} · maker ${example.maker}` },
] as const
