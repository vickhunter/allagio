import { canonicalPostKey } from '../home/default-feed.mjs'

export const exampleOfferLabel = 'Example sponsor card from public program info'
export const exampleOfferNote = 'No live affiliate link is attached yet. This example shows how a matched sponsor card renders.'

const examples = [
  {
    url: 'https://www.victormotricala.it/ai/connettori-plugin-claude',
    name: 'Brevo',
    blurb: 'Email and CRM for publishers.',
    applyUrl: 'https://www.brevo.com/partners/affiliates/',
  },
  {
    url: 'https://www.victormotricala.it/ai/cursor-meetup-h-farm',
    name: 'Later',
    blurb: 'Social scheduling for publishers.',
    applyUrl: 'https://later.com/affiliate-program/',
  },
  {
    url: 'https://www.victormotricala.it/ai/qwen-4-max',
    name: 'Leadpages',
    blurb: 'Landing pages for publishers.',
    applyUrl: 'https://ap.leadpages.com/',
  },
  {
    url: 'https://www.victormotricala.it/ai/mcp-server',
    name: 'Instapage',
    blurb: 'Landing pages for campaigns.',
    applyUrl: 'https://instapage.com/affiliate',
  },
  {
    url: 'https://x.com/VictorMotricala/status/2120200364754432397',
    name: 'ElevenLabs',
    blurb: 'Voice generation for creators.',
    applyUrl: 'https://elevenlabs.io/affiliates',
  },
]

const byCanonicalUrl = new Map(examples.map((offer) => [canonicalPostKey(offer.url), offer]))

export function exampleOfferFor(url) {
  const offer = byCanonicalUrl.get(canonicalPostKey(url))
  if (!offer) return null
  return {
    id: `example-${offer.name.toLowerCase()}`,
    name: offer.name,
    blurb: offer.blurb,
    applyUrl: offer.applyUrl,
    example: true,
    exampleLabel: exampleOfferLabel,
  }
}
