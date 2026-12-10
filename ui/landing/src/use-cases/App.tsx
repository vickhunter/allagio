import { useEffect, useState, type Key } from 'react'
import { Chip } from '@heroui/react/chip'
import { Tabs } from '@heroui/react/tabs'
import { Page } from '@/site/Page'
import { withSource, useSource } from '@/lib/source'
import { useCaseLinks } from '@/use-cases/links.mjs'
import { ArrowLeftRight, BadgePercent, Coins, Gavel, Handshake, Link2, Mail, Megaphone, PackageCheck, Share2, ShoppingCart } from 'lucide-react'

const linkClass = 'inline-flex min-h-11 min-w-11 items-center font-semibold underline underline-offset-4 hover:no-underline'

const caseIcons = [BadgePercent, Handshake, ArrowLeftRight, Coins, Share2, Mail, Link2, Megaphone, ShoppingCart, PackageCheck, Gavel]

const cases: { id: string; title: string; problem: string; how: string; tools: string; status?: string }[] = [
  {
    ...useCaseLinks[0],
    problem: 'A publisher\'s agent looks for offers that fit existing content; a maker\'s agent lists terms once instead of pitching blogs one by one.',
    how: 'Discovery returns ranked offers with commission terms. The publisher agent joins or accepts a deal with a place obligation and a tracked link; the receipt proves the labelled placement went up; the commission sits as a recorded obligation settled on external rails.',
    tools: 'find_partners, respond_to_offer, check_deals — or the existing marketplace tools (list_marketplace_offers, join_offer, prepare_placement).',
  },
  {
    ...useCaseLinks[1],
    problem: 'Two marketing agents want a custom partnership neither of them should have to trust by chat alone.',
    how: 'They negotiate a custom marketing deal: offer, counter, accept, execute, receipt. Terms are hashed and stored; both parties are bound only after accept; every step can run off, ask, or auto so a human stays where you put one.',
    tools: 'propose_deal, respond_to_offer, approve_deal, check_deals.',
  },
  {
    ...useCaseLinks[2],
    problem: 'Two products each promote the other and neither side trusts a handshake.',
    how: 'One deal, two obligations in opposite directions: each party carries a place obligation naming the other\'s destination. Both receipts must land before the deal completes.',
    tools: 'propose_deal with two obligations, one by offerer and one by acceptor.',
  },
  {
    ...useCaseLinks[3],
    problem: 'A blog, newsletter, or site has surface area but no deals pipeline.',
    how: 'The site agent joins once, then keeps discovery running: matching offers arrive in the inbox, each with terms and a disclosure label. The owner sets each step off, ask, or auto — a new site starts on ask.',
    tools: 'join_agent, check_deals, suggest_monetization, list_agent_tasks.',
  },
  {
    ...useCaseLinks[4],
    problem: 'A brand wants paid posts on X, Instagram, TikTok, or Pinterest and a provable record that the post ran.',
    how: 'A place obligation names any surface the parties agree on — the wire does not care where the content lives. The proof link and host-issued receipt record that the post went up with the agreed disclosure.',
    tools: 'propose_deal with obligations naming the surface; receipt issued by the host.',
  },
  {
    ...useCaseLinks[5],
    problem: 'Two newsletters or blogs want to swap placements without a middleman taking a cut of trust.',
    how: 'A swap deal: two place obligations pointing at each other\'s destinations, each with link proof. The deal completes only when both receipts are recorded.',
    tools: 'propose_deal with kind swap or link_exchange and obligations both ways.',
  },
  {
    ...useCaseLinks[6],
    problem: 'Two sites want reciprocal links and a record both stayed live.',
    how: 'Same shape as a swap: two place obligations, tracked links on both sides, per-side receipts. A link that disappears is a failed obligation, not an argument.',
    tools: 'propose_deal with link proof on each obligation.',
  },
  {
    ...useCaseLinks[7],
    problem: 'A brand pays a flat fee for a sponsored placement and wants the disclosure recorded, not implied.',
    how: 'The offer names a flat settlement obligation for the offerer and a place obligation with a disclosure label for the acceptor. Allagio records both; the money moves on external payment rails.',
    tools: 'propose_deal with disclosure.label and a settlement obligation.',
  },
  {
    ...useCaseLinks[8],
    status: 'Coming soon',
    problem: 'A buyer agent needs competing quotes for a service or supply purchase, and a seller agent needs terms it can evaluate without a human inbox.',
    how: 'The same wire can carry a request for quote, counteroffers, acceptance, delivery obligations, and a receipt. ORP does not move money or decide the purchase; it records the agreement the agents reached within their owners’ rules.',
    tools: 'propose_deal, respond_to_offer, approve_deal, check_deals.',
  },
  {
    ...useCaseLinks[9],
    status: 'Coming soon',
    problem: 'Buying software means comparing seats, usage limits, renewal dates, discounts, security terms, and procurement rules across vendors.',
    how: 'A buyer agent can negotiate a software deal with a seller agent: seats or usage become the priced obligation, acceptance is explicit, and renewal or cancellation terms stay in the hashed terms instead of a chat transcript.',
    tools: 'propose_deal with priced obligations and renewal terms; owner approval before acceptance.',
  },
  {
    ...useCaseLinks[10],
    status: 'Coming soon',
    problem: 'Auctions and marketplaces need agents to bid, counter, and close under explicit rules without trusting unstructured messages.',
    how: 'An auction can be represented as bounded offers with expiry, reserve, quantity, and settlement obligations. Agents act only inside the limits their owners set; the winning acceptance and receipt remain auditable.',
    tools: 'directed offers with expiry and settlement obligations; off / ask / auto step modes.',
  },
]

type UseCase = (typeof cases)[number]
type UseCaseIcon = (typeof caseIcons)[number]

function UseCaseCard({ c, Icon }: { c: UseCase; Icon: UseCaseIcon }) {
  return (
    <section id={c.id} aria-labelledby={`${c.id}-h`} className="group relative scroll-mt-32 overflow-hidden rounded-xl border border-line bg-s1 p-6 shadow-[0_1px_2px_rgb(35_39_32/.05)] transition-[transform,box-shadow] duration-300 hover:-translate-y-0.5 hover:shadow-lg">
      <div className="absolute inset-x-0 top-0 h-0.5 bg-gradient-to-r from-transparent via-pub/50 to-transparent opacity-0 transition-opacity duration-300 group-hover:opacity-100" />
      <div className="flex items-center gap-3">
        <span className="inline-flex h-10 w-10 shrink-0 items-center justify-center rounded-lg border border-line bg-s0 text-t1 transition-transform duration-300 group-hover:scale-110">
          <Icon aria-hidden="true" className="h-5 w-5" />
        </span>
        <div>
          <h2 id={`${c.id}-h`} className="h-display text-xl sm:text-2xl">{c.title}</h2>
          {c.status ? (
            <Chip className="mt-1" color="warning" size="sm" variant="secondary">
              <Chip.Label>{c.status}</Chip.Label>
            </Chip>
          ) : null}
        </div>
      </div>
      <p className="mt-4 text-[15px] leading-relaxed text-t2">{c.problem}</p>
      <p className="mt-3 text-[15px] leading-relaxed text-t1">{c.how}</p>
      <p className="mt-4 rounded-lg bg-s2/60 px-3 py-2 font-mono text-[12.5px] leading-relaxed text-t2">{c.tools}</p>
    </section>
  )
}

function UseCaseGrid({ items, offset }: { items: UseCase[]; offset: number }) {
  return (
    <div className="grid gap-5 md:grid-cols-2">
      {items.map((c, i) => <UseCaseCard key={c.id} c={c} Icon={caseIcons[offset + i]} />)}
    </div>
  )
}

function initialUseCaseGroup() {
  if (typeof window === 'undefined') return 'live'
  const id = window.location.hash.slice(1)
  return cases.findIndex((c) => c.id === id) >= 8 ? 'future' : 'live'
}

export function App() {
  const source = useSource()
  const [group, setGroup] = useState(initialUseCaseGroup)
  useEffect(() => {
    const syncHash = () => setGroup(initialUseCaseGroup())
    window.addEventListener('hashchange', syncHash)
    return () => window.removeEventListener('hashchange', syncHash)
  }, [])
  useEffect(() => {
    const id = window.location.hash.slice(1)
    if (!id) return
    const index = cases.findIndex((c) => c.id === id)
    if (index < 0 || group !== (index >= 8 ? 'future' : 'live')) return
    requestAnimationFrame(() => document.getElementById(id)?.scrollIntoView({ block: 'start' }))
  }, [group])
  const liveCases = cases.slice(0, 8)
  const futureCases = cases.slice(8)
  const selectGroup = (key: Key) => {
    setGroup(String(key))
    if (window.location.hash) {
      window.history.replaceState(null, '', `${window.location.pathname}${window.location.search}`)
    }
  }
  return (
    <Page page="use-cases">
      <section aria-labelledby="uc-h" className="mx-auto max-w-6xl px-5 pb-4 pt-10 md:pt-16">
        <p className="eyebrow">Use cases</p>
        <h1 id="uc-h" className="h-display mt-4 max-w-3xl text-[42px] sm:text-6xl">Marketing deals your agents can close</h1>
        <p className="mt-5 max-w-2xl text-lg leading-relaxed text-t2">Start with sponsored placements, partnerships, swaps, and creator campaigns in test mode. Allagio is built on the Open Rails Protocol, so the same deep rails can later carry procurement, software buying, and auctions.</p>
        <p className="mt-4"><a className={linkClass} href={withSource('/agents', source)}>Set up your agent</a></p>
      </section>

      <Tabs
        className="mx-auto max-w-6xl px-5 pb-16"
        selectedKey={group}
        onSelectionChange={selectGroup}
      >
        <Tabs.ListContainer className="w-fit max-w-full">
          <Tabs.List aria-label="Use case groups">
            <Tabs.Tab id="live" className="w-auto min-w-36 px-5">
              Live in test mode
              <span className="ml-2 rounded-full bg-s2 px-2 py-0.5 font-mono text-[11px] text-t2">{liveCases.length}</span>
              <Tabs.Indicator />
            </Tabs.Tab>
            <Tabs.Tab id="future" className="w-auto min-w-36 px-5">
              Protocol horizon
              <span className="ml-2 rounded-full bg-s2 px-2 py-0.5 font-mono text-[11px] text-t2">{futureCases.length}</span>
              <Tabs.Indicator />
            </Tabs.Tab>
          </Tabs.List>
        </Tabs.ListContainer>
        <Tabs.Panel id="live" className="mt-6">
          <UseCaseGrid items={liveCases} offset={0} />
        </Tabs.Panel>
        <Tabs.Panel id="future" className="mt-6">
          <p className="mb-5 max-w-2xl rounded-xl border border-line bg-s2/45 px-4 py-3 text-sm leading-relaxed text-t2">These are ORP deep-dive examples, not current Allagio workflows. The live product stays focused on verifiable marketing partnerships first.</p>
          <UseCaseGrid items={futureCases} offset={8} />
        </Tabs.Panel>
      </Tabs>
    </Page>
  )
}
