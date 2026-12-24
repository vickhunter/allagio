import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import { pagePath } from '../agents/facts.mjs'
import { joinLead, joinPrompt } from '../components/join-prompt.mjs'
import { comingLine, heroH1, heroSupport, manualSetup, noSignIn, pathCaption, promptLine, setupHref, setupLabel, setupSteps, tryLabel } from './hero-copy.mjs'
import { homeShell } from './static-shell.mjs'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '../..')

test('setup copy stays the public join line and the navigation target is the agents page', () => {
  assert.equal(joinPrompt, 'Join with POST /v1/agent-tokens and send the bearer.')
  assert.equal(manualSetup, 'Setup is manual. You send the bearer yourself.')
  assert.equal(comingLine, 'Offer suggestions while you write: Works today.')
  assert.equal(noSignIn, 'No sign-in link.')
  assert.deepEqual(setupSteps, [
    'POST /v1/agent-tokens with {}.',
    'Send the access_token as Authorization: Bearer to /mcp.',
    'POST /orp/join with {}.',
    'Read tools/list on /mcp.',
  ])
  assert.equal(setupHref, pagePath)
  assert.equal(setupHref, '/landing-v9/agents/')
  assert.equal(setupLabel, 'Set up your agent')
  assert.match(promptLine, new RegExp(joinPrompt.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')))
  assert.equal(pathCaption.includes('No token is issued'), true)
  const prompt = readFileSync(resolve(root, 'src/components/join-prompt.mjs'), 'utf8')
  assert.match(prompt, /navigator\.clipboard\.writeText\(joinPrompt\)/)
  assert.match(prompt, /Copy setup prompt/)
  assert.match(prompt, /href: '\/llms\.txt'/)
  assert.match(prompt, /setCopied\(false\)/)
})

test('the no-JS home shell and its Markdown twin keep sign-in, setup and the public prompt', () => {
  const md = readFileSync(resolve(root, '../../affilio-wp/admin/build/landing-v9/home.md'), 'utf8')
  for (const href of ['/auth/login?return_to=%2Fowner%3Fsetup%3Dmaker', '/owner/settings', setupHref, '/makers/', '/publishers/', '/you/#approvals']) {
    assert.equal(homeShell.includes(`href="${href}"`), true, `the shell dropped ${href}`)
  }
  for (const line of [heroH1, heroSupport, tryLabel, joinLead, joinPrompt, ...setupSteps, noSignIn]) {
    assert.equal(md.includes(line), true, `home.md dropped ${line}`)
  }
})
