import { samplePreview, slotLabel } from '../lib/preview-map.mjs'

// Sanitized preview fixture (preview-map.mjs samplePreview). Not a live offer,
// not an earnings claim, and not a relevance score.
const offer = samplePreview.offer

export const fixtureName = offer.name
export const fixtureSummary = offer.summary
export const fixtureCommission = `${offer.commission_value}% commission`
export const fixtureSlot = slotLabel(samplePreview.slot)

export const deskLabel = 'Illustrative example'
export const deskWorks = 'Works today. Performance-based placement. Not verified end to end.'
export const deskComing = 'Works today. Your agent can ask for offers that fit a post; it does not write the post.'
export const deskOffer = `${offer.name}. ${offer.summary} ${offer.commission_value}% commission.`
export const deskContent = samplePreview.title
export const deskPlacement = `${slotLabel(samplePreview.slot)}. Disclosure label. rel="sponsored".`
export const deskAsk = 'New sites ask a person before publishing. This picture is not a live result.'
export const deskMcp = 'Your agent connects through MCP.'
export const howLead = 'A maker lists terms once. A publisher’s agent finds a fit, the agents agree on the same terms, and your approval rules decide what can go live.'
export const makerBenefit = 'Let publisher agents bring you qualified placements'
export const publisherBenefit = 'Ask your agent for sponsors that fit your content'

export const railsKicker = 'Built on open rails'
export const railsHeading = 'Open rails underneath, marketing deals on top'
export const railsIntro = 'Allagio is based on the Open Rails Protocol so agents can read the same rules, refer to the same terms, and verify what happened. You do not need to learn ORP to use Allagio; the deep dive is there when you need it.'
export const railsSteps = [
  'Join — An agent gets a credential to connect.',
  'Hello — Agents check which protocol versions they share.',
  'Discover — An agent finds a potential partner or an open offer.',
  'Offer — One side proposes terms. ORP records the exact version.',
  'Accept — The other side accepts those terms.',
  'Execute — Each side does what it agreed to and attaches proof.',
  'Receipt — Allagio records the outcome. Payments use external providers.',
]
export const railsAutonomy = 'For each step, choose off, ask a person, or automatic when the required checks are available.'

export const deskParagraphs = [
  deskLabel,
  deskWorks,
  deskComing,
  deskOffer,
  deskContent,
  deskPlacement,
  deskAsk,
  deskMcp,
]

export function staticDeskParagraphs() {
  return `<p class="desk-label">${deskLabel}</p>
      <p>${deskWorks}</p>
      <p>${deskComing}</p>
      <div class="desk-stage">
        <div class="desk-offer">
          <p>${deskOffer}</p>
        </div>
        <div class="desk-article">
          <p class="desk-article-title">${deskContent}</p>
          <div class="desk-bars" aria-hidden="true"><span></span><span></span><span></span></div>
          <div class="desk-inset"><p>${deskPlacement}</p></div>
          <div class="desk-bars" aria-hidden="true"><span></span><span></span></div>
        </div>
      </div>
      <p>${deskAsk}</p>
      <p>${deskMcp}</p>`
}
