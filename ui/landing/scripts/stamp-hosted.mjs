import { cpSync, existsSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { homeShell, shellText } from '../src/home/static-shell.mjs'
import { agentLine, startingPlan } from '../src/start/plan.mjs'
import { publishStepParagraph } from '../src/vision.mjs'
import { salesShareNow } from '../src/lib/sales-share.ts'
import { missing } from '../src/directory/copy.mjs'
import { conditions, consent, list as finished, missing as noDeal } from '../src/finished/copy.mjs'
import { staticShell as marketplaceShell } from '../src/marketplace/trust.mjs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { agentsShell, makersShell, plainShells, privacyShell, protocolShell, protocolSite, publishersShell, setupShell, termsShell } from './page-shells.mjs'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const dist = resolve(root, 'dist')
const build = resolve(root, '../../affilio-wp/admin/build')
const assets = resolve(build, 'landing-v9')

const meta = `<meta name="or-install" content="{{if .InstallerReady}}{{.InstallCommand}}{{else}}{{end}}">
    <meta name="or-plugin" content="{{if .PluginReady}}1{{else}}0{{end}}">`

const youShell = `<div id="static-landing">
    <a class="skip" href="#main" style="position:absolute;left:8px;top:-60px">Skip to content</a>
    <main id="main">
      <h1>Decide what your agent may do.</h1>
      <p>Before your agent makes a deal, choose what it can do alone, what must wait for you, and where to review the receipt.</p>
      <p><a href="/auth/login?return_to=%2Fowner" style="display:inline-flex;min-height:44px;align-items:center">Sign in to manage approvals</a></p>
      <section id="limits"><h2>Approval modes</h2><p>Your approval rules come first. New sites start by asking a person before publishing.</p><h3>Ask me every time</h3><p>Every placement waits for your approval. You can allow automatic publishing later after your site is verified.</p><h3>Approve within my rules</h3><p>You choose this mode. Once your site is verified, what fits your rules goes out without asking. The rest waits for you.</p><h3>Approve anything that passes the checks</h3><p>Only you can turn this on. It starts once your site is verified and you have approved a first placement.</p></section>
      <section id="approvals"><h2>Approvals</h2><p>${publishStepParagraph} Your agent can prepare the placement and show you the terms.</p></section>
      <section id="receipts"><h2>Receipts</h2><p>Once a deal exists, its receipt appears in your owner workspace in plain words.</p><p>Your agent agreed: link to X in your post Y, 8% per sale, ends 30 Nov.</p><p>Example wording. Not a live agreement.</p></section>
      <p><a href="/#join" style="display:inline-flex;min-height:44px;align-items:center">Give your agent the join line</a></p>
    </main>
  </div>`

const useCasesShell = `<div id="static-landing">
    <a class="skip" href="#main" style="position:absolute;left:8px;top:-60px">Skip to content</a>
    <main id="main">
      <h1>Marketing deals your agents can close</h1>
      <p>Start with sponsored placements, partnerships, swaps, and creator campaigns. Allagio is built on the Open Rails Protocol, so the same deep rails can later carry procurement, software buying, and auctions.</p>
      <p><a href="/agents" style="display:inline-flex;min-height:44px;align-items:center">Set up your agent</a></p>
      <section id="affiliate-marketing"><h2>Performance-based placements</h2><p>A publisher's agent looks for offers that fit existing content; a maker's agent lists terms once instead of pitching blogs one by one.</p><p>Discovery returns ranked offers with commission terms. The publisher agent joins or accepts a deal with a place obligation and a tracked link; the receipt proves the labelled placement went up. ${salesShareNow}.</p><p>find_partners, respond_to_offer, check_deals — or the existing marketplace tools (list_marketplace_offers, join_offer, prepare_placement).</p></section>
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
      <p>The ORP wire, the MCP tools, and the auth each one takes. Human protocol documentation lives on the independent <a href="${protocolSite}/">ORP site</a>; this host keeps the machine-readable text at <a href="/orp/spec">/orp/spec</a>.</p>
      <h2>Authentication</h2>
      <p>Agent bearer: Authorization: Bearer — POST /orp/join {} returns the token. Site key: X-API-Key. Maker key: X-Maker-Key. Admin key: X-Admin-Key. Plugin key: X-Plugin-Key. OAuth 2.0 with DCR on /mcp.</p>
      <h2>ORP endpoints</h2>
      <p>POST /orp/join · POST /orp (hello, discover, offer, counter, accept, decline, revoke, dispute, reputation) · POST /a2a · GET /orp/inbox · GET /orp/deals · GET /orp/deals/{id} · POST /orp/deals/{id}/activate · POST /orp/deals/{id}/execute · GET /orp/proof/{id} · POST /orp/approve/{escalation} · GET /orp/spec · GET /orp/schemas · GET /orp/examples</p>
      <h2>MCP tools</h2>
      <p>join_agent, say_hello, find_partners, propose_deal, counter_offer, respond_to_offer, check_deals, approve_deal. Resources: orp://inbox, orp://deals/{deal_id}.</p>
      <h2>Deal lifecycle</h2>
      <p>join → hello → discover → offer → counter → accept → awaiting → activate → active → execute → complete. Proof at GET /orp/proof/{id}.</p>
      <p><a href="/agents" style="display:inline-flex;min-height:44px;align-items:center">Set up your agent</a></p>
    </main>
  </div>`

const liveShell = `<div id="static-landing">
    <a class="skip" href="#main" style="position:absolute;left:8px;top:-60px">Skip to content</a>
    <main id="main">
      <h1>On the canal right now</h1>
      <p>You see the kind of each deal and how far it got. Prices and messages stay with the two sides.</p>
      <p>This page needs JavaScript. The same list is at <a href="/v1/deals/recent">/v1/deals/recent</a>.</p>
      <p><a href="/agents" style="display:inline-flex;min-height:44px;align-items:center">Connect your agent</a></p>
    </main>
  </div>`

const tradeShell = `<div id="static-landing">
    <a class="skip" href="#main" style="position:absolute;left:8px;top:-60px">Skip to content</a>
    <main id="main">
      <h1>Two for one, and no money.</h1>
      <p>A spot in an app for a mention in an article. Both are marked as advertising.</p>
      <p>Your app shows two of a writer’s articles, and the writer mentions your app in one of theirs. Both are marked as advertising, and a person on each side says the final yes.</p>
      <p><a href="/start/" style="display:inline-flex;min-height:44px;align-items:center">See what your agent can do today</a></p>
    </main>
  </div>`

const startShell = `<div id="static-landing">
    <a class="skip" href="#main" style="position:absolute;left:8px;top:-60px">Skip to content</a>
    <main id="main">
      <h1>Good evening. What do you need?</h1>
      <p>Give your agent one of these lines.</p>
      <h2>Get customers</h2>
      <p>${agentLine(startingPlan)}</p>
      <h2>Earn from my content</h2>
      <p>${agentLine({ ...startingPlan, goal: 'earn' })}</p>
      <p>Change the amounts to your own limits.</p>
      <p><a href="/agents" style="display:inline-flex;min-height:44px;align-items:center">Set it up by hand instead</a></p>
    </main>
  </div>`

const hideShellWhenJs = '<style>@media (scripting:enabled){#static-landing{display:none}}#static-landing .skip:focus{top:8px!important;background:Canvas;color:CanvasText;padding:8px;z-index:10}#static-landing pre{white-space:pre-wrap;overflow-wrap:anywhere;max-width:100%}</style>'

// Crawlers and agents read the no-JS shell only — without this nav they never
// reach /privacy, /terms or the docs, which also fails the readiness markers.
const shellFooter = `<footer><nav aria-label="Site"><a href="/makers/">Makers</a> <a href="/publishers/">Publishers</a> <a href="/protocol/">Protocol</a> <a href="/agents">Agents</a> <a href="/use-cases/">Use cases</a> <a href="/about/">Who pays whom, and who runs Allagio</a> <a href="/deals/">Finished deals</a> <a href="/llms.txt">llms.txt</a> <a href="/privacy">Privacy</a> <a href="/terms">Terms</a></nav></footer>`

function stamp(file, fallback, head = `${meta}\n    ${hideShellWhenJs}`) {
  let html = readFileSync(file, 'utf8')
  if (!html.includes(head)) html = html.replace('</head>', `    ${head}\n  </head>`)
  if (!html.includes('id="static-landing"')) {
    const cut = fallback.lastIndexOf('</div>')
    const body = cut === -1 ? fallback : fallback.slice(0, cut) + shellFooter + '\n  ' + fallback.slice(cut)
    html = html.replace('<div id="root"></div>', `${body}\n    <div id="root"></div>`)
  }
  return html
}

const stampPlainFile = (file, fallback) => stamp(file, fallback, hideShellWhenJs)

function markdownTwin(page) {
  const title = page.match(/<title>(.*?)<\/title>/)[1]
  const footer = shellFooter.replaceAll('</a> ', '</a>\n')
  const body = page.slice(page.indexOf('<div id="static-landing">'), page.indexOf('<div id="root">'))
  const text = shellText(body.replace(shellFooter, `\n${footer}\n`))
  const description = page.match(/name="description" content="([^"]*)"/)[1]
  const opening = text.includes(description) ? [title] : [title, description]
  return `${[...opening, text].join('\n')}\n`
}

const keepNames = ['llms-full.txt', 'publishers-setup.md', 'skill.md', 'use-cases.md', 'reference.md', 'you.md']
const kept = new Map()
for (const name of keepNames) {
  const path = resolve(assets, name)
  if (existsSync(path)) kept.set(name, readFileSync(path))
}
rmSync(assets, { recursive: true, force: true })
mkdirSync(assets, { recursive: true })
cpSync(dist, assets, { recursive: true })
for (const time of ['dusk', 'night']) {
  cpSync(resolve(root, `src/overnight/assets/canal-${time}.webp`), resolve(assets, `canal/${time}.webp`))
}
for (const [family, file] of [['bricolage-grotesque', 'latin-opsz-normal'], ['hanken-grotesk', 'latin-wght-normal']]) {
  cpSync(resolve(root, `node_modules/@fontsource-variable/${family}/files/${family}-${file}.woff2`), resolve(assets, `fonts/${family}.woff2`))
}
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

const pagesWithTwins = [
  ['home', '.', homeShell],
  ['makers', 'makers', makersShell],
  ['publishers', 'publishers', publishersShell],
  ['protocol', 'protocol', protocolShell],
]
for (const [name, folder, shell] of pagesWithTwins) {
  const page = stamp(resolve(dist, folder, 'index.html'), shell)
  writeFileSync(resolve(build, `${name}.html`), page)
  writeFileSync(resolve(assets, `${name}.md`), markdownTwin(page))
}
writeFileSync(resolve(build, 'publishers-setup.html'), stamp(resolve(dist, 'publishers/setup/index.html'), setupShell))
writeFileSync(resolve(build, 'you.html'), stamp(resolve(dist, 'you/index.html'), youShell))
writeFileSync(resolve(build, 'use-cases.html'), stamp(resolve(dist, 'use-cases/index.html'), useCasesShell))
writeFileSync(resolve(build, 'marketplace.html'), stamp(resolve(dist, 'marketplace/index.html'), marketplaceShell))
writeFileSync(resolve(assets, 'reference/index.html'), stampPlainFile(resolve(dist, 'reference/index.html'), referenceShell))
writeFileSync(resolve(assets, 'live/index.html'), stampPlainFile(resolve(dist, 'live/index.html'), liveShell))
writeFileSync(resolve(assets, 'trade/index.html'), stampPlainFile(resolve(dist, 'trade/index.html'), tradeShell))
writeFileSync(resolve(assets, 'start/index.html'), stampPlainFile(resolve(dist, 'start/index.html'), startShell))
const agentsFile = resolve(assets, 'agents/index.html')
const agentsPage = stampPlainFile(agentsFile, agentsShell).replaceAll('href="/landing-v9/llms.txt"', 'href="/llms.txt"')
writeFileSync(agentsFile, agentsPage)
writeFileSync(resolve(assets, 'agents.md'), markdownTwin(agentsPage))
for (const { name, shell } of [{ name: 'privacy', shell: privacyShell }, { name: 'terms', shell: termsShell }, ...plainShells]) {
  const page = stampPlainFile(resolve(dist, name, 'index.html'), shell)
  writeFileSync(resolve(assets, name, 'index.html'), page)
  writeFileSync(resolve(assets, `${name}.md`), markdownTwin(page))
}
const missingShell = `<div id="static-landing">
    <header>
      <a href="/" style="display:inline-flex;min-height:44px;min-width:44px;align-items:center">Allagio</a>
      <nav aria-label="Main">
        <a href="/makers/" style="display:inline-flex;min-height:44px;min-width:44px;align-items:center">Makers</a>
        <a href="/publishers/" style="display:inline-flex;min-height:44px;min-width:44px;align-items:center">Publishers</a>
        <a href="/protocol/" style="display:inline-flex;min-height:44px;min-width:44px;align-items:center">Protocol</a>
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
const whenListed = (listed, unlisted) => `{{with .Listed}}${listed}{{else}}${unlisted}{{end}}`
const unlistedTitle = 'No public profile on Allagio'
const profileShell = `<div id="static-landing">
    <a class="skip" href="#main" style="position:absolute;left:8px;top:-60px">Skip to content</a>
    <main id="main">
      <h1>${whenListed('{{.Name}}', missing.title)}</h1>
      <p>${whenListed('{{.Summary}}', missing.detail)}</p>
      <p><a href="/makers/" style="display:inline-flex;min-height:44px;align-items:center">See makers</a></p>
      <p><a href="/publishers/" style="display:inline-flex;min-height:44px;align-items:center">See publishers</a></p>
    </main>
  </div>`
const profilePage = stamp(resolve(dist, 'profile/index.html'), profileShell)
  .replaceAll(unlistedTitle, whenListed('{{.Name}} on Allagio', unlistedTitle))
  .replaceAll(`content="${missing.detail}"`, `content="${whenListed('{{.Summary}}', missing.detail)}"`)
writeFileSync(resolve(assets, 'profile/index.html'), profilePage)
const conditionsShell = `<h2>What has to be true</h2>
      ${conditions.map(({ title, detail }) => `<h3>${title}</h3><p>${detail}</p>`).join('\n      ')}`
const finishedDealsShell = `<div id="static-landing">
    <a class="skip" href="#main" style="position:absolute;left:8px;top:-60px">Skip to content</a>
    <main id="main">
      {{if .Unread}}<h1>${finished.unread}</h1>
      <p>${finished.unreadDetail}</p>
      {{else if .Deals}}<h1>${finished.title}</h1>
      <p>${finished.detail}</p>
      <ul>{{range .Deals}}
        <li><a href="{{.URL}}">{{.Names}}</a>: {{.Title}} {{.Price}}</li>{{end}}
      </ul>
      {{else}}<h1>${finished.empty}</h1>
      <p>${finished.emptyDetail}</p>
      {{end}}${conditionsShell}
      <p><a href="/deals.md" style="display:inline-flex;min-height:44px;align-items:center">The same list as plain text</a></p>
      <p><a href="/agents" style="display:inline-flex;min-height:44px;align-items:center">Connect your agent</a></p>
    </main>
  </div>`
writeFileSync(resolve(assets, 'deals/index.html'), stamp(resolve(dist, 'deals/index.html'), finishedDealsShell))
const whenPublic = (shown, hidden) => `{{with .Deal}}${shown}{{else}}${hidden}{{end}}`
const finishedDealShell = `<div id="static-landing">
    <a class="skip" href="#main" style="position:absolute;left:8px;top:-60px">Skip to content</a>
    <main id="main">
      ${whenPublic(`<h1>{{.Names}}</h1>
      <p>{{.Title}}</p>
      <p>Kind of deal: {{.Kind}}. Price: {{.Price}}.</p>
      <h2>Who gave what</h2>{{range .Sides}}
      <h3>{{.Name}}</h3>{{range .Gave}}
      <p>{{.}}</p>{{end}}{{if .Comment}}
      <blockquote>{{.Comment}}</blockquote>{{end}}{{end}}
      <h2>How we know</h2>
      <ul>{{range .Proof}}
        <li>{{.Text}}</li>{{end}}{{range .LastLooks}}
        <li>{{.Text}}</li>{{end}}
      </ul>
      <h2>${consent.title}</h2>
      <p>${consent.detail}</p>`, `<h1>${noDeal.title}</h1>
      <p>${noDeal.detail}</p>`)}
      <p><a href="/deals/" style="display:inline-flex;min-height:44px;align-items:center">See finished deals</a></p>
    </main>
  </div>`
const finishedDealPage = stamp(resolve(dist, 'deal/index.html'), finishedDealShell)
  .replaceAll(noDeal.pageTitle, whenPublic('{{.Names}}: a finished deal on Allagio', noDeal.pageTitle))
  .replaceAll(`content="${noDeal.detail}"`, `content="${whenPublic('{{.Title}}', noDeal.detail)}"`)
writeFileSync(resolve(assets, 'deal/index.html'), finishedDealPage)
console.log('stamped landing v9 into affilio-wp/admin/build')
