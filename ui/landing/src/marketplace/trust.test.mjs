import assert from 'node:assert/strict'
import test from 'node:test'
import { catalogFixtureRows } from './fixtures.mjs'
import { appendOffers, catalogFromRows, continueOffers, fetchOfferPage, loadCatalog, OfferPageError, pageFromRows, retryableOfferError } from './catalog.mjs'
import {
  adaptOffer, adaptOffers, agentLine, isCollected, makerVerifyReturn, offersUrl, placementHistoryLine, renderedCopy, sortOffers,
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

const sampleMaker = { ...sampleVerified, offer_id: 'fix_maker_sample', listing_trust: 'unverified', last_checked: '2020-01-01' }

test('placement history is separate from listing trust and omits empty or malformed summaries', () => {
  const history = { verified_placements_90d: 1, last_verified_at: '2026-12-10T15:32:00Z', window_days: 90 }
  const offer = adaptOffer({ ...sampleVerified, listing_trust: 'unverified', placement_history: history })
  assert.equal(offer.listing_trust, 'unverified')
  assert.deepEqual(offer.placement_history, history)
  assert.equal(placementHistoryLine(offer.placement_history), '1 verified placement in the last 90 days')
  assert.equal(placementHistoryLine({ ...history, verified_placements_90d: 2 }), '2 verified placements in the last 90 days')
  for (const invalid of [undefined, null, {}, { ...history, verified_placements_90d: 0 }, { ...history, verified_placements_90d: -1 }, { ...history, last_verified_at: 'invalid' }]) {
    assert.equal(adaptOffer({ ...sampleVerified, placement_history: invalid }).placement_history, null)
  }
  assert.equal(placementHistoryLine(null), '')
})

test('fixture shelf has every tier represented and verified is empty', () => {
  const rows = catalogFixtureRows()
  assert.ok(rows.some((row) => row.listing_trust === 'joined'))
  assert.ok(rows.some((row) => row.listing_trust === 'unverified'))
  assert.equal(rows.some((row) => row.listing_trust === 'verified'), false)
  for (const row of rows) {
    if (row.commission_text) assert.doesNotMatch(row.commission_text, /\d/)
    assert.equal(typeof row.product_name, 'string')
    assert.ok(row.product_name.length > 0)
    assert.equal(String(row.source_url || '').includes('example.com'), false)
  }
})

test('terms on application sorts after a quoted commission in the same trust tier and category', () => {
  const offers = sortOffers(adaptOffers([
    { offer_id: 'application-new', product_name: 'Application New', listing_trust: 'unverified', category: 'web3', commission_text: 'terms on application', last_checked: '2026-12-11', source_url: 'https://programs.test/new', apply_url: 'https://programs.test/new' },
    { offer_id: 'quoted-old', product_name: 'Quoted Old', listing_trust: 'unverified', category: 'web3', commission_text: 'Earn 20% of the first payment.', last_checked: '2026-01-01', source_url: 'https://programs.test/old', apply_url: 'https://programs.test/old' },
    { offer_id: 'quoted-other', product_name: 'Quoted Other', listing_trust: 'unverified', category: 'ai-video', commission_text: 'Earn 10% of the first payment.', last_checked: '2026-12-01', source_url: 'https://programs.test/other', apply_url: 'https://programs.test/other' },
  ]))
  assert.deepEqual(offers.map((offer) => offer.id), ['quoted-other', 'quoted-old', 'application-new'])
})

test('sorts owners’ offers before collected programs, joined ones first, and last_checked descending inside a tier', () => {
  const offers = sortOffers(adaptOffers([...catalogFixtureRows(), sampleMaker, sampleVerified]))
  assert.deepEqual(offers.map((offer) => offer.id), [
    'fix_verified_sample',
    'fix_maker_sample',
    'fix_joined_harbor',
    'fix_joined_lantern',
    'fix_unverified_pebble',
    'fix_unverified_cedar',
    'fix_unverified_kiln',
  ])
  assert.deepEqual(offers.filter((offer) => !isCollected(offer)).map((offer) => offer.id), ['fix_verified_sample', 'fix_maker_sample'])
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

test('a maker listing without domain proof is not called public program info', () => {
  const maker = adaptOffer({ ...sampleVerified, listing_trust: 'unverified', source_url: '' })
  assert.equal(maker.maker_listing, true)
  assert.equal(adaptOffer({ ...sampleVerified, listing_trust: 'unverified', source_url: 'https://programs.test/x' }).maker_listing, false)
  assert.equal(adaptOffer(sampleVerified).maker_listing, false)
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
  assert.equal(offersUrl('?category=ai-video'), '/v1/offers?category=ai-video')
  assert.deepEqual(seen[1], '/v1/offers?trust=verified')
  assert.deepEqual(empty, [])
})

function json(status, body) {
  return Promise.resolve({
    ok: status >= 200 && status < 300,
    status,
    json: () => Promise.resolve(body),
  })
}

test('fetchOfferPage reads next_cursor and the three 400 codes', async () => {
  const page = await fetchOfferPage(() => json(200, { offers: catalogFixtureRows(), next_cursor: 'page-2' }), '')
  assert.equal(page.nextCursor, 'page-2')
  assert.equal(page.offers[0].id, 'fix_joined_lantern')
  const last = await fetchOfferPage(() => json(200, { offers: [], next_cursor: null }), '')
  assert.equal(last.nextCursor, null)
  for (const code of ['cursor_invalid', 'cursor_filter', 'limit_invalid']) {
    await assert.rejects(
      () => fetchOfferPage(() => json(400, { code, error: code }), ''),
      (error) => error instanceof OfferPageError && error.code === code && error.status === 400,
    )
  }
})

test('a cursor error reloads page one once and does not loop', async () => {
  const seen = []
  const stub = (url) => {
    seen.push(url)
    if (String(url).includes('cursor=')) return json(400, { code: 'cursor_invalid', error: 'cursor is not valid' })
    if (seen.filter((item) => !String(item).includes('cursor=')).length > 1) {
      return json(400, { code: 'cursor_invalid', error: 'cursor is not valid' })
    }
    return json(200, { offers: [sampleVerified], next_cursor: null })
  }
  const restarted = await continueOffers(stub, '', 'stale-cursor')
  assert.equal(seen.length, 2)
  assert.equal(String(seen[1]).includes('cursor='), false)
  assert.equal(restarted.kind, 'page')
  assert.equal(restarted.restarted, true)
  assert.equal(restarted.page.offers[0].id, 'fix_verified_sample')

  const again = []
  const failed = await continueOffers((url) => {
    again.push(url)
    return json(400, { code: 'cursor_filter', error: 'cursor does not match the q, trust, or category filter' })
  }, '?trust=joined', 'stale-cursor')
  assert.equal(again.length, 2)
  assert.equal(String(again[1]).includes('cursor='), false)
  assert.equal(failed.kind, 'error')
  assert.equal(failed.restarted, true)
  assert.equal(failed.error.code, 'cursor_filter')
  assert.equal(retryableOfferError(failed.error), false)
})

test('limit_invalid makes no extra request and is not retryable', async () => {
  const seen = []
  const result = await continueOffers((url) => {
    seen.push(url)
    return json(400, { code: 'limit_invalid', error: 'limit must be from 1 to 100' })
  }, '?limit=0', 'stale-cursor')
  assert.equal(seen.length, 1)
  assert.equal(result.kind, 'error')
  assert.equal(result.restarted, false)
  assert.equal(result.error.code, 'limit_invalid')
  assert.equal(retryableOfferError(result.error), false)
})

test('fixture pages keep server order, dedupe, and honour a limit override', () => {
  const rows = []
  for (let i = 0; i < 60; i += 1) {
    rows.push({
      offer_id: `fix_${String(i).padStart(3, '0')}`,
      product_name: `Example ${i}`,
      listing_trust: i < 2 ? 'joined' : 'unverified',
      source_url: 'https://programs.test/example',
      last_checked: '2026-11-01',
    })
  }
  const scrambled = rows.slice().reverse()
  const first = pageFromRows(scrambled, '?limit=50')
  assert.equal(first.offers.length, 50)
  assert.deepEqual(first.offers.slice(0, 2).map((offer) => offer.id), ['fix_000', 'fix_001'])
  assert.ok(first.nextCursor)
  const second = pageFromRows(scrambled, '?limit=50', first.nextCursor)
  assert.equal(second.offers.length, 10)
  assert.equal(second.nextCursor, null)
  const ids = [...first.offers, ...second.offers].map((offer) => offer.id)
  assert.equal(new Set(ids).size, 60)
  const deduped = appendOffers(first.offers, [...first.offers.slice(0, 2), second.offers[0]])
  assert.equal(deduped.added.length, 1)
  assert.equal(deduped.added[0].id, second.offers[0].id)
  assert.throws(() => pageFromRows(scrambled, '?trust=joined&limit=50', first.nextCursor), (error) => error.code === 'cursor_filter')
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
