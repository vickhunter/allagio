export const tryHeading = 'Try a WordPress sponsorship'
export const tryPromise = 'Find a sponsor, negotiate the commission, and approve a placement in under 60 seconds. No signup required.'
export const testModeLine = 'Test mode, no money moves.'
export const stageNames = ['Match', 'Counteroffer', 'Approval pause', 'Receipt']
export const approvalLine = 'Nothing publishes without your approval.'
export const receiptNotice = 'This was simulated — nothing was published and no money moved.'

export const tutorials = [
  {
    id: 'wp-staging',
    title: 'Set up a WordPress staging site',
    topic: 'Staging',
    maker: 'Sandbox Tools',
    product: 'Staging Snapshot Kit',
    price: '$49',
    fit: 'The kit creates a snapshot before you test plugin updates, a step already covered in this tutorial.',
    placement: 'Before updating a plugin in staging, use the Staging Snapshot Kit to save a restore point you can roll back to.',
    link: 'https://sponsors.example/go/wp-staging',
  },
  {
    id: 'wp-rest-api',
    title: 'Build a custom WordPress REST API endpoint',
    topic: 'REST API',
    maker: 'Request Forge',
    product: 'API Test Desk',
    price: '$39',
    fit: 'The desktop tool saves repeatable requests for testing the custom endpoint and its permission checks.',
    placement: 'Use API Test Desk to save and rerun the authenticated and unauthenticated requests from this tutorial.',
    link: 'https://sponsors.example/go/wp-rest-api',
  },
]

export const dealTerms = { initialCommission: 20, commission: 25, refundDays: 14 }

// Optional public-post preview.
export const pasteLabel = 'Public post link'
export const pastePlaceholder = 'https://'
export const submitLabel = 'Check this post'
export const chipGroupLabel = 'Posts to check'
export const emptyNext = 'Paste a public post link and press Enter.'
export const loadingLine = 'Reading that post.'
export const loadingNext = 'The card shows here when the read finishes.'
export const noOfferLine = 'No offer for this post yet.'
export const noOfferNext = 'Paste another public post, or set up your agent to ask for one.'
export const detailsSummary = 'What you can do with this card'
export const detailsBody = 'Your agent can prepare this placement. You approve it before it goes on the post.'
export const setupLinkLabel = 'Set up your agent'
export const feedbackLabel = 'Tell me what broke'
export const feedbackHref = 'https://github.com/vickhunter/allagio/issues/new?template=try-feedback.yml'

// Public posts for the preview chips. The third has no joined offer.
export const tryPosts = [
  {
    id: 'fable',
    url: 'https://x.com/VictorMotricala/status/2120200364754432397',
    label: 'Fable post',
    hint: 'ElevenLabs',
  },
  {
    id: 'mcp',
    url: 'https://www.victormotricala.it/ai/mcp-server',
    label: 'MCP server post',
    hint: 'Public blog',
  },
  {
    id: 'none',
    url: 'https://x.com/jack/status/20',
    label: 'No offer yet',
    hint: 'Public post, no sponsor',
  },
]
