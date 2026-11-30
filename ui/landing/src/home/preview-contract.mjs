// Turns a POST /api/preview response into the one state a channel tab may show.

import { mismatchCopy, previewIssueCopy } from './preview-section.mjs'

export const previewCodes = ['invalid_url', 'blocked_url', 'unreadable', 'channel_unsupported', 'rate_limited', 'preview_failed']

const unsupportedChannels = new Set(['instagram', 'linkedin', 'pinterest', 'tiktok'])

const tabName = {
  x: 'X',
  blog: 'Blog',
  youtube: 'YouTube',
  instagram: 'Instagram',
  pinterest: 'Pinterest',
  tiktok: 'TikTok',
  linkedin: 'LinkedIn',
  newsletter: 'Newsletter',
  podcast: 'Podcast',
  generic: 'Blog',
}

export function absoluteHttp(value) {
  const raw = String(value || '').trim()
  if (!raw) return ''
  let parsed
  try { parsed = new URL(raw) } catch { return '' }
  if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') return ''
  if (parsed.username || parsed.password) return ''
  return parsed.toString()
}

export function tabForChannel(channel) {
  if (channel === 'x' || channel === 'youtube') return channel
  if (channel === 'blog' || channel === 'generic') return 'blog'
  if (unsupportedChannels.has(channel)) return channel
  return 'blog'
}

export function channelFitsTab(tab, channel) {
  if (tab === 'x') return channel === 'x'
  if (tab === 'youtube') return channel === 'youtube'
  if (tab === 'blog') return channel === 'blog' || channel === 'generic'
  return false
}

function textOf(value) {
  return typeof value === 'string' ? value.trim() : ''
}

export function parseOffer(raw) {
  if (!raw || typeof raw !== 'object') return null
  if (raw.listing_trust !== 'joined') return null
  const name = textOf(raw.name)
  const blurb = textOf(raw.blurb)
  if (!name || !blurb) return null
  return {
    id: textOf(raw.id),
    name,
    blurb,
    listingTrust: 'joined',
    applyUrl: absoluteHttp(raw.apply_url),
  }
}

// showCardTitle is false when the title is the opening of the post. X has no
// separate title, so those cards show the author and the text. A blog card
// keeps a real og title that is not that opening line.
export function showCardTitle(channel, title, text) {
  const heading = textOf(title)
  if (!heading || channel === 'x') return false
  const source = channel === 'blog' || channel === 'generic' ? blogCardText(title, text) : textOf(text)
  const body = source.replace(/\s+/g, ' ')
  const flat = heading.replace(/\s+/g, ' ')
  if (!body) return true
  if (body === flat || body.startsWith(`${flat} `)) return false
  return true
}

function isBarePercent(line) {
  if (/[A-Za-zÀ-ÖØ-öø-ÿ]/.test(line)) return false
  return /\d+(?:[.,]\d+)?\s*%/.test(line)
}

function repeatsTitle(line, title) {
  const heading = title.replace(/\s+/g, ' ').trim()
  if (!heading) return false
  return line.replace(/\s+/g, ' ').trim().localeCompare(heading, undefined, { sensitivity: 'accent' }) === 0
}

// A blog card shows the image, the og title, and at most three lines of the
// article. Page chrome is a short line, a bare percentage, or the title again.
export function blogCardLines(title, text) {
  const heading = textOf(title)
  const kept = []
  for (const raw of String(text || '').split(/\n+/)) {
    const line = raw.trim()
    if (!line) continue
    if (line.split(/\s+/).filter(Boolean).length <= 2) continue
    if (isBarePercent(line)) continue
    if (repeatsTitle(line, heading)) continue
    kept.push(line)
    if (kept.length === 3) break
  }
  return kept
}

export function blogCardText(title, text) {
  return blogCardLines(title, text).join('\n')
}

export function parsePreviewCard(body) {
  if (!body || typeof body !== 'object') return null
  const channel = textOf(body.channel)
  if (!channel) return null
  return {
    channel,
    author: textOf(body.author),
    text: textOf(body.text),
    title: textOf(body.title),
    imageUrl: absoluteHttp(body.image_url || body.image),
    url: absoluteHttp(body.url),
    offer: parseOffer(body.offer),
  }
}

export function parsePreviewIssue(status, body) {
  const code = body && typeof body === 'object' && typeof body.code === 'string' ? body.code : ''
  const channel = body && typeof body === 'object' ? textOf(body.channel) : ''
  if (previewIssueCopy[code]) return { code, channel }
  if (status === 429) return { code: 'rate_limited', channel }
  if (status >= 500) return { code: 'preview_failed', channel }
  if (status === 400) return { code: 'invalid_url', channel }
  return { code: 'unreadable', channel }
}

export function previewView(tab, status, body) {
  if (unsupportedChannels.has(tab)) {
    const copy = previewIssueCopy.channel_unsupported
    return { kind: 'unsupported', lines: [copy.message, copy.next], card: null, applyUrl: '' }
  }
  if (status !== 200) {
    const issue = parsePreviewIssue(status, body)
    if (issue.code === 'channel_unsupported') {
      const copy = previewIssueCopy.channel_unsupported
      return { kind: 'unsupported', lines: [copy.message, copy.next], card: null, applyUrl: '' }
    }
    const copy = previewIssueCopy[issue.code]
    return { kind: 'error', code: issue.code, lines: [copy.message, copy.next], card: null, applyUrl: '' }
  }
  const card = parsePreviewCard(body)
  if (!card) {
    const copy = previewIssueCopy.unreadable
    return { kind: 'error', code: 'unreadable', lines: [copy.message, copy.next], card: null, applyUrl: '' }
  }
  if (unsupportedChannels.has(card.channel)) {
    const copy = previewIssueCopy.channel_unsupported
    return { kind: 'unsupported', lines: [copy.message, copy.next], card: null, applyUrl: '' }
  }
  if (!channelFitsTab(tab, card.channel)) {
    const name = tabName[tabForChannel(card.channel)] || 'Blog'
    const copy = mismatchCopy(name)
    return { kind: 'mismatch', lines: [copy.message, copy.next], card: null, applyUrl: '' }
  }
  const lines = []
  if (card.author) lines.push(card.author)
  if (showCardTitle(card.channel, card.title, card.text)) lines.push(card.title)
  if (card.channel === 'blog' || card.channel === 'generic') lines.push(...blogCardLines(card.title, card.text))
  else if (card.text) lines.push(card.text)
  if (card.offer) lines.push('Sponsored', card.offer.name, card.offer.blurb)
  return { kind: 'card', lines, card, applyUrl: card.offer ? card.offer.applyUrl : '', imageUrl: card.imageUrl }
}
