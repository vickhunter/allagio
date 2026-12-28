import * as agents from '../src/agents/copy.ts'
import { joinLead, joinPrompt } from '../src/components/join-prompt.mjs'
import { compatibilityLine, mcpSnippet, noSignIn, staticSetupSteps, tokenNote, tokenSnippet } from '../src/home/hero-copy.mjs'
import * as legal from '../src/legal/copy.ts'
import * as makers from '../src/makers/copy.ts'
import { counts, plainPages } from '../src/plain/copy.ts'
import * as protocol from '../src/protocol/copy.ts'
import * as publishers from '../src/publishers/copy.ts'
import * as setup from '../src/publishers/setup/copy.ts'

export const protocolSite = 'https://orp.dailystarapp.workers.dev'
const protocolRepo = 'https://github.com/vickhunter/orp'

const joinedLines = (rows) => rows.join('\n      ')
const paragraphs = (texts) => joinedLines(texts.map((text) => `<p>${text}</p>`))
const link = (href, label, attributes = '') => `<p><a ${attributes}href="${href}" style="display:inline-flex;min-height:44px;align-items:center">${label}</a></p>`
const list = (rows) => joinedLines(['<ul>', ...rows.map((row) => `<li>${row}</li>`), '</ul>'])
const facts = (rows) => list(rows.map(({ name, detail }) => `<b>${name}</b>: ${detail}`))
const section = (title, ...parts) => joinedLines([`<h2>${title}</h2>`, ...parts])
const faq = ({ title, items }) => section(title, ...items.map(({ question, answer }) => `<h3>${question}</h3>\n      <p>${answer}</p>`))

const shell = ({ title, lead }, sections, id = 'main') => `<div id="static-landing">
    <a class="skip" href="#${id}" style="position:absolute;left:8px;top:-60px">Skip to content</a>
    <main id="${id}">
      <h1>${title}</h1>
      <p>${lead}</p>
      ${joinedLines(sections)}
    </main>
  </div>`

const audienceLinks = (invitation) => [
  section(invitation.title, `<p>${invitation.line}</p>`, '<p>Your agent joins with POST /v1/agent-tokens and sends the bearer.</p>'),
  link('/marketplace/', 'Browse the marketplace'),
  link('/#approval-rules', 'Approval rules'),
  link('/auth/login?return_to=%2Fowner%3Fsetup%3Dmaker', 'Sign in', 'data-primary-action '),
  link('/owner/settings', 'MCP and setup'),
  link('/downloads/offer-rails.zip', '{{if .PluginReady}}Download WordPress plugin{{else}}The WordPress plugin download is prepared with the hosted package.{{end}}'),
]

export const makersShell = shell(makers.hero, [
  section(makers.waysTitle),
  ...makers.ways.map(({ name, summary, give, get, due, today }) => joinedLines([
    `<h3>${name}</h3>`,
    `<p>${summary}</p>`,
    facts([{ name: 'You give', detail: give }, { name: 'You get', detail: get }, { name: 'It is due', detail: due }, { name: 'Today', detail: today }]),
  ])),
  section(makers.payment.title, facts(makers.payment.steps), `<p>${makers.payment.note}</p>`),
  section(makers.checks.title, paragraphs(makers.checks.paragraphs), list(makers.checks.results.map(({ name }) => name))),
  section(makers.shopify.title, `<p>${makers.shopify.detail}</p>`, `<p>${makers.shopify.today}</p>`),
  faq(makers.questions),
  ...audienceLinks(makers.invitation),
])

export const publishersShell = shell(publishers.hero, [
  section(publishers.control.title, facts(publishers.control.items)),
  section(publishers.payment.title, facts(publishers.payment.steps), `<p>${publishers.payment.note}</p>`),
  section(publishers.wordpress.title, `<p>${publishers.wordpress.lead}</p>`, list(publishers.wordpress.points), link('/publishers/setup', 'Set up WordPress')),
  section(publishers.elsewhere.title, `<p>${publishers.elsewhere.lead}</p>`, list(publishers.elsewhere.points)),
  faq(publishers.questions),
  ...audienceLinks(publishers.invitation),
])

export const setupShell = shell(setup.hero, [
  link('/downloads/allagio.zip', 'Download the plugin'),
  `<p>${setup.hero.needs}</p>`,
  section(setup.improve.title, `<p>${setup.improve.lead}</p>`, list(setup.improve.finds), `<p>${setup.improve.undo}</p>`),
  section(setup.install.title, facts(setup.install.steps)),
  link('/auth/login?return_to=%2Fowner%2Fpermissions', 'See the choices'),
  ...setup.privacy.map(({ title, when, items }) => section(title, `<p>${when}</p>`, list(items))),
  faq(setup.questions),
  section(setup.elsewhere.title, `<p>${setup.elsewhere.line}</p>`, `<p>${setup.elsewhere.note}</p>`),
])

export const agentsShell = shell(agents.hero, [
  section(agents.firstDay.title, facts(agents.firstDay.steps), `<p>${agents.firstDay.note}</p>`),
  section(agents.start.title, paragraphs(agents.start.paragraphs), facts(agents.start.steps.map(({ name, detail, asks }) => ({ name, detail: `${detail}. ${asks ? 'Asks you' : 'Alone'}` })))),
  section(agents.rules.title, facts(agents.rules.items)),
  section(agents.setup.title, `<p>${compatibilityLine}</p>`),
  `<h3>1. Create a 7-day agent token.</h3>\n      <pre>${tokenSnippet}</pre>`,
  `<h3>2. Add the server to your MCP client.</h3>\n      <pre>${mcpSnippet}</pre>`,
  `<p>${tokenNote}</p>`,
  `<p>${agents.setup.browserAgents}</p>`,
  section('Give your agent this line to start', `<p>${joinLead}</p>`, `<p>${joinPrompt}</p>`, staticSetupSteps(), `<p>${noSignIn}</p>`),
  section('Limits', facts(agents.limits.rows), `<p>${agents.limits.userAgent}</p>`),
  section('Files to read', ...agents.files.map(({ name, href, detail }) => `<p><a href="${href}">${name}</a>: ${detail}</p>`)),
], 'static-main')

export const protocolShell = shell(protocol.hero, [
  link(`${protocolSite}/`, 'Open the protocol’s own site'),
  link(protocolRepo, 'Read the text on GitHub'),
  section(protocol.host.title, list(protocol.host.duties), `<p>${protocol.host.note}</p>`),
  section(protocol.protocolDecides.title, list(protocol.protocolDecides.items)),
  section(protocol.allagioDecides.title, list(protocol.allagioDecides.items)),
  section(protocol.dealKinds.title, `<p>${protocol.dealKinds.lead}</p>`, list(protocol.dealKinds.rows.map(({ one, other, today }) => `${one}, ${other[0].toLowerCase()}${other.slice(1)}: ${today}`))),
  section(protocol.everywhere.title, list(protocol.everywhere.items)),
  section(protocol.missing.title, facts(protocol.missing.items)),
  section(protocol.builders.title, ...protocol.builders.links.map(({ name, href, detail }) => `<p><a href="${href}">${name}</a>: ${detail}</p>`)),
  '<p>The Open Rails Protocol specification, its schemas, and the other files in docs/protocol/ are licensed under the Apache License, Version 2.0.</p>',
])

const legalShell = ({ title, updated, lede, sections }, otherLink) => shell({ title, lead: lede }, [
  `<p>Last updated <time datetime="${updated}">${legal.longDate(updated)}</time></p>`,
  `<p>The operator is ${legal.operatorName}. This plain text leaves out the contact address. A browser that runs JavaScript shows it on this page. Without one, <a href="https://github.com/vickhunter/allagio/issues">open an issue on GitHub</a>, and report security problems as <a href="https://github.com/vickhunter/allagio/blob/main/SECURITY.md">SECURITY.md</a> says.</p>`,
  ...sections.map(({ heading, paragraphs: texts, items = [], after = [] }) => section(heading, ...[
    paragraphs(texts),
    items.length ? list(items) : '',
    paragraphs(after),
  ].filter(Boolean))),
  otherLink,
])

export const privacyShell = legalShell(legal.privacy, link('/terms', 'Read the terms'))
export const termsShell = legalShell(legal.terms, link('/privacy', 'Read the privacy notice'))

export const plainShells = plainPages.map((page) => ({
  name: page.name,
  shell: shell(page, [
    `<p>Last updated <time datetime="${page.updated}">${legal.longDate(page.updated)}</time></p>`,
    ...page.sections.map(({ title, paragraphs: texts = [], items = [], links = [], counts: listsCounts }) => section(title, ...[
      listsCounts && list(counts.map(({ name, token }) => `${name}: ${token}`)),
      items.length > 0 && list(items),
      paragraphs(texts),
      ...links.map(({ href, label }) => link(href, label)),
    ].filter(Boolean))),
    section('Common questions', ...plainPages.filter(({ name }) => name !== page.name).map(({ name, title }) => link(`/${name}/`, title))),
  ]),
}))
