import assert from 'node:assert/strict'
import test from 'node:test'
import { accessibilityProblems, desktop, everyScreen, openLanding, phone, sidewaysScroll } from '../testing/landing-page.mjs'
import { agentLine, startingPlan } from './plan.mjs'

test('the line for an agent carries the goal, the address, the limits and who says yes', () => {
  const customers = agentLine({ ...startingPlan, address: ' tidyledger.app ' })
  assert.match(customers, /get customers for my app at tidyledger\.app\./)
  assert.match(customers, /at most €300 on one deal and €900 in a month/)
  assert.match(customers, /Ask me before you say yes/)

  const earning = agentLine({ ...startingPlan, goal: 'earn', finalYes: 'agent' })
  assert.match(earning, /find sponsors for my content\./)
  assert.match(earning, /at least €200 for one mention and agree to no more than 2 in a month/)
  assert.match(earning, /You may say yes to a deal that fits/)

  const trade = agentLine({ ...startingPlan, goal: 'trade', gives: 'mention', piecesPerMention: 1, finalYes: 'agent' })
  assert.match(trade, /shows at least one article of mine\. No money\..*Ask me before you say yes/)
})

test('a visitor goes from a goal to a line that carries their own limits', { timeout: 60_000 }, async (t) => {
  const visit = await openLanding(t)
  const page = await visit('start/', desktop)
  await page.getByLabel('Your app’s address').fill('tidyledger.app')
  await page.getByRole('link', { name: 'Next' }).click()
  await page.getByRole('slider', { name: 'Most for one deal' }).fill('500')
  await page.getByRole('radio', { name: /My agent, inside these limits/ }).check()
  assert.match(await page.locator('main').innerText(), /Up to €500 for one deal/)
  await page.getByRole('link', { name: 'Next' }).click()
  const line = await page.getByRole('button', { name: /Copy$/ }).innerText()
  assert.match(line, /tidyledger\.app/)
  assert.match(line, /€500 on one deal/)
  assert.match(await page.locator('main').innerText(), /still asks you before a deal starts/)
  await page.goBack()
  assert.equal(await page.getByRole('slider', { name: 'Most for one deal' }).inputValue(), '500')
})

test('one deal never costs more than the month allows', { timeout: 60_000 }, async (t) => {
  const visit = await openLanding(t)
  const page = await visit('start/#limits', desktop)
  await page.getByRole('slider', { name: 'Most in a month' }).fill('200')
  assert.equal(await page.getByRole('slider', { name: 'Most for one deal' }).inputValue(), '200')
})

test('skipping to the content keeps the step', { timeout: 60_000 }, async (t) => {
  const visit = await openLanding(t)
  const page = await visit('start/#limits', desktop)
  await page.getByRole('link', { name: 'Skip to content' }).press('Enter')
  assert.equal(await page.getByRole('heading', { level: 1 }).innerText(), 'How far may your agent go?')
})

test('a trade carries what each side gives, and always asks first', { timeout: 60_000 }, async (t) => {
  const visit = await openLanding(t)
  const page = await visit('start/?goal=trade', phone)
  await page.getByLabel('Your app’s or blog’s address').fill('tidyledger.app')
  await page.getByRole('link', { name: 'Next' }).click()
  await page.getByRole('radio', { name: '3 for 1' }).check()
  assert.match(await page.locator('main').innerText(), /for up to three articles of theirs shown in your app/)
  await page.getByRole('radio', { name: /A mention in my article/ }).check()
  assert.match(await page.locator('main').innerText(), /shows at least three articles of yours/)
  await page.getByRole('radio', { name: /A spot in my app/ }).check()
  await page.getByRole('link', { name: 'Next' }).click()
  assert.match(await page.getByRole('button', { name: /Copy$/ }).innerText(), /trade a mention for my app at tidyledger\.app\. Show at most 3 articles of theirs/)
  assert.match(await page.locator('main').innerText(), /first trade always asks you/)
})

test('every start step fits and is accessible on every screen', { timeout: 120_000 }, async (t) => {
  const visit = await openLanding(t)
  for (const step of ['#need', '#limits', '#connect', '?goal=trade#limits']) {
    for (const viewport of everyScreen) {
      const page = await visit(`start/${step}`, viewport)
      const at = `${step} at ${viewport.width}`
      assert.ok(await sidewaysScroll(page) <= 0, `${at} scrolls sideways`)
      assert.deepEqual(await accessibilityProblems(page), [], at)
      await page.context().close()
    }
  }
})
