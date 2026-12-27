import assert from 'node:assert/strict'
import test from 'node:test'
import { accessibilityProblems, desktop, openLanding, phone, sidewaysScroll } from '../testing/landing-page.mjs'
import { askedDeals } from './day.ts'
import { disputeAnswers, disputedDeal, quietDeals } from './disputes.fixtures.mjs'
import { disputableParts, disputeAsks, disputeRecord, momentOf, openDisputeHref, shownDispute, wayOutText } from './disputes.ts'

const known = { ...disputeAnswers, ...quietDeals }
const dealOf = (id) => known[id].deal
const everyDeal = Object.values(disputeAnswers).map(({ deal }) => deal)

async function signIn(t) {
  const visit = await openLanding(t)
  return async (path, viewport = desktop) => {
    const sent = []
    const page = await visit('live/', viewport)
    await page.route(/\/owner\/api\//, (route) => {
      const { pathname, search } = new URL(route.request().url())
      const name = pathname.replace(/^\/owner\/api\//, '')
      if (route.request().method() !== 'GET') {
        sent.push([name + search, JSON.parse(route.request().postData())])
        return route.fulfill({ json: {} })
      }
      const answers = { deals: { deals: everyDeal }, agents: { grants: [{ client_name: 'Claude' }] }, approvals: { approvals: [] }, trades: { trades: [] }, requests: { requests: [] }, slots: { slots: [] }, session: { members: [] } }
      const answer = answers[name] ?? known[name.replace('deals/', '')]
      return answer ? route.fulfill({ json: answer }) : route.fulfill({ status: 404, json: { reason: 'not_found' } })
    })
    await page.goto(new URL(path, page.url()).href, { waitUntil: 'networkidle' })
    return { page, sent, text: () => page.locator('main').innerText() }
  }
}

const pages = {
  asked: /They opened a dispute\.[\s\S]*Please answer by[\s\S]*old page[\s\S]*They ask for this/,
  sent: /They have 7 days to answer\.[\s\S]*Withdraw the dispute/,
  talking: /Nothing is agreed yet\./,
  yours: /You proposed: do it again\.[\s\S]*Now it’s up to them/,
  theirs: /They propose: do it again\.[\s\S]*Yes, I agree/,
  suggested: /Your agent suggests a way out\.[\s\S]*End this part[\s\S]*They propose something: do it again[\s\S]*Yes, propose it/,
  gone: /Your mention is gone\.[\s\S]*Put this back[\s\S]*Tidy Ledger sorts[\s\S]*label “Sponsored”/,
  gone_theirs: /Their mention is gone\.[\s\S]*Nothing is due for it/,
  unreadable: /We can’t open the page right now\.[\s\S]*It’s your page/,
  back: /It’s back\. The deal goes on\.[\s\S]*It now runs until/,
  failed: /It wasn’t put back\.[\s\S]*unpaid money for it is no longer due[\s\S]*Ask a person to look again/,
  found: /Checked\. The mention is there\.[\s\S]*Ask for another look/,
  settled: /Settled\. You both agreed\.[\s\S]*counts against nobody/,
  withdrawn: /The dispute was withdrawn\./,
  unsettled: /Not settled\. Nobody is blamed\.[\s\S]*Propose a way out/,
  silent: /Not settled\. No answer came\.[\s\S]*They didn’t answer/,
  reviewing: /A person is looking at it\./,
  corrected: /The check was wrong\. It’s corrected\.[\s\S]*behind the banner[\s\S]*The mention counts as there/,
  stands: /The check was right\. It stands\.[\s\S]*Add new evidence/,
  suggested_late: /Your agent suggests a way out\.[\s\S]*Yes, propose it/,
  suggested_same: /your agent would agree[\s\S]*still put it back by[\s\S]*Then the dispute is settled[\s\S]*Yes, I agree/,
  gone_proposed: /Their mention is gone\.[\s\S]*You proposed: end this part[\s\S]*Propose something else/,
  unpaid: /The payment isn’t confirmed\.[\s\S]*never undoes the work/,
  unread: /We can’t open the page right now\.[\s\S]*isn’t evidence for either side/,
  running: /Is something wrong\?/,
  'silent?dispute=place': /What went wrong\?[\s\S]*You reported it[\s\S]*nothing in this deal to dispute/,
  'running?dispute=': /What went wrong\?[\s\S]*Which part is it about\?/,
}

test('each moment of a dispute has its page, which fits and is accessible', { timeout: 240_000 }, async (t) => {
  const open = await signIn(t)
  for (const [id, words] of Object.entries(pages)) {
    for (const viewport of [desktop, phone]) {
      const { page, text } = await open(`/owner/deals/${id}`, viewport)
      assert.match(await text(), words, id)
      assert.ok(await sidewaysScroll(page) <= 0, `${id} at ${viewport.width}`)
      assert.deepEqual(await accessibilityProblems(page), [], `${id} at ${viewport.width}`)
      if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${id.replace(/\W+/g, '-')}-${viewport.width}.png`, fullPage: true })
      await page.context().close()
    }
  }
})

test('an owner opens a dispute with what is wrong and what would put it right', { timeout: 60_000 }, async (t) => {
  const open = await signIn(t)
  const { page, sent } = await open('/owner/deals/running?dispute=')
  await page.getByRole('radio', { name: /It’s there, but it isn’t what we agreed/ }).check({ force: true })
  await page.getByLabel('What’s wrong?').fill('It names another app.')
  await page.getByLabel(/A link that shows it/).fill('https://shots.example/2.png')
  await page.getByRole('radio', { name: /End this part/ }).check({ force: true })
  await page.getByRole('button', { name: 'Open the dispute' }).click()
  await page.getByRole('heading', { name: 'Is something wrong?' }).waitFor()
  assert.deepEqual(sent, [['deals/running/dispute', { action: 'open', obligation: 'place', claim: 'content_mismatch', remedy: 'void', statement: 'It names another app.', evidence: [{ url: 'https://shots.example/2.png' }] }]])
})

test('an owner answers, agrees, withdraws and asks for another look', { timeout: 90_000 }, async (t) => {
  const open = await signIn(t)
  const asked = await open('/owner/deals/asked')
  await asked.page.getByRole('radio', { name: /They ask for this/ }).check({ force: true })
  await asked.page.getByLabel(/What do you want to tell them/).fill('Fair. I’ll change it.')
  await asked.page.getByRole('button', { name: 'Send your answer' }).click()
  await asked.page.waitForFunction(() => !document.querySelector('button[disabled]'))
  assert.deepEqual(asked.sent, [['deals/asked/dispute', { action: 'respond', dispute: 'dispute_1', remedy: 'redo', statement: 'Fair. I’ll change it.' }]])

  const theirs = await open('/owner/deals/theirs')
  await theirs.page.getByRole('button', { name: 'Yes, I agree' }).click()
  await theirs.page.waitForFunction(() => !document.querySelector('button[disabled]'))
  assert.deepEqual(theirs.sent, [['deals/theirs/dispute', { action: 'respond', dispute: 'dispute_1', remedy: 'redo' }]])

  const sent = await open('/owner/deals/sent')
  await sent.page.getByRole('button', { name: 'Withdraw the dispute' }).click()
  await sent.page.waitForFunction(() => !document.querySelector('button[disabled]'))
  assert.deepEqual(sent.sent, [['deals/sent/dispute', { action: 'withdraw', dispute: 'dispute_1' }]])

  const stands = await open('/owner/deals/stands')
  await stands.page.getByRole('button', { name: 'Add new evidence' }).click()
  await stands.page.getByLabel('Tell the person who looks').fill('It shows after the banner.')
  await stands.page.getByRole('button', { name: 'Ask for another look' }).click()
  assert.equal(stands.sent.length, 0)
  await stands.page.getByLabel('A new link that shows it').fill('https://shots.example/3.png')
  await stands.page.getByRole('button', { name: 'Ask for another look' }).click()
  await stands.page.getByRole('heading', { name: /It stands/ }).waitFor()
  assert.deepEqual(stands.sent, [['deals/stands/disputes/dispute_1/review', { reason: 'It shows after the banner.', evidence: [{ url: 'https://shots.example/3.png' }] }]])
})

test('only a dispute that waits for you is among the things that need you', () => {
  assert.deepEqual(disputeAsks(everyDeal).map(({ href }) => href.split('/').at(-1)), ['asked', 'theirs', 'suggested', 'suggested_late', 'suggested_same'])
  assert.deepEqual(askedDeals(everyDeal, [], [], Date.now()), ['asked', 'theirs', 'suggested', 'suggested_late', 'suggested_same'])
})

test('what each side can dispute follows from what it promised', () => {
  const claims = (id) => disputableParts(dealOf(id)).map(({ claim }) => claim)
  assert.deepEqual(claims('running'), ['removed_early', 'content_mismatch'])
  assert.deepEqual(claims('asked'), [])
  assert.equal(openDisputeHref({ id: 'a/b', owner_id: 'o' }, 'place'), '/owner/deals/a%2Fb?owner=o&dispute=place')
})

test('a way out says who does what', () => {
  assert.match(wayOutText(dealOf('found'), 'place', 'void'), /stays due/)
  assert.equal(wayOutText(dealOf('asked'), 'place', 'pay'), 'They pay €260 for the mention as it is.')
  assert.equal(wayOutText(dealOf('gone_theirs'), 'place', 'redo'), 'They do it once more, then report it again.')
  assert.equal(wayOutText(dealOf('unpaid'), 'pay', 'pay'), 'They pay the €260.')
})

test('old news makes room for the deal, and a new dispute comes first', () => {
  const old = new Date(Date.now() - 8 * 24 * 60 * 60 * 1000).toISOString()
  const { deal } = disputedDeal('old', {}, { state: 'verified' }, { ...dealOf('settled').disputes[0], ended_at: old })
  assert.equal(shownDispute(deal), undefined)
  const both = { ...dealOf('asked'), disputes: [...dealOf('asked').disputes, dealOf('settled').disputes[0]] }
  assert.equal(momentOf(both, shownDispute(both)), 'asked')
})

test('a mention to put back comes before what waits for them, and every dispute stays in reach', async (t) => {
  const { deal } = known.gone
  const newer = { ...dealOf('sent').disputes[0], id: 'dispute_2', obligation: 'pay', opened_at: new Date().toISOString() }
  known.two = { deal: { ...deal, id: 'two', disputes: [...deal.disputes, newer] }, events: [] }
  const open = await signIn(t)
  const { page, text } = await open('/owner/deals/two')
  assert.match(await text(), /Your mention is gone\./)
  await page.getByRole('link', { name: /The payment: Open since/ }).click()
  await page.getByRole('heading', { name: 'They have 7 days to answer.' }).waitFor()
})

test('a corrected check keeps what was first found on the record', () => {
  const lines = disputeRecord(dealOf('corrected'), dealOf('corrected').disputes[0]).map(({ text }) => text)
  assert.ok(lines.includes('Checked, the mention not found'))
  assert.equal(lines.at(-1), 'The check was wrong. Corrected')
})
