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
function positiveInt(value) {
  return typeof value === 'number' && Number.isInteger(value) && value > 0 ? value : null
}

function nullableText(value) {
  if (typeof value !== 'string') return null
  const text = value.trim()
  return text || null
}

// Preview images load only through the same-origin proxy. A stored absolute
// proxy URL is rewritten to its path so the browser never requests another host.
export function proxyImageUrl(value) {
  const raw = typeof value === 'string' ? value.trim() : ''
  if (!raw || raw.includes('\\') || raw.includes('..')) return null
  if (raw.startsWith('/api/preview/img?')) return raw
  let parsed
  try { parsed = new URL(raw) } catch { return null }
  if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') return null
  if (parsed.username || parsed.password || parsed.port) return null
  if (parsed.pathname !== '/api/preview/img') return null
  return `${parsed.pathname}${parsed.search}`
}

function xStatusUrl(value) {
  const raw = absoluteHttp(value)
  if (!raw) return null
  let parsed
  try { parsed = new URL(raw) } catch { return null }
  const host = parsed.hostname.toLowerCase()
  if (host !== 'x.com' && host !== 'www.x.com' && host !== 'twitter.com' && host !== 'www.twitter.com') return null
  if (!/^\/[^/]+\/status\/\d+/.test(parsed.pathname)) return null
  return parsed.toString()
}

export function parseXCard(body) {
  const source = body && typeof body === 'object' ? body : {}
  // card_author is the X card. author stays the display-name string.
  // A null card_author falls back to that string for the name, with no handle.
  const cardAuthor = source.card_author && typeof source.card_author === 'object' ? source.card_author : null
  const name = cardAuthor ? nullableText(cardAuthor.name) : nullableText(source.author)
  const handleText = cardAuthor ? nullableText(cardAuthor.handle) : null
  const media = []
  if (Array.isArray(source.media)) {
    for (const item of source.media) {
      if (!item || item.type !== 'image') continue
      const url = proxyImageUrl(item.url)
      if (!url) continue
      media.push({
        type: 'image',
        url,
        width: positiveInt(item.width),
        height: positiveInt(item.height),
      })
      break
    }
  }
  const cardSource = source.card_source === 'syndication' || source.card_source === 'og' || source.card_source === 'none'
    ? source.card_source
    : null
  const postUrl = Object.prototype.hasOwnProperty.call(source, 'post_url')
    ? xStatusUrl(source.post_url)
    : xStatusUrl(source.url)
  return {
    name,
    handle: handleText ? handleText.replace(/^@+/, '') : null,
    avatarUrl: cardAuthor ? proxyImageUrl(cardAuthor.avatar_url) : null,
    media,
    postUrl,
    cardSource,
  }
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
  const x = parseXCard(body)
  return {
    channel,
    author: textOf(body.author),
    text: textOf(body.text),
    title: textOf(body.title),
    imageUrl: safeImageUrl(rawImageUrl || rawImage),
    url,
    offer: parseOffer(body.offer),
    x,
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
  if (card.x && card.x.handle) lines.push(`@${card.x.handle}`)
  if (showCardTitle(card.channel, card.title, card.text)) lines.push(card.title)
  const text = normalizeCardText(card.channel, card.text)
  if (text) lines.push(text)
  if (card.offer) lines.push(wire.sponsored, card.offer.name, card.offer.blurb || wire.fallbackBlurb || previewWireCopy.fallbackBlurb)
  else lines.push(wire.noMatch)
  return { kind: 'card', lines, card, applyUrl: card.offer ? card.offer.applyUrl : '', imageUrl: card.imageUrl }
}
