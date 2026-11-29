import assert from 'node:assert/strict'
import test from 'node:test'
import { catalogFixtureRows } from './fixtures.mjs'
import { catalogFromRows, loadCatalog } from './catalog.mjs'
import {
  adaptOffer, adaptOffers, agentLine, makerVerifyReturn, offersUrl, renderedCopy, sortOffers,
  trustFromSearch, unverifiedTag,
} from './trust.mjs'

const sampleVerified = {
  offer_id: 'fix_verified_sample',
  product_name: 'Example Sample Shelf',
  product_tagline: 'A sample listing a maker claimed.',
  listing_trust: 'verified',
  last_checked: '2026-11-01',
  website_url: 'https://programs.example.com/sample',
}

test('fixture shelf has every tier represented and verified is empty', () => {
  const rows = catalogFixtureRows()
  assert.ok(rows.some((row) => row.listing_trust === 'joined'))
  assert.ok(rows.some((row) => row.listing_trust === 'unverified'))
  assert.equal(rows.some((row) => row.listing_trust === 'verified'), false)
  for (const row of rows) {
    if (row.commission_text) assert.doesNotMatch(row.commission_text, /\d/)
    assert.match(row.product_name, /^Example /)
  }
})

test('sorts verified, then joined, then unverified, and last_checked descending inside a tier', () => {
  const offers = sortOffers(adaptOffers([...catalogFixtureRows(), sampleVerified]))
  assert.deepEqual(offers.map((offer) => offer.id), [
    'fix_verified_sample',
    'fix_joined_harbor',
    'fix_joined_lantern',
    'fix_unverified_pebble',
    'fix_unverified_cedar',
    'fix_unverified_kiln',
  ])
})

test('fixture mode sorts like the server and an empty verified filter stays empty', () => {
  const shown = catalogFromRows(catalogFixtureRows(), '')
  assert.equal(shown.some((offer) => offer.listing_trust === 'verified'), false)
  assert.deepEqual(shown.map((offer) => offer.id), [
    'fix_joined_harbor',
    'fix_joined_lantern',
    'fix_unverified_pebble',
    'fix_unverified_cedar',
    'fix_unverified_kiln',
  ])
  assert.deepEqual(catalogFromRows(catalogFixtureRows(), '?trust=verified'), [])
  assert.equal(catalogFromRows(catalogFixtureRows(), '?trust=joined').every((offer) => offer.listing_trust === 'joined'), true)
})

test('a missing or unknown listing_trust renders as unverified, and a quoted row keeps the quote', () => {
  const listed = adaptOffer({ offer_id: 'live_1', product_name: 'Example Live', product_tagline: 'Listed by its maker.', website_url: 'https://programs.example.com/live' })
  assert.equal(listed.listing_trust, 'unverified')
  assert.equal(listed.website_url, null)
  const unknown = adaptOffer({ offer_id: 'x', product_name: 'Example', listing_trust: 'trusted', website_url: 'https://programs.example.com/x' })
  assert.equal(unknown.listing_trust, 'unverified')
  assert.equal(unknown.website_url, null)
  assert.equal(adaptOffer({ offer_id: 'blank', product_name: 'Example Blank', listing_trust: '' }).listing_trust, 'unverified')
  const row = catalogFixtureRows().find((item) => item.offer_id === 'fix_unverified_cedar')
  const unverified = adaptOffer({ ...row, website_url: 'https://programs.example.com/cedar/ref' })
  assert.equal(unverified.website_url, null)
  assert.equal(unverified.commission_text, row.commission_text)
  assert.equal(unverified.apply_url, row.apply_url)
  assert.equal(unverified.source_url, row.source_url)
  assert.equal(adaptOffer({ ...row, source_url: 'http://programs.example.com/cedar' }).source_url, null)
  const joined = adaptOffer(catalogFixtureRows().find((item) => item.listing_trust === 'joined'))
  assert.equal(joined.website_url, null)
  assert.equal(joined.apply_url, null)
})

test('trust filter and the maker check return path', () => {
  assert.equal(trustFromSearch('?trust=joined'), 'joined')
  assert.equal(trustFromSearch('?trust=nope'), null)
  assert.equal(makerVerifyReturn('fix_unverified_cedar'), '/owner/products?claim_offer=fix_unverified_cedar')
  assert.match(agentLine, /browse_offers/)
  assert.equal(unverifiedTag, 'Listed by Allagio from public program info. Not a partner of Allagio.')
})

test('loadCatalog sends trust= and keeps the order GET /v1/offers returns', async () => {
  const seen = []
  const mixed = [
    catalogFixtureRows().find((row) => row.offer_id === 'fix_unverified_kiln'),
    sampleVerified,
    catalogFixtureRows().find((row) => row.offer_id === 'fix_joined_harbor'),
  ]
  const stub = (url) => {
    seen.push(url)
    return Promise.resolve({
      ok: true,
      json: () => Promise.resolve({ offers: mixed }),
    })
  }
  const offers = await loadCatalog(stub, '')
  assert.deepEqual(seen, ['/v1/offers'])
  assert.deepEqual(offers.map((offer) => offer.id), [
    'fix_unverified_kiln',
    'fix_verified_sample',
    'fix_joined_harbor',
  ])
  const empty = await loadCatalog(() => {
    seen.push('/v1/offers?trust=verified')
    return Promise.resolve({ ok: true, json: () => Promise.resolve({ offers: [] }) })
  }, '?trust=verified')
  assert.equal(offersUrl('?trust=verified'), '/v1/offers?trust=verified')
  assert.deepEqual(seen[1], '/v1/offers?trust=verified')
  assert.deepEqual(empty, [])
})

test('rendered catalog copy allows partner only inside the fixed tag', () => {
  const offers = adaptOffers([...catalogFixtureRows(), sampleVerified])
  const text = renderedCopy(offers)
  const stripped = text.split(unverifiedTag).join(' ')
  assert.match(text, /Not a partner of Allagio/)
  assert.doesNotMatch(stripped, /open[\s-]?source/i)
  assert.doesNotMatch(stripped, /\bpartners?\b/i)
  assert.doesNotMatch(stripped, /\bofficial\b/i)
  assert.doesNotMatch(text, /Victor/)
  assert.match(text, /Affiliate link on file/)
  assert.match(text, /Not open for publisher placement yet\./)
})
