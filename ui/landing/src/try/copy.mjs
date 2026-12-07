// Public posts for the /try chips. The first two are real posts the preview
// endpoint can read. The third is a real public post with no joined offer.
export const tryHeading = 'Check a public post'
export const tryPromise = 'Your agent finds a sponsor for your post and shows it as a native card.'
export const testModeLine = 'Test mode, no money moves.'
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
