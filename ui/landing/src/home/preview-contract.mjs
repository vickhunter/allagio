// Turns a POST /api/preview response into the one state a channel tab may show.

import { localizedMismatchCopy, previewWireCopy } from './preview-section.mjs'

export const previewCodes = ['invalid_url', 'blocked_url', 'unreadable', 'channel_unsupported', 'rate_limited', 'preview_failed']

const unsupportedChannels = new Set(['instagram', 'linkedin', 'pinterest', 'tiktok'])
const knownChannels = new Set(['x', 'youtube', 'blog', 'generic', ...unsupportedChannels])

export function absoluteHttp(value) {
  const raw = String(value || '').trim()
  if (!raw) return ''
  let parsed
  try { parsed = new URL(raw) } catch { return '' }
  if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') return ''
  if (parsed.username || parsed.password) return ''
  return parsed.toString()
}

function localhostish(host) {
  const name = host.toLowerCase().replace(/\.+$/, '')
  return name === 'localhost' || name.endsWith('.localhost') || name === 'local' || name.endsWith('.local') || name === 'internal' || name.endsWith('.internal')
}

function ipLiteral(host) {
  const name = host.toLowerCase()
  return name.startsWith('[') || /^\d+\.\d+\.\d+\.\d+$/.test(name)
}

// Browser image loads are not server-side SSRF: the browser connects from the
// reader's network, so hostnames are not resolved here. Even so, literal IPs,
// localhost-style names, credentials, non-default ports, and non-http(s)
// schemes are never rendered as preview images.
const imageHosts = new Set(['pbs.twimg.com', 'abs.twimg.com'])

// proxyImagePath keeps a same-origin preview image. The encoded target must
// be https on pbs.twimg.com or abs.twimg.com, the hosts the server proxies.
export function proxyImagePath(value) {
  const raw = String(value || '').trim()
  if (!raw.startsWith('/api/preview/img?')) return ''
  let parsed
  try { parsed = new URL(raw, 'https://preview.invalid') } catch { return '' }
  if (parsed.origin !== 'https://preview.invalid' || parsed.pathname !== '/api/preview/img') return ''
  const target = parsed.searchParams.get('u') || ''
  let img
  try { img = new URL(target) } catch { return '' }
  if (img.protocol !== 'https:' || img.username || img.password || img.port) return ''
  if (!imageHosts.has(img.hostname.toLowerCase())) return ''
  return `${parsed.pathname}${parsed.search}`
}

export function safeImageUrl(value) {
  const raw = String(value || '').trim()
  if (!raw) return ''
  let parsed
  try { parsed = new URL(raw) } catch { return '' }
  if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') return ''
  if (parsed.username || parsed.password) return ''
  if (parsed.port) return ''
  const host = parsed.hostname.toLowerCase()
  if (!host || ipLiteral(host) || localhostish(host)) return ''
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
  if (tab === 'blog' || tab === 'newsletter' || tab === 'podcast') return channel === 'blog' || channel === 'generic'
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
  if (!name) return null
  return {
    id: textOf(raw.id),
    name,
    blurb,
    listingTrust: 'joined',
    applyUrl: absoluteHttp(raw.apply_url),
  }
}

export function normalizeCardText(channel, text) {
  const value = String(text || '').trim()
  if (channel === 'blog' || channel === 'generic') return value.replace(/\s+/g, ' ')
  return value
}

// showCardTitle is false when the title is the opening of the post. X has no
// separate title, so those cards show the author and the text. A blog card
// keeps a real og title that is not that opening line.
export function showCardTitle(channel, title, text) {
  const heading = textOf(title).replace(/\s+/g, ' ')
  if (!heading || channel === 'x') return false
  const body = normalizeCardText(channel, text).replace(/\s+/g, ' ')
  if (!body) return true
  if (body === heading || body.startsWith(`${heading} `)) return false
  return true
}

export function parsePreviewCard(body) {
  if (!body || typeof body !== 'object') return null
  if (body.demo !== true) return null
  const channel = textOf(body.channel)
  if (!knownChannels.has(channel)) return null
  const url = absoluteHttp(body.url)
  if (!url) return null
  const rawImageUrl = textOf(body.image_url)
  const rawImage = textOf(body.image)
  if ('image_url' in body && 'image' in body && rawImageUrl !== rawImage) return null
  const cardAuthor = body.card_author && typeof body.card_author === 'object' ? body.card_author : null
  const authorName = textOf(body.author) || textOf(cardAuthor && cardAuthor.name)
  const handle = textOf(cardAuthor && cardAuthor.handle).replace(/^@/, '')
  const avatarUrl = proxyImagePath(cardAuthor && cardAuthor.avatar_url) || safeImageUrl(cardAuthor && cardAuthor.avatar_url)
  let imageUrl = ''
  const media = Array.isArray(body.media) ? body.media : []
  for (const item of media) {
    if (!item || item.type !== 'image') continue
    imageUrl = proxyImagePath(item.url) || safeImageUrl(item.url)
    if (imageUrl) break
  }
  if (!imageUrl) imageUrl = proxyImagePath(rawImageUrl) || safeImageUrl(rawImageUrl || rawImage)
  return {
    channel,
    author: authorName,
    handle,
    avatarUrl,
    text: textOf(body.text),
    title: textOf(body.title),
    imageUrl,
    url,
    offer: parseOffer(body.offer),
  }
}

export function parsePreviewIssue(status, body) {
  const code = body && typeof body === 'object' && typeof body.code === 'string' ? body.code : ''
  const channel = body && typeof body === 'object' ? textOf(body.channel) : ''
  if (previewWireCopy.errors[code]) return { code, channel }
  if (status === 429) return { code: 'rate_limited', channel }
  if (status >= 500) return { code: 'preview_failed', channel }
  if (status === 400) return { code: 'invalid_url', channel }
  return { code: 'unreadable', channel }
}

function issueLines(wire, code) {
  const copy = wire.errors[code] || wire.errors.unreadable
  return [copy.message, copy.next]
}

export function previewView(tab, status, body, wire = previewWireCopy) {
  if (unsupportedChannels.has(tab)) {
    return { kind: 'unsupported', lines: issueLines(wire, 'channel_unsupported'), card: null, applyUrl: '' }
  }
  if (status !== 200) {
    const issue = parsePreviewIssue(status, body)
    if (issue.code === 'channel_unsupported') {
      return { kind: 'unsupported', lines: issueLines(wire, 'channel_unsupported'), card: null, applyUrl: '' }
    }
    return { kind: 'error', code: issue.code, lines: issueLines(wire, issue.code), card: null, applyUrl: '' }
  }
  const card = parsePreviewCard(body)
  if (!card) {
    return { kind: 'error', code: 'unreadable', lines: issueLines(wire, 'unreadable'), card: null, applyUrl: '' }
  }
  if (unsupportedChannels.has(card.channel)) {
    return { kind: 'unsupported', lines: issueLines(wire, 'channel_unsupported'), card: null, applyUrl: '' }
  }
  if (!channelFitsTab(tab, card.channel)) {
    const key = card.channel === 'x' ? 'x' : card.channel === 'youtube' ? 'youtube' : 'blog'
    const copy = localizedMismatchCopy(wire, key)
    return { kind: 'mismatch', lines: [copy.message, copy.next], card: null, applyUrl: '' }
  }
  const lines = []
  if (card.author) lines.push(card.author)
  if (showCardTitle(card.channel, card.title, card.text)) lines.push(card.title)
  const text = normalizeCardText(card.channel, card.text)
  if (text) lines.push(text)
  if (card.offer) lines.push(wire.sponsored, card.offer.name, card.offer.blurb || wire.fallbackBlurb || previewWireCopy.fallbackBlurb)
  else lines.push(wire.noMatch)
  return { kind: 'card', lines, card, applyUrl: card.offer ? card.offer.applyUrl : '', imageUrl: card.imageUrl }
}
