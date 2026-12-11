// Turns a POST /api/preview response into the one state a channel tab may show.

import { localizedMismatchCopy, previewWireCopy } from './preview-section.mjs'

export const previewCodes = ['invalid_url', 'blocked_url', 'unreadable', 'channel_unsupported', 'rate_limited', 'preview_failed']

const unsupportedChannels = new Set(['instagram', 'linkedin', 'pinterest', 'tiktok', 'facebook'])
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

function positiveInt(value) {
  return typeof value === 'number' && Number.isInteger(value) && value > 0 ? value : null
}

function nonNegativeInt(value) {
  return typeof value === 'number' && Number.isInteger(value) && value >= 0 ? value : null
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

function mediaKind(item) {
  if (!item || typeof item !== 'object') return null
  if (item.kind === 'image' || item.kind === 'video') return item.kind
  if (item.type === 'video') return 'video'
  if (item.type === 'image') return 'image'
  return null
}

function parseCreatedAt(value) {
  if (typeof value !== 'string' || !value.trim()) return null
  const time = Date.parse(value)
  if (Number.isNaN(time)) return null
  return new Date(time).toISOString()
}

function parseMetrics(raw) {
  const source = raw && typeof raw === 'object' ? raw : {}
  return {
    replies: nonNegativeInt(source.replies),
    reposts: nonNegativeInt(source.reposts),
    likes: nonNegativeInt(source.likes),
    views: nonNegativeInt(source.views),
  }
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
      const kind = mediaKind(item)
      if (!kind) continue
      const url = proxyImageUrl(item.url)
      if (!url) continue
      media.push({
        type: kind,
        kind,
        url,
        width: positiveInt(item.width),
        height: positiveInt(item.height),
        durationS: kind === 'video' ? nonNegativeInt(item.duration_s) : null,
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
  const verified = !cardAuthor || (cardAuthor.verified !== true && cardAuthor.verified !== false)
    ? null
    : cardAuthor.verified === true
  return {
    name,
    handle: handleText ? handleText.replace(/^@+/, '') : null,
    avatarUrl: cardAuthor ? proxyImageUrl(cardAuthor.avatar_url) : null,
    verified,
    createdAt: parseCreatedAt(source.created_at),
    metrics: parseMetrics(source.metrics),
    media,
    postUrl,
    cardSource,
  }
}

const xShortMonths = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']

// formatXTime is the short stamp on an X header. A missing or invalid time stays hidden.
export function formatXTime(iso, now = Date.now()) {
  if (!iso) return null
  const time = Date.parse(iso)
  if (Number.isNaN(time)) return null
  const delta = Math.max(0, now - time)
  const minutes = Math.floor(delta / 60000)
  if (minutes < 1) return `${Math.max(1, Math.floor(delta / 1000))}s`
  if (minutes < 60) return `${minutes}m`
  const hours = Math.floor(minutes / 60)
  if (hours < 24) return `${hours}h`
  const days = Math.floor(hours / 24)
  if (days < 7) return `${days}d`
  const date = new Date(time)
  const stamp = `${date.getUTCDate()} ${xShortMonths[date.getUTCMonth()]}`
  return date.getUTCFullYear() === new Date(now).getUTCFullYear() ? stamp : `${stamp} ${date.getUTCFullYear()}`
}

// formatXCount never rounds a missing count into a digit. 1200 is 1.2K.
export function formatXCount(value) {
  if (typeof value !== 'number' || !Number.isInteger(value) || value < 0) return null
  if (value < 1000) return String(value)
  const units = [[1e9, 'B'], [1e6, 'M'], [1e3, 'K']]
  for (const [size, suffix] of units) {
    if (value < size) continue
    const scaled = value / size
    const rounded = scaled >= 100 ? Math.round(scaled) : Math.round(scaled * 10) / 10
    const text = Number.isInteger(rounded) ? String(Math.trunc(rounded)) : rounded.toFixed(1)
    return `${text}${suffix}`
  }
  return String(value)
}

export function formatXDuration(seconds) {
  if (typeof seconds !== 'number' || !Number.isInteger(seconds) || seconds < 0) return null
  const hours = Math.floor(seconds / 3600)
  const minutes = Math.floor((seconds % 3600) / 60)
  const rest = seconds % 60
  const pad = (part) => String(part).padStart(2, '0')
  if (hours > 0) return `${hours}:${pad(minutes)}:${pad(rest)}`
  return `${minutes}:${pad(rest)}`
}

const xToken = /https?:\/\/[^\s]+|www\.[^\s]+|@[A-Za-z0-9_]{1,15}|#[\p{L}\p{N}_]+/gu

// xTextRuns marks mentions, hashtags, and links. They stay text, not links.
export function xTextRuns(text) {
  const value = String(text || '')
  const runs = []
  let last = 0
  for (const match of value.matchAll(xToken)) {
    const start = match.index ?? 0
    if (start > last) runs.push({ kind: 'text', text: value.slice(last, start) })
    let token = match[0]
    let end = start + token.length
    const trimmed = token.replace(/[),.;!?]+$/u, '')
    if (trimmed && trimmed.length < token.length && !trimmed.startsWith('@') && !trimmed.startsWith('#')) {
      token = trimmed
      end = start + trimmed.length
    }
    const kind = token.startsWith('#') ? 'hash' : token.startsWith('@') ? 'mention' : 'link'
    runs.push({ kind, text: token })
    last = end
  }
  if (last < value.length) runs.push({ kind: 'text', text: value.slice(last) })
  return runs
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

const xMonths = 'January|February|March|April|May|June|July|August|September|October|November|December'
const xAttribution = new RegExp(`(?:\\n+|\\s)[\\u2014\\u2013-]\\s+[^\\n]*?\\(@[A-Za-z0-9_]{1,15}\\)\\s+(?:${xMonths})\\s+\\d{1,2},\\s+\\d{4}\\s*$`)
const xMediaTail = /\s*(?:https?:\/\/)?(?:pic\.twitter\.com|t\.co)\/[A-Za-z0-9]+\s*$/i

// stripXCardText drops the oEmbed chrome around an X post. The body stays.
// A t.co that is not the final token stays, because that one is part of the post.
export function stripXCardText(text) {
  let value = String(text || '').replace(/\r\n/g, '\n').trim()
  value = value.replace(xAttribution, '')
  let previous = ''
  while (value !== previous) {
    previous = value
    value = value.replace(xMediaTail, '').trim()
  }
  return value.replace(/[ \t]+\n/g, '\n').replace(/\n{3,}/g, '\n\n').trim()
}

export function normalizeCardText(channel, text) {
  const value = String(text || '').trim()
  if (channel === 'x') return stripXCardText(value)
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

// parseVideoCard reads the YouTube object. A missing object stays null.
// A present field that is empty, estimated, or not a whole number of seconds stays null.
export function parseVideoCard(body) {
  if (!body || typeof body !== 'object' || !body.video || typeof body.video !== 'object') return null
  const source = body.video
  return {
    title: nullableText(source.title),
    channelName: nullableText(source.channel_name),
    thumbnailUrl: proxyImageUrl(source.thumbnail_url),
    kind: source.kind === 'video' ? 'video' : null,
    durationS: nonNegativeInt(source.duration_s),
  }
}

// parseArticleCard reads the blog object. created_at on that response is the
// same published time; the caller keeps them as two fields and does not invent one.
export function parseArticleCard(body) {
  if (!body || typeof body !== 'object' || !body.article || typeof body.article !== 'object') return null
  const source = body.article
  return {
    siteName: nullableText(source.site_name),
    title: nullableText(source.title),
    imageUrl: proxyImageUrl(source.image_url),
    publishedTime: parseCreatedAt(source.published_time),
  }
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
  const video = parseVideoCard(body)
  const article = parseArticleCard(body)
  const fallbackImage = safeImageUrl(rawImageUrl || rawImage)
  return {
    channel,
    author: textOf(body.author),
    text: textOf(body.text),
    title: textOf(body.title),
    imageUrl: channel === 'x' && x.media[0] ? x.media[0].url : fallbackImage,
    url,
    offer: parseOffer(body.offer),
    x,
    video,
    article,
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
