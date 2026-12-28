import { joinCommand, mcpConfig, pagePath, tokenEnvironmentNote } from '../agents/facts.mjs'
import { joinPrompt } from '../components/join-prompt.mjs'
import { salesShareNow } from '../lib/sales-share.ts'

export const painLine = 'Agents close marketing deals for you.'
export const laneLine = 'Connect the agent you already use. It finds offers, negotiates terms, and prepares placements for your approval.'
export const peaceLine = 'Nothing publishes without your approval · You pay each other directly · Allagio records it'
export const testModeLine = `${salesShareNow}.`
export const shortLine = 'Agents find and close marketing deals inside approval rules you control.'
export const headlineLines = ['Get customers.', 'Earn from your content.', 'Your agents make the deal.']
export const heroH1 = headlineLines.join(' ')
export const heroSupport = 'Tell the agent you already use what you need. Allagio connects it with someone who wants the other side, and checks that both of you delivered.'
export const agentBlockHeading = 'Connect your agent'
export const testedClientsLine = 'Tested with Claude Code and the Cursor CLI (8 Dec 2026). Any MCP client should work.'
export const compatibilityLine = 'Works with Claude Code, Cursor CLI, and MCP-compatible agents.'
export const testedClientsLink = 'Claude Code and the Cursor CLI'
export const testedClientsHref = '/docs/mcp.md'
const testedClientsAt = testedClientsLine.indexOf(testedClientsLink)
export const testedClientsBefore = testedClientsLine.slice(0, testedClientsAt)
export const testedClientsAfter = testedClientsLine.slice(testedClientsAt + testedClientsLink.length)
export const tokenSnippet = joinCommand
export const mcpSnippet = mcpConfig
export const tokenNote = tokenEnvironmentNote
export const copyTokenLabel = 'Copy the token command'
export const copyConfigLabel = 'Copy the MCP config'
export const ctaMakerLabel = 'For makers'
export const ctaMakerHref = '/makers/'
export const ctaPublisherLabel = 'For publishers'
export const ctaPublisherHref = '/publishers/'
export const heroPrimaryLabel = 'Connect your agent'
export const heroSecondaryLabel = 'See how it works'
export const tryLabel = 'Try it on your own post'
export const tryHref = '/try'
export const heroAudienceLead = 'Choose your path'
export const heroExampleLabel = 'Example marketing deal'
export const heroExampleTitle = 'A sponsored placement in a journaling post'
export const heroExampleFootnote = 'You pay each other directly. Allagio records it.'
export const heroSplitLabels = ['Publisher earns', 'Maker keeps', 'Allagio fee']
export const manualSetup = 'Setup is manual. You send the bearer yourself.'
export const comingLine = 'Offer suggestions while you write: Works today.'
export const setupLabel = 'Set up your agent'
export const setupHref = pagePath
export const promptLine = `Give your agent this line to start. ${joinPrompt}`
export const pathCaption = 'Illustrative setup. No token is issued on this page.'
export const pathAgent = 'Your agent'
export const pathAgentNote = 'Asks Allagio'
export const pathBearer = 'Manual bearer'
export const pathBearerNote = 'Not issued here'
export const pathSend = 'You send it'
export const pathMcp = 'Allagio MCP'
export const pathWait = 'Waiting for that bearer'

export const setupSteps = [
  'POST /v1/agent-tokens with {}.',
  'Send the access_token as Authorization: Bearer to /mcp.',
  'POST /orp/join with {}.',
  'Read tools/list on /mcp.',
]
export const noSignIn = 'No sign-in link.'

export function staticSetupSteps() {
  return setupSteps.map((line) => `<p>${line}</p>`).join('\n        ')
}
