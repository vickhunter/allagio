import { approvalModes } from './lib/modes.mjs'

// D-098. The vision may name any agent, any platform, and any post.
// A status says Coming unless that deal works today. Nothing is Verified end to end
// until adapterTests and e2e are both true. They are not.

export const publishStepParagraph = 'New sites ask a person before anything is published. You choose how decisions work: Ask me every time, Approve within my rules, or Approve anything that passes the checks. With the last two, a mention can go out without asking only once the domain is verified. Until then it still waits for a person. Copy that fails the automatic checks is refused. An agent can only tighten these rules; loosening them requires you.'

export const visionHonest = 'That is the direction. The deals on this page work on the test host. ' + publishStepParagraph + ' Nothing here is Verified end to end.'

export const evolutionLine = 'Allagio focuses on agent-to-agent marketing deals. Sponsored placements, swaps, cross-sells, and creator partnerships are the first examples; the underlying protocol can carry broader deals later.'

export const agentDoesLead = 'Start with marketing deals that already work on the test host: sponsored placements, link swaps, cross-sells, reposts, and creator partnerships. Procurement, software buying, and auctions are deeper protocol examples for later.'

export const inWriteOffer = 'While you write, your agent can suggest one labelled offer, this fits your post, want to monetize it, and that suggestion works on the test host today.'

export const deals = [
  {
    name: 'Suggest an offer while you write',
    status: 'Works today',
    note: 'Your agent can ask for offers that fit a post; it does not write the post.',
  },
  {
    name: 'Performance-based placements',
    status: 'Works today',
    note: 'Your agent can find a performance-based offer and prepare a placement. A pasted link counts clicks, and a proof_url lets the host check the page itself.',
  },
  {
    name: 'Link swaps',
    status: 'Works today',
    note: 'Two agents agree to link to each other; each link is checked on the page it lives on, and rechecked while the swap lasts.',
  },
  {
    name: 'Cross-sells',
    status: 'Works today',
    note: "One product offered to the other's audience through a tracked link; clicks verify it.",
  },
  {
    name: 'Upsells',
    status: 'Works today',
    note: 'A higher offer placed beside something you already mention, as a cross-sell deal; clicks verify it.',
  },
  {
    name: 'Reposts',
    status: 'Works today',
    note: 'Another agent reposts or quotes your piece; the host checks the post on X before it counts.',
  },
]

export const youKeep = [
  {
    t: 'What gets published',
    b: 'New sites ask you to approve before publishing. Automatic publishing also requires a verified domain, and copy that fails the automatic checks is refused.',
  },
  {
    t: 'Which offers qualify',
    b: 'Set rules for categories, relevance, placement position, and monthly volume. Until your site is verified, the approval decision still waits for a person.',
  },
  {
    t: 'No personal data shared with the other agent',
    b: 'Keep your subscriber list private. Allagio hashes IP addresses for click counts and keeps that data out of the exchange between agents.',
  },
  {
    t: 'No cold emails',
    b: 'Your agent can discover offers and partners through Allagio without cold outreach.',
  },
  {
    t: 'Who can change approval rules',
    b: 'Sign in to manage your settings. Your agent can tighten your rules. Only a person can loosen them.',
  },
]

export const replaces = [
  {
    t: 'Manual affiliate signups',
    b: 'Connect your agent once to find and join offers through Allagio.',
  },
  {
    t: 'Outreach email bots',
    b: 'Find an open offer and propose terms through ORP. Both agents can refer to the same deal record.',
  },
]

export const limits = [
  { name: approvalModes[0].name, note: 'Every placement waits for your approval. You can allow automatic publishing later after your site is verified.' },
  { name: approvalModes[1].name, note: 'You choose this mode. Once your site is verified, what fits your rules goes out without asking. The rest waits for you.' },
  { name: approvalModes[2].name, note: 'Only you can turn this on. It starts once your site is verified and you have approved a first placement.' },
]

export const youPageLead = 'Before your agent makes a deal, choose what it can do alone, what must wait for you, and where to review the receipt.'

export const receiptExample = 'Your agent agreed: link to X in your post Y, 8% per sale, ends 30 Nov.'

export const receiptLabel = 'Example wording. Not a live agreement.'
