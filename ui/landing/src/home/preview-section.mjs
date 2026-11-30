// Shared copy for the preview section. One disclosure, slot-shaped cards,
// and no invented person, brand, or count.

export const pastePlaceholder = 'Paste a public post link'

export const previewSectionCopy = {
  kicker: 'On your post',
  heading: 'Preview a sponsored placement',
  lead: 'Paste a public post link. The card shows where an offer would sit.',
  disclosure: 'This is a preview. Allagio is in test mode and moves no money.',
}

const slot = (author, title, body) => ({
  author,
  handle: '',
  title,
  body,
  offer: 'The offer sits here.',
  meta: '',
})

export const showcaseCopy = {
  tabsLabel: 'Channels',
  slotKicker: 'Placement',
  slotHeading: 'Where an offer would sit',
  slotBody: 'The marked line is the slot. Your agent places the offer. You approve it before it goes on the post.',
  unsupported: "This channel can't be read yet.",
  unsupportedNext: 'Paste a public post from X, YouTube, a newsletter, a blog, or a podcast.',
  platforms: [
    { id: 'x', name: 'X', mock: slot('Author', '', 'The post text sits here.') },
    { id: 'pinterest', name: 'Pinterest', mock: slot('Author', 'Pin title', 'The pin text sits here.') },
    { id: 'instagram', name: 'Instagram', mock: slot('Author', '', 'The caption sits here.') },
    { id: 'tiktok', name: 'TikTok', mock: slot('Author', '', 'The caption sits here.') },
    { id: 'youtube', name: 'YouTube', mock: slot('Channel', 'Video title', 'The description sits here.') },
    { id: 'newsletter', name: 'Newsletter', mock: slot('Newsletter', 'Issue title', 'The issue text sits here.') },
    { id: 'blog', name: 'Blog', mock: slot('Author', 'Post title', 'The post text sits here.') },
    { id: 'podcast', name: 'Podcast', mock: slot('Show', 'Episode title', '') },
  ],
}

const bannedSection = /\bpartners?\b|\bofficial\b|open[\s-]?source|\bVictor\b/i

export function sectionCopy() {
  const lines = [
    pastePlaceholder,
    ...Object.values(previewSectionCopy),
    showcaseCopy.tabsLabel,
    showcaseCopy.slotKicker,
    showcaseCopy.slotHeading,
    showcaseCopy.slotBody,
    showcaseCopy.unsupported,
    showcaseCopy.unsupportedNext,
  ]
  for (const platform of showcaseCopy.platforms) {
    lines.push(platform.name, ...Object.values(platform.mock))
  }
  return lines.filter(Boolean).join('\n')
}

export function sectionFailsCopyLint(text) {
  return bannedSection.test(text)
}

const unsupportedHosts = ['instagram.com', 'pinterest.', 'pin.it', 'tiktok.com', 'linkedin.com']
const unsupportedTabs = new Set(['instagram', 'pinterest', 'tiktok'])

export function channelUnsupported(tab, url) {
  if (unsupportedTabs.has(tab)) return true
  let host = ''
  try { host = new URL(url).hostname.toLowerCase() } catch { host = '' }
  return unsupportedHosts.some((item) => host === item || host.endsWith(`.${item}`) || host.includes(item))
}

// The live endpoint prefixes a placement with "Sponsored —". The card shows the
// offer, or the empty slot when the line is the generic partner sentence.
export function displayOfferLine(line) {
  const text = String(line || '').trim()
  if (!text) return 'The offer sits here.'
  const stripped = text.replace(/^sponsored\s*[·—:-]\s*/i, '').trim()
  if (/\bpartners?\b/i.test(stripped) || !stripped) return 'The offer sits here.'
  return stripped
}
