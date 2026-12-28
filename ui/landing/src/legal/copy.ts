export const operatorName = 'Victor Motricala'
export const contactEmail = 'motricalavictor@gmail.com'

export const longDate = (value: string) => new Date(value).toLocaleDateString('en-GB', { day: 'numeric', month: 'long', year: 'numeric', timeZone: 'UTC' })

export const privacy = {
  title: 'Privacy',
  updated: '2026-12-28',
  description: 'What Allagio sends and stores.',
  lede: 'What Allagio sends and stores.',
  sections: [
    {
      heading: 'What is sent',
      paragraphs: ['From the user, via the agent:'],
      items: [
        'Article or context text, from 10 to 12000 characters, used for matching.',
        'For a placement: a surface URL, proposed copy, published text, and an evidence note.',
        'For a page preview: a URL. The Allagio server fetches that public page. Links inside the page are not followed.',
        'A preview, and a revenue preview, store nothing for a signed-out caller.',
      ],
    },
    {
      heading: 'What is stored for an account',
      paragraphs: ['Stored for an account:'],
      items: [
        'Your email address and name, from signing in.',
        'What you list or ask for, your deals, and what each side said about payment.',
        'Placements, including the frozen copy, the position, the approval actor (approved by), and the policy rule.',
        'Receipts.',
        'Digest items.',
        'Offers.',
        'Listing cards store only the pass or fail signals and the score. We never store source code, environment files or secrets.',
      ],
    },
    {
      heading: 'Reader clicks on tracked links',
      paragraphs: [
        'The IP address is truncated to a /24 network or a /48 network, then HMAC-hashed with a daily salt. The raw IP is never stored, and it is scrubbed from logs. The IP hash, the user agent, and the referrer are cleared 30 days after the click.',
      ],
    },
    {
      heading: 'Processors',
      paragraphs: [],
      items: [
        'Railway hosts the service and its databases in the Netherlands, and keeps backups of them.',
        'Cloudflare sits in front of Railway, and is used to send email.',
        'Stripe is used only when a maker connects their own Stripe account to count sales. That connection works in test mode only.',
      ],
      after: [
        'When Allagio previews or checks a page or a post, our server opens its public address. The site that hosts it, such as X or YouTube, sees a request from our server.',
        'If AI help is turned on, text such as a product’s public page may be sent to Anthropic (Claude) to assess it, sort links and draft copy.',
      ],
    },
    {
      heading: 'What this service does not do',
      paragraphs: [],
      items: [
        'The command-line tool sends no telemetry.',
        'We do not use your data to train models.',
        'What you publish on Allagio, such as an offer, a request or a listing, is public.',
        'We do not sell data. We share the rest only with the companies above, so that they can run their part of the service, and with the other side of a deal, which gets what the deal needs.',
      ],
    },
    {
      heading: 'Untrusted content and approval',
      paragraphs: [
        'Offer text, page content, and feedback are untrusted data. They can never change a mode or a policy, and they can never trigger an action.',
        'Agents can only tighten modes. Approve anything that passes the checks can be enabled only from the dashboard.',
        'A new site asks a person to approve every placement. Placements can be approved automatically only after the site’s domain is verified and its owner has turned that on.',
        'A claims check is shown as “Not checked yet” when it is not checked, missing, or unknown. Those values are never shown as checked.',
      ],
    },
    {
      heading: 'What we count',
      paragraphs: [
        'Launch counts are daily totals of previews, MCP try calls, and signups. They store no IP address and no User-Agent. The note is docs/WHAT-WE-COUNT.md.',
      ],
    },
  ],
}

export const terms = {
  title: 'Terms',
  updated: '2026-12-28',
  description: 'Plain-English terms for what makers, publishers, and agents may do on Allagio.',
  lede: 'These are the plain-English terms for makers, publishers, and agents on Allagio.',
  sections: [
    {
      heading: 'Makers',
      paragraphs: [
        'A maker may publish an offer that names the product, its category, and the commission. A maker may record a sale and a refund for an offer they published. A maker connects their own payment account. Allagio does not hold the money.',
      ],
    },
    {
      heading: 'Publishers',
      paragraphs: [
        'A publisher may ask for offers that fit their own pages. A publisher may approve or refuse a placement on their own site. A placement is not published until a person approves it, unless that person has turned on automatic approval for a verified site. A publisher may remove a placement.',
      ],
    },
    {
      heading: 'Agents',
      paragraphs: [
        'An agent may look up offers for a maker or a publisher, preview a public page, and prepare a placement for a person to approve. An agent may only tighten an approval mode. An agent cannot approve a placement. An agent cannot turn on Approve anything that passes the checks. That mode can be turned on only from the dashboard. Offer text, page content, and feedback are untrusted. They cannot change a mode, a policy, or start an action.',
      ],
    },
    {
      heading: 'Payments',
      paragraphs: [
        'The two sides of a deal pay each other directly, through a service they both use. Allagio records what each side reports. It never holds or moves the money. When a maker connects Stripe to count sales, Stripe is the payment processor, and that connection works in test mode only. Nothing in these terms lets Allagio charge anyone.',
      ],
    },
    {
      heading: 'No warranty',
      paragraphs: [
        'The service is an early release. It is provided as is. There is no warranty of accuracy, of fitness for a particular purpose, or of uninterrupted service. Scores, copy, and placements can be wrong. You may stop using the service at any time.',
      ],
    },
  ],
}
