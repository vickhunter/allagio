// Shared copy for the preview section. One disclosure, slot-shaped cards,
// and no invented person, brand, or count.

export const pastePlaceholder = 'Paste a public post link'

export const previewSectionCopy = {
  kicker: 'On your post',
  heading: 'Preview a sponsored placement',
  lead: 'Paste a public post link to see it as your readers will.',
  disclosure: 'This is a preview. Allagio is in test mode and moves no money.',
  tryLabel: 'Check a public post',
}

const emptyMock = {
  author: '',
  handle: '',
  title: '',
  body: '',
  offer: '',
  meta: '',
}

export const offerSlotLabel = 'Offer slot'

export const showcaseCopy = {
  tabsLabel: 'Channels',
  slotNote: 'Your agent picks the offer. You approve it before it goes on the post.',
  feedLabel: 'Public posts your agent can check',
  emptyPrompt: 'Paste a link above to see your post here',
  unsupported: "This channel can't be read yet.",
  unsupportedNext: 'Paste a public post from X, YouTube, a newsletter, a blog, or a podcast.',
  mismatchX: 'This looks like an X post. Open the X tab to preview it.',
  mismatchYouTube: 'This looks like a YouTube video. Open the YouTube tab to preview it.',
  mismatchPage: 'This looks like a web page. Open the Newsletter, Blog, or Podcast tab to preview it.',
  platforms: [
    { id: 'x', name: 'X', mock: emptyMock },
    { id: 'pinterest', name: 'Pinterest', mock: emptyMock },
    { id: 'instagram', name: 'Instagram', mock: emptyMock },
    { id: 'facebook', name: 'Facebook', mock: emptyMock },
    { id: 'tiktok', name: 'TikTok', mock: emptyMock },
    { id: 'youtube', name: 'YouTube', mock: emptyMock },
    { id: 'newsletter', name: 'Newsletter', mock: emptyMock },
    { id: 'blog', name: 'Blog', mock: emptyMock },
    { id: 'podcast', name: 'Podcast', mock: emptyMock },
  ],
}

export const sponsoredLabel = 'Sponsored'
export const offerCta = 'See the offer'
export const exampleOfferLabel = 'Example offer, not a real listing'
export const noMatchCopy = exampleOfferLabel
export const fallbackBlurbCopy = 'A program that fits this post.'

export const previewIssueCopy = {
  invalid_url: {
    message: "That doesn't look like a post URL.",
    next: 'Paste a full public http or https link.',
  },
  blocked_url: {
    message: 'That address is not public.',
    next: 'Paste a public post link.',
  },
  unreadable: {
    message: 'That page could not be read.',
    next: 'Paste a different public post.',
  },
  channel_unsupported: {
    message: "This channel can't be read yet.",
    next: 'Paste a public post from X, YouTube, a newsletter, a blog, or a podcast.',
  },
  rate_limited: {
    message: 'Too many tries.',
    next: 'Wait a minute, then try again.',
  },
  preview_failed: {
    message: 'The preview did not load.',
    next: 'Try the same link again.',
  },
}

export const previewWireCopy = {
  sponsored: sponsoredLabel,
  offerCta,
  noMatch: noMatchCopy,
  fallbackBlurb: fallbackBlurbCopy,
  errors: previewIssueCopy,
  mismatchMessage: 'This link fits the {tab} tab.',
  mismatchNext: 'Switch to {tab} and paste it there.',
  tabs: {
    x: 'X',
    youtube: 'YouTube',
    blog: 'Blog',
  },
}

export function localizedMismatchCopy(wire, tab) {
  const copy = wire || previewWireCopy
  const name = copy.tabs?.[tab] || copy.tabs?.blog || 'Blog'
  const message = String(copy.mismatchMessage || previewWireCopy.mismatchMessage).replaceAll('{tab}', name)
  const next = String(copy.mismatchNext || previewWireCopy.mismatchNext).replaceAll('{tab}', name)
  return { message, next }
}

export function mismatchCopy(tabName) {
  const key = tabName === 'X' ? 'x' : tabName === 'YouTube' ? 'youtube' : 'blog'
  const copy = { ...previewWireCopy, tabs: { ...previewWireCopy.tabs, [key]: tabName } }
  return localizedMismatchCopy(copy, key)
}

export function decisionMismatchCopy(platform, wire) {
  const tab = platform === 'x' ? 'x' : platform === 'youtube' ? 'youtube' : 'blog'
  return { tab, ...localizedMismatchCopy(wire, tab) }
}

function copyValue(overrides, key, fallback) {
  return overrides && overrides[key] !== undefined ? overrides[key] : fallback
}

export function buildShowcaseCopy(overrides = {}) {
  const names = overrides.platformNames || {}
  return {
    tabsLabel: copyValue(overrides, 'tabsLabel', showcaseCopy.tabsLabel),
    slotNote: copyValue(overrides, 'slotNote', showcaseCopy.slotNote),
    feedLabel: copyValue(overrides, 'feedLabel', showcaseCopy.feedLabel),
    emptyPrompt: copyValue(overrides, 'emptyPrompt', showcaseCopy.emptyPrompt),
    unsupported: copyValue(overrides, 'unsupported', showcaseCopy.unsupported),
    unsupportedNext: copyValue(overrides, 'unsupportedNext', showcaseCopy.unsupportedNext),
    mismatchX: copyValue(overrides, 'mismatchX', showcaseCopy.mismatchX),
    mismatchYouTube: copyValue(overrides, 'mismatchYouTube', showcaseCopy.mismatchYouTube),
    mismatchPage: copyValue(overrides, 'mismatchPage', showcaseCopy.mismatchPage),
    platforms: showcaseCopy.platforms.map((platform) => ({
      ...platform,
      name: names[platform.id] || platform.name,
      mock: { ...platform.mock },
    })),
  }
}

export function buildPreviewSectionCopy(overrides = {}) {
  return {
    kicker: copyValue(overrides, 'kicker', previewSectionCopy.kicker),
    heading: copyValue(overrides, 'heading', previewSectionCopy.heading),
    lead: copyValue(overrides, 'lead', previewSectionCopy.lead),
    disclosure: copyValue(overrides, 'disclosure', previewSectionCopy.disclosure),
    tryLabel: copyValue(overrides, 'tryLabel', previewSectionCopy.tryLabel),
  }
}

export function buildWireCopy(overrides = {}) {
  const source = overrides && typeof overrides === 'object' ? overrides : {}
  const errors = {}
  for (const [code, copy] of Object.entries(previewIssueCopy)) {
    errors[code] = {
      message: copyValue(source.errors?.[code], 'message', copy.message),
      next: copyValue(source.errors?.[code], 'next', copy.next),
    }
  }
  return {
    sponsored: copyValue(source, 'sponsored', previewWireCopy.sponsored),
    offerCta: copyValue(source, 'offerCta', previewWireCopy.offerCta),
    noMatch: copyValue(source, 'noMatch', previewWireCopy.noMatch),
    fallbackBlurb: copyValue(source, 'fallbackBlurb', previewWireCopy.fallbackBlurb),
    errors,
    mismatchMessage: copyValue(source, 'mismatchMessage', previewWireCopy.mismatchMessage),
    mismatchNext: copyValue(source, 'mismatchNext', previewWireCopy.mismatchNext),
    tabs: { ...previewWireCopy.tabs, ...(source.tabs || {}) },
  }
}

export function buildPreviewCopy(overrides = {}) {
  const showcase = buildShowcaseCopy(overrides.showcase)
  const wire = buildWireCopy(overrides.wire)
  const names = overrides.showcase?.platformNames || {}
  if (names.blog) wire.tabs.blog = names.blog
  return {
    pastePlaceholder: copyValue(overrides, 'pastePlaceholder', pastePlaceholder),
    previewSection: buildPreviewSectionCopy(overrides.previewSection),
    showcase,
    wire,
  }
}

const bannedSection = /\bpartners?\b|\bofficial\b|open[\s-]?source|\bVictor\b|\bExample\b|\bDemo\b/i

export function sectionCopy() {
  const lines = [
    pastePlaceholder,
    ...Object.values(previewSectionCopy),
    showcaseCopy.tabsLabel,
    showcaseCopy.slotNote,
    showcaseCopy.emptyPrompt,
    offerSlotLabel,
    showcaseCopy.unsupported,
    showcaseCopy.unsupportedNext,
    showcaseCopy.mismatchX,
    showcaseCopy.mismatchYouTube,
    showcaseCopy.mismatchPage,
    sponsoredLabel,
    offerCta,
    noMatchCopy,
    fallbackBlurbCopy,
    previewWireCopy.mismatchMessage,
    previewWireCopy.mismatchNext,
  ]
  for (const issue of Object.values(previewIssueCopy)) lines.push(issue.message, issue.next)
  for (const name of ['X', 'Blog', 'YouTube', 'Pinterest', 'Instagram', 'TikTok', 'Newsletter', 'Podcast', 'LinkedIn']) {
    const copy = mismatchCopy(name)
    lines.push(copy.message, copy.next)
  }
  for (const platform of showcaseCopy.platforms) {
    lines.push(platform.name, ...Object.values(platform.mock))
  }
  return lines.filter(Boolean).join('\n')
}

export function sectionFailsCopyLint(text) {
  const value = String(text).replaceAll(exampleOfferLabel, '')
  return bannedSection.test(value)
}

const pinterestCountryDomains = [
  'pinterest.at',
  'pinterest.be',
  'pinterest.ca',
  'pinterest.ch',
  'pinterest.cl',
  'pinterest.co',
  'pinterest.co.at',
  'pinterest.co.in',
  'pinterest.co.kr',
  'pinterest.co.nz',
  'pinterest.co.uk',
  'pinterest.com.ar',
  'pinterest.com.au',
  'pinterest.com.bo',
  'pinterest.com.br',
  'pinterest.com.co',
  'pinterest.com.ec',
  'pinterest.com.mx',
  'pinterest.com.pe',
  'pinterest.com.py',
  'pinterest.com.tr',
  'pinterest.com.uy',
  'pinterest.com.vn',
  'pinterest.cz',
  'pinterest.de',
  'pinterest.dk',
  'pinterest.ec',
  'pinterest.es',
  'pinterest.fi',
  'pinterest.fr',
  'pinterest.gr',
  'pinterest.hu',
  'pinterest.id',
  'pinterest.ie',
  'pinterest.in',
  'pinterest.it',
  'pinterest.jp',
  'pinterest.kr',
  'pinterest.mx',
  'pinterest.nl',
  'pinterest.no',
  'pinterest.nz',
  'pinterest.pe',
  'pinterest.ph',
  'pinterest.pl',
  'pinterest.pt',
  'pinterest.ro',
  'pinterest.ru',
  'pinterest.se',
  'pinterest.sk',
  'pinterest.th',
  'pinterest.tw',
  'pinterest.uk',
  'pinterest.vn',
]

const unsupportedDomains = [
  'instagram.com',
  'pinterest.com',
  ...pinterestCountryDomains,
  'pin.it',
  'tiktok.com',
  'facebook.com',
  'fb.com',
  'fb.watch',
  'linkedin.com',
  'lnkd.in',
]

const unsupportedTabs = new Set(['instagram', 'pinterest', 'tiktok', 'facebook', 'linkedin'])
const genericPageTabs = new Set(['newsletter', 'blog', 'podcast'])

function hostnameOf(url) {
  try {
    return new URL(url).hostname.toLowerCase().replace(/\.+$/, '')
  } catch {
    return ''
  }
}

function hostMatches(host, domain) {
  return host === domain || host.endsWith(`.${domain}`)
}

export function unsupportedSocialHost(hostname) {
  const host = String(hostname || '').toLowerCase().replace(/\.+$/, '')
  return unsupportedDomains.some((domain) => hostMatches(host, domain))
}

export function detectLinkPlatform(url) {
  const host = hostnameOf(url)
  if (!host) return 'invalid'
  if (hostMatches(host, 'x.com') || hostMatches(host, 'twitter.com')) return 'x'
  if (hostMatches(host, 'youtube.com') || hostMatches(host, 'youtu.be')) return 'youtube'
  if (unsupportedSocialHost(host)) return 'unsupported'
  return 'page'
}

export function previewUrlDecision(tab, url) {
  const platform = detectLinkPlatform(url)
  if (platform === 'invalid') return { state: 'invalid', platform }
  if (platform === 'unsupported') return { state: 'unsupported', platform }
  if (!tab) return { state: 'ok', platform }
  if (unsupportedTabs.has(tab)) return { state: 'mismatch', platform }
  if (platform === 'page') {
    return genericPageTabs.has(tab) ? { state: 'ok', platform } : { state: 'mismatch', platform }
  }
  return platform === tab ? { state: 'ok', platform } : { state: 'mismatch', platform }
}

export function channelUnsupported(tab, url) {
  return previewUrlDecision(tab, url).state === 'unsupported'
}

// The live endpoint prefixes a placement with "Sponsored —". A named offer
// keeps its line. An empty line or the generic partner sentence stays blank,
// and the slot shows only its label.
export function displayOfferLine(line) {
  const text = String(line || '').trim()
  if (!text) return ''
  const stripped = text.replace(/^sponsored\s*[·—:-]\s*/i, '').trim()
  if (/\bpartners?\b/i.test(stripped) || !stripped) return ''
  return stripped
}

export function sponsoredSlotParts(line, label) {
  const shown = displayOfferLine(line)
  if (!shown) return null
  return { label: String(label || ''), line: shown }
}

export function showcaseMockFromPreview(preview, fallback, noMatchNote) {
  const source = preview && typeof preview === 'object' ? preview : {}
  const base = fallback && typeof fallback === 'object' ? fallback : emptyMock
  const suggestion = source.suggestion && typeof source.suggestion === 'object' ? source.suggestion : null
  const rawLine = suggestion && typeof suggestion.line === 'string' ? suggestion.line : ''
  const line = displayOfferLine(rawLine)
  return {
    author: typeof source.author === 'string' && source.author ? source.author : base.author,
    handle: '',
    title: typeof source.title === 'string' && source.title ? source.title : base.title,
    body: typeof source.excerpt === 'string' && source.excerpt ? source.excerpt : base.body,
    offer: line,
    meta: '',
    emptyNote: !line && source.kind === 'closest' ? String(noMatchNote || '') : '',
  }
}
