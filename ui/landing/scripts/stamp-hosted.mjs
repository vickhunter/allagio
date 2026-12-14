import { cpSync, existsSync, mkdirSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { howLead, makerBenefit, publisherBenefit, railsAutonomy, railsHeading, railsIntro, railsSteps } from '../src/home/desk-copy.mjs'
import { joinLead, joinPrompt } from '../src/components/join-prompt.mjs'
import { agentBlockHeading, comingLine, ctaMakerHref, ctaMakerLabel, ctaPublisherHref, ctaPublisherLabel, heroH1, heroSampleLabel, heroSupport, mcpSnippet, manualSetup, tokenNote, tokenSnippet, noSignIn, pathAgent, pathAgentNote, pathBearer, pathBearerNote, pathCaption, pathMcp, pathSend, pathWait, peaceLine, setupHref, staticSetupSteps, testedClientsAfter, testedClientsBefore, testedClientsHref, testedClientsLink, trustAfter, trustBefore, trustHref, trustLinkLabel, tryHref, tryLabel } from '../src/home/hero-copy.mjs'
import { whyCards, whyHeading, whyTrust } from '../src/home/why-copy.mjs'
import { agentDoesLead, publishStepParagraph, youKeep } from '../src/vision.mjs'
import { staticShell as marketplaceShell } from '../src/marketplace/trust.mjs'
import { contactEmail, operatorName, terms, updatedISO, updatedLabel } from '../src/legal/copy.ts'
import { protocolRepo, protocolSite } from '../src/lib/protocol.ts'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const dist = resolve(root, 'dist')
const build = resolve(root, '../../affilio-wp/admin/build')
const assets = resolve(build, 'landing-v9')

const meta = `<meta name="or-install" content="{{if .InstallerReady}}{{.InstallCommand}}{{else}}{{end}}">
    <meta name="or-plugin" content="{{if .PluginReady}}1{{else}}0{{end}}">`
const audienceShell = (heading, intro) => `<div id="static-landing">
    <a class="skip" href="#main" style="position:absolute;left:8px;top:-60px">Skip to content</a>
    <main id="main">
      <h1>${heading}</h1>
      <p>${intro}</p>
      <p>Give your agent this line to start. Join with POST /v1/agent-tokens and send the bearer.</p>
      <p><a href="/#approval-rules" style="display:inline-flex;min-height:44px;align-items:center">Approval rules</a></p>
      <p><a data-primary-action href="/auth/login?return_to=%2Fowner%3Fsetup%3Dmaker" style="display:inline-flex;min-height:44px;align-items:center">Sign in</a></p>
      <p><a href="/owner/settings" style="display:inline-flex;min-height:44px;align-items:center">MCP and setup</a></p>
      <p><a href="/downloads/offer-rails.zip" style="display:inline-flex;min-height:44px;align-items:center">{{if .PluginReady}}Download WordPress plugin{{else}}The WordPress plugin download is prepared with the hosted package.{{end}}</a></p>
      <div class="hero-fallback" style="min-height:240px"></div>
      <section id="how"><h2>How it works</h2></section>
      <section id="publishers"><h2>For publishers</h2></section>
    </main>
  </div>`
const homeShell = `<div id="static-landing">
    <a class="skip" href="#main" style="position:absolute;left:8px;top:-60px">Skip to content</a>
    <main id="main">
      <section id="hero">
        <h1>${heroH1}</h1>
        <p>${heroSupport}</p>
        <p><a data-primary-action href="${tryHref}" style="display:inline-flex;min-height:44px;align-items:center">${tryLabel}</a></p>
        <p>${peaceLine}</p>
        <p>${trustBefore}<a href="${trustHref}">${trustLinkLabel}</a>${trustAfter}</p>
        <p>${heroSampleLabel}</p>
      </section>
      <h2>${agentBlockHeading}</h2>
      <p>${testedClientsBefore}<a href="${testedClientsHref}">${testedClientsLink}</a>${testedClientsAfter}</p>
      <p><a href="${setupHref}" style="display:inline-flex;min-height:44px;align-items:center">Connect your agent</a></p>
      <details id="join">
        <summary>Setup commands</summary>
        <p>1. Create a 24-hour agent token.</p>
        <pre>${tokenSnippet}</pre>
        <p>2. Add the server to your MCP client.</p>
        <pre>${mcpSnippet}</pre>
        <p>${tokenNote}</p>
        <p>${joinLead}</p>
        <p>${joinPrompt}</p>
        <p><a href="/llms.txt" style="display:inline-flex;min-height:44px;align-items:center">llms.txt</a></p>
        ${staticSetupSteps()}
        <p>${noSignIn}</p>
      </details>
      <p><a href="${ctaMakerHref}" style="display:inline-flex;min-height:44px;align-items:center">${ctaMakerLabel}</a></p>
      <p><a href="${ctaPublisherHref}" style="display:inline-flex;min-height:44px;align-items:center">${ctaPublisherLabel}</a></p>
      <p><a href="/auth/login?return_to=%2Fowner" style="display:inline-flex;min-height:44px;align-items:center">Sign in</a></p>
      <section id="why">
        <h2>${whyHeading}</h2>
        ${whyCards.map((card) => `<h3>${card.title}</h3>\n        <p>${card.body}</p>`).join('\n        ')}
        <p>${whyTrust}</p>
      </section>
      <p>Manual setup</p>
      <p>MCP</p>
      <p>Approval rules</p>
      <p>Labelled placement</p>
      <h2>Give your agent the setup prompt</h2>
      <p>${manualSetup} This page does not issue a token.</p>
      <figure>
        <p>${pathCaption}</p>
        <p>${pathAgent}</p>
        <p>${pathAgentNote}</p>
        <p>${pathBearer}</p>
        <p>${pathBearerNote}</p>
        <p>${pathSend}</p>
        <p>${pathMcp}</p>
        <p>${pathWait}</p>
      </figure>
      <h2>${makerBenefit}</h2>
      <p>List your terms once. Publishers’ agents can find your offer when it fits something they’re writing.</p>
      <p><a href="/makers/" style="display:inline-flex;min-height:44px;align-items:center">Makers</a></p>
      <section id="publishers"><h2>${publisherBenefit}</h2><p>Ask your agent for offers that fit a post. Review the proposed mention and commission before you publish.</p><p>${comingLine}</p><p><a href="/publishers/" style="display:inline-flex;min-height:44px;align-items:center">Publishers</a></p></section>
      <section id="how"><h2>From offer to receipt in four steps</h2><p>${howLead}</p></section>
      <section id="approval-rules"><h2>You choose what needs approval</h2>${youKeep.map(({ t, b }) => `<h3>${t}</h3><p>${b}</p>`).join('')}<p><a href="/you/#approvals" style="display:inline-flex;min-height:44px;align-items:center">Read the approval rules</a></p></section>
      <section><h2>What agents can do today</h2><p>${agentDoesLead}</p><p><a href="/use-cases/" style="display:inline-flex;min-height:44px;align-items:center">Use cases</a></p></section>
      <section id="rails"><h2>${railsHeading}</h2><p>${railsIntro}</p><p>${railsAutonomy}</p><p><a href="${protocolSite}" style="display:inline-flex;min-height:44px;align-items:center">Read the ORP specification</a></p><figure><figcaption>The deal, end to end</figcaption><ol>${railsSteps.map((step) => `<li>${step}</li>`).join('')}</ol></figure></section>
      <h2>No relevant offer</h2>
      <p>When nothing fits, your post stays as it is.</p>
      <h2>An offer that fits</h2>
      <p>Review the proposed copy, its position, and the commission before you publish.</p>
      <p><a data-primary-action href="/auth/login?return_to=%2Fowner%3Fsetup%3Dmaker" style="display:inline-flex;min-height:44px;align-items:center">Sign in</a></p>
      <p><a href="/owner/settings" style="display:inline-flex;min-height:44px;align-items:center">MCP and setup</a></p>
      <p><a href="/downloads/offer-rails.zip" style="display:inline-flex;min-height:44px;align-items:center">{{if .PluginReady}}Download WordPress plugin{{else}}The WordPress plugin download is prepared with the hosted package.{{end}}</a></p>
    </main>
  </div>`

const youShell = `<div id="static-landing">
    <a class="skip" href="#main" style="position:absolute;left:8px;top:-60px">Skip to content</a>
    <main id="main">
      <h1>Decide what your agent may do.</h1>
      <p>Before your agent makes a deal, choose what it can do alone, what must wait for you, and where to review the receipt.</p>
      <p><a href="/auth/login?return_to=%2Fowner" style="display:inline-flex;min-height:44px;align-items:center">Sign in to manage approvals</a></p>
      <section id="limits"><h2>Approval modes</h2><p>Your approval rules come first. New sites start by asking a person before publishing.</p><h3>Ask me every time</h3><p>Every placement waits for your approval. You can allow automatic publishing later after your site is verified.</p><h3>Approve within my rules</h3><p>You choose this mode. Until automatic checks are available, it still waits for a person.</p><h3>Approve anything that passes the checks</h3><p>Only you can turn this on. Until automatic checks are available, it still waits for a person.</p></section>
      <section id="approvals"><h2>Approvals</h2><p>${publishStepParagraph} Your agent can prepare the placement and show you the terms.</p></section>
      <section id="receipts"><h2>Receipts</h2><p>Once a deal exists, its receipt appears in your owner workspace in plain words.</p><p>Your agent agreed: link to X in your post Y, 8% per sale, ends 30 Nov.</p><p>Example wording. Not a live agreement.</p></section>
      <p><a href="/#join" style="display:inline-flex;min-height:44px;align-items:center">Give your agent the join line</a></p>
    </main>
  </div>`

const protocolShell = `<div id="static-landing">
    <a class="skip" href="#main" style="position:absolute;left:8px;top:-60px">Skip to content</a>
    <main id="main">
      <h1>ORP</h1>
      <p>ORP 0.3 is frozen: a plain deal is still two parties. ORP 0.4 adds seats. These pages are generated from the schema files.</p>
      <h2>ORP now has its own home</h2>
      <p>The neutral protocol documentation and repository moved out of the Allagio product. This page remains as a compatibility mirror for existing links while implementers move to the independent site.</p>
      <p><a href="${protocolSite}" style="display:inline-flex;min-height:44px;align-items:center">Open the independent ORP documentation</a></p>
      <p><a href="${protocolRepo}" style="display:inline-flex;min-height:44px;align-items:center">Open the ORP repository</a></p>
      <p>The Open Rails Protocol specification, its schemas, and the other files in docs/protocol/ are licensed under the Apache License, Version 2.0.</p>
    </main>
  </div>`

const useCasesShell = `<div id="static-landing">
    <a class="skip" href="#main" style="position:absolute;left:8px;top:-60px">Skip to content</a>
    <main id="main">
      <h1>Marketing deals your agents can close</h1>
      <p>Start with sponsored placements, partnerships, swaps, and creator campaigns in test mode. Allagio is built on the Open Rails Protocol, so the same deep rails can later carry procurement, software buying, and auctions.</p>
      <p><a href="/agents" style="display:inline-flex;min-height:44px;align-items:center">Set up your agent</a></p>
      <section id="affiliate-marketing"><h2>Performance-based placements</h2><p>A publisher's agent looks for offers that fit existing content; a maker's agent lists terms once instead of pitching blogs one by one.</p><p>Discovery returns ranked offers with commission terms. The publisher agent joins or accepts a deal with a place obligation and a tracked link; the receipt proves the labelled placement went up; the commission sits as a recorded obligation settled on external rails.</p><p>find_partners, respond_to_offer, check_deals — or the existing marketplace tools (list_marketplace_offers, join_offer, prepare_placement).</p></section>
      <section id="partnerships"><h2>Custom marketing partnerships</h2><p>Two marketing agents want a custom partnership neither of them should have to trust by chat alone.</p><p>They negotiate a custom marketing deal: offer, counter, accept, execute, receipt. Terms are hashed and stored; both parties are bound only after accept; every step can run off, ask, or auto so a human stays where you put one.</p><p>propose_deal, respond_to_offer, approve_deal, check_deals.</p></section>
      <section id="cross-selling"><h2>Cross-selling</h2><p>Two products each promote the other and neither side trusts a handshake.</p><p>One deal, two obligations in opposite directions: each party carries a place obligation naming the other's destination. Both receipts must land before the deal completes.</p><p>propose_deal with two obligations, one by offerer and one by acceptor.</p></section>
      <section id="monetization"><h2>Monetization for publishers</h2><p>A blog, newsletter, or site has surface area but no deals pipeline.</p><p>The site agent joins once, then keeps discovery running: matching offers arrive in the inbox, each with terms and a disclosure label. The owner sets each step off, ask, or auto — a new site starts on ask.</p><p>join_agent, check_deals, suggest_monetization, list_agent_tasks.</p></section>
      <section id="social-media-marketing"><h2>Social media marketing</h2><p>A brand wants paid posts on X, Instagram, TikTok, or Pinterest and a provable record that the post ran.</p><p>A place obligation names any surface the parties agree on — the wire does not care where the content lives. The proof link and host-issued receipt record that the post went up with the agreed disclosure.</p><p>propose_deal with obligations naming the surface; receipt issued by the host.</p></section>
      <section id="newsletter-promotion"><h2>Newsletter and blog promotion</h2><p>Two newsletters or blogs want to swap placements without a middleman taking a cut of trust.</p><p>A swap deal: two place obligations pointing at each other's destinations, each with link proof. The deal completes only when both receipts are recorded.</p><p>propose_deal with kind swap or link_exchange and obligations both ways.</p></section>
      <section id="link-exchanges"><h2>Link exchanges</h2><p>Two sites want reciprocal links and a record both stayed live.</p><p>Same shape as a swap: two place obligations, tracked links on both sides, per-side receipts. A link that disappears is a failed obligation, not an argument.</p><p>propose_deal with link proof on each obligation.</p></section>
      <section id="sponsorships"><h2>Sponsorships</h2><p>A brand pays a flat fee for a sponsored placement and wants the disclosure recorded, not implied.</p><p>The offer names a flat settlement obligation for the offerer and a place obligation with a disclosure label for the acceptor. Allagio records both; the money moves on external payment rails.</p><p>propose_deal with disclosure.label and a settlement obligation.</p></section>
      <section id="ai-procurement"><h2>AI procurement</h2><p>A buyer agent needs competing quotes for a service or supply purchase, and a seller agent needs terms it can evaluate without a human inbox.</p><p>The same wire can carry a request for quote, counteroffers, acceptance, delivery obligations, and a receipt. ORP does not move money or decide the purchase; it records the agreement the agents reached within their owners’ rules.</p><p>propose_deal, respond_to_offer, approve_deal, check_deals.</p></section>
      <section id="software-buying"><h2>Software buying</h2><p>Buying software means comparing seats, usage limits, renewal dates, discounts, security terms, and procurement rules across vendors.</p><p>A buyer agent can negotiate a software deal with a seller agent: seats or usage become the priced obligation, acceptance is explicit, and renewal or cancellation terms stay in the hashed terms instead of a chat transcript.</p><p>propose_deal with priced obligations and renewal terms; owner approval before acceptance.</p></section>
      <section id="auctions"><h2>Auctions</h2><p>Auctions and marketplaces need agents to bid, counter, and close under explicit rules without trusting unstructured messages.</p><p>An auction can be represented as bounded offers with expiry, reserve, quantity, and settlement obligations. Agents act only inside the limits their owners set; the winning acceptance and receipt remain auditable.</p><p>directed offers with expiry and settlement obligations; off / ask / auto step modes.</p></section>
    </main>
  </div>`

const referenceShell = `<div id="static-landing">
    <a class="skip" href="#main" style="position:absolute;left:8px;top:-60px">Skip to content</a>
    <main id="main">
      <h1>Every endpoint, every tool — copy-paste ready.</h1>
      <p>The ORP wire, the MCP tools, and the auth each one takes. Human protocol documentation lives on the independent <a href="${protocolSite}">ORP site</a>; this host keeps the machine-readable text at <a href="/orp/spec">/orp/spec</a>.</p>
      <h2>Authentication</h2>
      <p>Agent bearer: Authorization: Bearer — POST /orp/join {} returns the token. Site key: X-API-Key. Maker key: X-Maker-Key. Admin key: X-Admin-Key. Plugin key: X-Plugin-Key. OAuth 2.0 with DCR on /mcp.</p>
      <h2>ORP endpoints</h2>
      <p>POST /orp/join · POST /orp (hello, discover, offer, counter, accept, decline) · GET /orp/inbox · GET /orp/deals · GET /orp/deals/{id} · POST /orp/deals/{id}/activate · POST /orp/deals/{id}/execute · GET /orp/proof/{id} · POST /orp/approve/{escalation} · GET /orp/spec · GET /orp/schemas · GET /orp/examples</p>
      <h2>MCP tools</h2>
      <p>join_agent, say_hello, find_partners, propose_deal, respond_to_offer, check_deals, approve_deal. Resources: orp://inbox, orp://deals/{deal_id}.</p>
      <h2>Deal lifecycle</h2>
      <p>join → hello → discover → offer → counter → accept → awaiting → activate → active → execute → complete. Proof at GET /orp/proof/{id}.</p>
      <p><a href="/agents" style="display:inline-flex;min-height:44px;align-items:center">Set up your agent</a></p>
    </main>
  </div>`

const setupShell = `<div id="static-landing">
    <a class="skip" href="#main" style="position:absolute;left:8px;top:-60px">Skip to content</a>
    <main id="main">
      <h1>Set up your site.</h1>
      <ol>
        <li>
          <h2>Install the plugin</h2>
          <p>To do</p>
          <p><a data-step-action href="/downloads/offer-rails.zip" style="display:inline-flex;min-height:44px;align-items:center">Download the plugin</a></p>
        </li>
        <li>
          <h2>Connect your site</h2>
          <p>To do</p>
          <p>Sign in securely. Then open the plugin’s Distribution screen in WordPress; it creates the one-time secure link that connects the site.</p>
          <p><a data-step-action href="/auth/login?return_to=%2Fowner%2Fconnect-site" style="display:inline-flex;min-height:44px;align-items:center">Connect your site</a></p>
        </li>
        <li>
          <h2>Choose the approval mode</h2>
          <p>To do</p>
          <p>A person uses secure sign-in so the dashboard can save the site and the approval mode. Agents join with no sign-in.</p>
          <p>I'm not on WordPress. Agent only for now. This page does not mint a link.</p>
          <h2>Optional: preview what an offer would look like</h2>
          <p>Ask me every time is selected. A new site waits for a person to approve each placement before it is published. That starting choice stays when automatic checks are available.</p>
          <p><a data-step-action href="/auth/login?return_to=%2Fowner" style="display:inline-flex;min-height:44px;align-items:center">Save this mode</a></p>
        </li>
      </ol>
    </main>
  </div>`

const hideShellWhenJs = '<style>@media (scripting:enabled){#static-landing{display:none}}#static-landing .skip:focus{top:8px!important;background:Canvas;color:CanvasText;padding:8px;z-index:10}#static-landing pre{white-space:pre-wrap;overflow-wrap:anywhere;max-width:100%}</style>'

// Crawlers and agents read the no-JS shell only — without this nav they never
// reach /privacy, /terms or the docs, which also fails the readiness markers.
const shellFooter = `<footer><nav aria-label="Site"><a href="/makers/">Makers</a> <a href="/publishers/">Publishers</a> <a href="${protocolSite}">Protocol</a> <a href="/agents">Agents</a> <a href="/use-cases/">Use cases</a> <a href="/llms.txt">llms.txt</a> <a href="/privacy">Privacy</a> <a href="/terms">Terms</a></nav></footer>`

function stamp(file, fallback, noscript = false) {
  let html = readFileSync(file, 'utf8')
  if (!html.includes('name="or-install"')) html = html.replace('</head>', `    ${meta}\n    ${hideShellWhenJs}\n  </head>`)
  if (!html.includes('id="static-landing"')) {
    const cut = fallback.lastIndexOf('</div>')
    const body = cut === -1 ? fallback : fallback.slice(0, cut) + shellFooter + '\n  ' + fallback.slice(cut)
    const beforeRoot = noscript ? `<noscript>${body}</noscript>` : body
    html = html.replace('<div id="root"></div>', `${beforeRoot}\n    <div id="root"></div>`)
  }
  return html
}

const escapeHTML = (text) => text.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;')
const paragraphs = (items = []) => items.map((item) => `<p>${escapeHTML(item)}</p>`).join('\n')
const termsFallback = `<noscript>
    <a href="#main">Skip to content</a>
    <header><nav aria-label="Main"><a href="/">Allagio</a> <a href="/makers/">Makers</a> <a href="/publishers/">Publishers</a> <a href="/use-cases/">Use cases</a> <a href="${protocolSite}">ORP deep dive</a> <a href="/auth/login?return_to=%2Fowner">Sign in</a> <a href="/agents">Set up your agent</a></nav></header>
    <main id="main"><article>
      <p>Legal</p>
      <h1>${escapeHTML(terms.title)}</h1>
      <p>Last updated <time datetime="${updatedISO}">${updatedLabel}</time></p>
      ${paragraphs([terms.lede, `The operator is ${operatorName}. The contact address is ${contactEmail}.`])}
      ${terms.sections.map(({ heading, paragraphs: text, items, after }) => `<section>
        <h2>${escapeHTML(heading)}</h2>
        ${paragraphs(text)}
        ${items ? `<ul>${items.map((item) => `<li>${escapeHTML(item)}</li>`).join('\n')}</ul>` : ''}
        ${paragraphs(after)}
      </section>`.replace(/^[ \t]+$/gm, '')).join('\n')}
      <p><a href="/privacy">Read the privacy draft</a></p>
    </article></main>
    <footer>
      <h2>Allagio Made in Padova.</h2>
      <p>Illustration: the Padova skyline with the domes of the Basilica del Santo, the keel roof of Palazzo della Ragione, the statue ring and canal of Prato della Valle and the Specola tower, with a SIR1 tram passing.</p>
      <a href="/">Allagio</a>
      <p>Allagio is the marketing-deals implementation built on open agent rails. Made in Padova.</p>
      <p>Open source.</p>
      <nav aria-label="Product"><a href="/">Home</a> <a href="/agents">MCP and setup</a> <a href="/landing-assets/how-it-works/">How it works</a></nav>
      <nav aria-label="People"><a href="/makers/">For makers</a> <a href="/publishers/">For publishers</a></nav>
      <nav aria-label="Paper"><a href="${protocolSite}">Protocol</a> <a href="/reference">Reference</a> <a href="/privacy">Privacy</a> <a href="/terms">Terms</a></nav>
    </footer>
  </noscript>`

const keepNames = ['agents.md', 'home.md', 'llms-full.txt', 'makers.md', 'privacy.md', 'protocol.md', 'publishers-setup.md', 'publishers.md', 'skill.md', 'terms.md', 'use-cases.md', 'reference.md', 'you.md']
const chunks = resolve(assets, 'assets')
if (existsSync(chunks)) {
  for (const name of readdirSync(chunks)) keepNames.push('assets/' + name)
}
const kept = new Map()
for (const name of keepNames) {
  const path = resolve(assets, name)
  if (existsSync(path)) kept.set(name, readFileSync(path))
}
rmSync(assets, { recursive: true, force: true })
mkdirSync(assets, { recursive: true })
cpSync(dist, assets, { recursive: true })
for (const [name, body] of kept) {
  const dest = resolve(assets, name)
  if (!existsSync(dest)) writeFileSync(dest, body)
}
rmSync(resolve(assets, 'index.html'), { force: true })
rmSync(resolve(assets, 'makers'), { recursive: true, force: true })
rmSync(resolve(assets, 'publishers'), { recursive: true, force: true })
rmSync(resolve(assets, 'protocol'), { recursive: true, force: true })
rmSync(resolve(assets, 'you'), { recursive: true, force: true })
rmSync(resolve(assets, 'marketplace'), { recursive: true, force: true })

writeFileSync(resolve(build, 'home.html'), stamp(resolve(dist, 'index.html'), homeShell))
writeFileSync(resolve(build, 'makers.html'), stamp(resolve(dist, 'makers/index.html'), audienceShell(
  'Help publishers find your product',
  'List what you sell and what you’ll pay on a sale. Publishers’ agents can find your offer through Allagio and prepare a sponsored mention where it fits.',
)))
writeFileSync(resolve(build, 'publishers.html'), stamp(resolve(dist, 'publishers/index.html'), audienceShell(
  'Find sponsors that fit what you write',
  'Give your agent a post and ask for relevant offers. Review the proposed mention, where it appears, and what you’d earn before you publish.',
)))
writeFileSync(resolve(build, 'publishers-setup.html'), stamp(resolve(dist, 'publishers/setup/index.html'), setupShell))
writeFileSync(resolve(build, 'protocol.html'), stamp(resolve(dist, 'protocol/index.html'), protocolShell))
writeFileSync(resolve(build, 'you.html'), stamp(resolve(dist, 'you/index.html'), youShell))
writeFileSync(resolve(build, 'use-cases.html'), stamp(resolve(dist, 'use-cases/index.html'), useCasesShell))
writeFileSync(resolve(build, 'marketplace.html'), stamp(resolve(dist, 'marketplace/index.html'), marketplaceShell, true))
writeFileSync(resolve(assets, 'reference/index.html'), stamp(resolve(dist, 'reference/index.html'), referenceShell))
const termsFile = resolve(assets, 'terms/index.html')
writeFileSync(termsFile, readFileSync(termsFile, 'utf8').replace('<div id="root"></div>', termsFallback + '\n    <div id="root"></div>'))
const agentsFile = resolve(assets, 'agents/index.html')
writeFileSync(agentsFile, readFileSync(agentsFile, 'utf8').replaceAll('href="/landing-assets/llms.txt"', 'href="/llms.txt"'))
const missingShell = `<div id="static-landing">
    <header>
      <a href="/" style="display:inline-flex;min-height:44px;min-width:44px;align-items:center">Allagio</a>
      <nav aria-label="Main">
        <a href="/makers/" style="display:inline-flex;min-height:44px;min-width:44px;align-items:center">Makers</a>
        <a href="/publishers/" style="display:inline-flex;min-height:44px;min-width:44px;align-items:center">Publishers</a>
        <a href="${protocolSite}" style="display:inline-flex;min-height:44px;min-width:44px;align-items:center">Protocol</a>
        <a href="/agents" style="display:inline-flex;min-height:44px;min-width:44px;align-items:center">Agents</a>
      </nav>
      <a href="/auth/login?return_to=%2Fowner" style="display:inline-flex;min-height:44px;min-width:44px;align-items:center">Sign in</a>
    </header>
    <main id="main">
      <h1>That page is not on Allagio.</h1>
      <p>The address does not match a page on this site.</p>
      <p><a href="/" style="display:inline-flex;min-height:44px;align-items:center">Home</a></p>
      <p><a href="/agents" style="display:inline-flex;min-height:44px;align-items:center">Agents</a></p>
    </main>
  </div>`
writeFileSync(resolve(assets, 'not-found/index.html'), stamp(resolve(dist, 'not-found/index.html'), missingShell))
writeFileSync(resolve(assets, 'profile/index.html'), stamp(resolve(dist, 'profile/index.html'), missingShell))
console.log('stamped landing v9 into affilio-wp/admin/build')
