import assert from 'node:assert/strict'
import test from 'node:test'
import { previewView } from '../home/preview-contract.mjs'
import { noOfferLine } from './copy.mjs'

test('syndication fail still 200, card_source none', () => {
  const view = previewView('x', 200, {
    channel: 'x',
    demo: true,
    url: 'https://x.com/jack/status/20',
    author: 'jack',
    text: 'just setting up my twttr',
    card_source: 'none',
    card_author: null,
    media: [],
    post_url: null,
    offer: null,
  })
  assert.equal(view.kind, 'card')
  assert.equal(view.card.offer, null)
  assert.equal(view.card.x.cardSource, 'none')
  assert.equal(view.card.x.media.length, 0)
  assert.equal(view.card.x.avatarUrl, null)
  assert.equal(view.card.x.handle, null)
  assert.equal(view.lines.includes('just setting up my twttr'), true)
  assert.equal(noOfferLine, 'No offer for this post yet.')
  assert.equal(view.lines.includes('No offer for this post yet.'), false)
})
