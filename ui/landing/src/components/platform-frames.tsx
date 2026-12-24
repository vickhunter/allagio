import { useState, type ReactNode } from 'react'
import {
  Bookmark,
  CircleCheck,
  Heart,
  Mail,
  MessageCircle,
  Mic,
  MoreHorizontal,
  Music2,
  Pin,
  Play,
  Repeat2,
  Share2,
  SquarePlay,
  ThumbsUp,
} from 'lucide-react'

import { sponsoredSlotParts } from '@/home/preview-section.mjs'
import { exampleCopy, examplePost } from '@/home/priya-card.mjs'
import { formatXCount, formatXDuration, formatXTime, showCardTitle, stripXCardText, xTextRuns, type previewView } from '@/home/preview-contract.mjs'
import { useLocale } from '@/i18n'
import type { ShowcaseId, ShowcaseMock } from '@/i18n/messages'

export function platformFromHostname(hostname: string): ShowcaseId {
  const host = hostname.toLowerCase()
  if (/(^|\.)(x\.com|twitter\.com)$/.test(host)) return 'x'
  if (/(^|\.)pinterest\.com$/.test(host) || /(^|\.)pin\.it$/.test(host)) return 'pinterest'
  if (/(^|\.)instagram\.com$/.test(host)) return 'instagram'
  if (/(^|\.)tiktok\.com$/.test(host)) return 'tiktok'
  if (/(^|\.)facebook\.com$/.test(host) || /(^|\.)fb\.com$/.test(host) || /(^|\.)fb\.watch$/.test(host)) return 'facebook'
  if (/(^|\.)youtube\.com$/.test(host) || /(^|\.)youtu\.be$/.test(host)) return 'youtube'
  if (host.endsWith('substack.com') || /(^|\.)(beehiiv\.com|buttondown\.com|buttondown\.email)$/.test(host)) return 'newsletter'
  return 'blog'
}

function Mark({ letter, dark }: { letter: string; dark?: boolean }) {
  const glyph = (letter || 'A').slice(0, 1).toUpperCase()
  return (
    <div className={dark
      ? 'flex h-10 w-10 shrink-0 items-center justify-center rounded-full border border-white/30 font-display text-sm font-bold text-white'
      : 'flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-s2 font-display text-sm font-bold text-t1'} aria-hidden="true">{glyph}</div>
  )
}

export function ExampleOffer({ label, dark }: { label: string; dark?: boolean }) {
  const { lang, t } = useLocale()
  const copy = exampleCopy(lang)
  const ink = dark ? 'text-white' : 'text-t1'
  const muted = dark ? 'text-white/75' : 'text-t2'
  return (
    <div data-labelled-offer className={dark ? 'mt-3 rounded-xl border border-dashed border-white/40 bg-white/5 p-3' : 'mt-4 rounded-xl border border-dashed border-line bg-s2/40 p-3'}>
      <p data-labelled-offer-label className={`text-[13px] font-semibold leading-snug ${ink}`}>{label}</p>
      <p data-labelled-offer-chip className={`mt-2 text-[11px] font-semibold uppercase tracking-[0.14em] ${muted}`}>{t.preview.wire.sponsored}</p>
      <p data-labelled-offer-name className={`mt-1 font-display text-lg font-semibold leading-snug ${ink}`}>{examplePost.offerName}</p>
      <p data-labelled-offer-line className={`mt-1 text-[15px] leading-relaxed ${muted}`}>{copy.offerBlurb}</p>
      <p data-labelled-offer-terms className={`mt-1 text-[13px] leading-snug ${muted}`}>{copy.termsValue}</p>
    </div>
  )
}

function SlotLine({ line, emptyNote, dark }: { line: string; emptyNote?: string; dark?: boolean }) {
  const { t } = useLocale()
  const parts = sponsoredSlotParts(line, t.preview.sponsored)
  if (!parts) {
    if (!emptyNote) return null
    return <ExampleOffer label={emptyNote} dark={dark} />
  }
  return (
    <div data-sponsored-placement className={dark ? 'mt-3 rounded-lg border border-white/25 bg-white/10 p-2.5' : 'mt-3 rounded-lg border border-pub/30 bg-pub-soft/60 p-2.5'}>
      <span data-sponsored-label className={dark ? 'text-[10px] font-semibold uppercase tracking-wider text-white/80' : 'text-[10px] font-semibold uppercase tracking-wider text-pub'}>{parts.label}</span>
      <p className={dark ? 'mt-1 text-[13px] leading-snug text-white' : 'mt-1 text-[13px] leading-snug text-t1'}>{parts.line}</p>
    </div>
  )
}

function XFrame({ mock }: { mock: ShowcaseMock }) {
  return (
    <div data-channel-card="x" className="rounded-2xl border border-line bg-s0 p-4">
      <div className="flex items-center gap-3">
        <Mark letter={mock.author} />
        <p className="min-w-0 truncate font-display text-base font-bold text-t1">{mock.author}</p>
      </div>
      {mock.body ? <p className="mt-4 text-[17px] leading-relaxed text-t1">{mock.body}</p> : null}
      <SlotLine line={mock.offer} emptyNote={mock.emptyNote} />
      <div className="mt-4 flex items-center justify-between text-t2" aria-hidden="true">
        <MessageCircle className="h-4 w-4" />
        <Repeat2 className="h-4 w-4" />
        <Heart className="h-4 w-4" />
        <Share2 className="h-4 w-4" />
      </div>
    </div>
  )
}

function PinterestFrame({ mock }: { mock: ShowcaseMock }) {
  return (
    <div data-channel-card="pinterest" className="rounded-2xl border border-line bg-s0 p-4">
      <div className="flex items-center gap-2 text-t1">
        <Pin className="h-4 w-4" aria-hidden="true" />
        <p className="text-[11px] font-semibold uppercase tracking-[0.14em] text-t2">Pin</p>
      </div>
      <p className="mt-3 font-display text-2xl font-bold leading-tight text-t1">{mock.title}</p>
      <p className="mt-2 text-[15px] leading-relaxed text-t2">{mock.body}</p>
      <SlotLine line={mock.offer} emptyNote={mock.emptyNote} />
    </div>
  )
}

function InstagramFrame({ mock }: { mock: ShowcaseMock }) {
  return (
    <div data-channel-card="instagram" className="rounded-2xl border border-line bg-s0">
      <div className="flex items-center gap-2.5 border-b border-line p-3">
        <Mark letter={mock.author} />
        <p className="truncate text-sm font-semibold text-t1">{mock.author}</p>
      </div>
      <div className="p-4">
        <p className="font-display text-xl font-bold leading-snug text-t1">{mock.body}</p>
        <SlotLine line={mock.offer} emptyNote={mock.emptyNote} />
        <div className="mt-4 flex items-center gap-4 text-t1" aria-hidden="true">
          <Heart className="h-5 w-5" />
          <MessageCircle className="h-5 w-5" />
          <Share2 className="h-5 w-5" />
          <Bookmark className="ml-auto h-5 w-5" />
        </div>
      </div>
    </div>
  )
}

function TikTokFrame({ mock }: { mock: ShowcaseMock }) {
  return (
    <div data-channel-card="tiktok" className="relative mx-auto flex aspect-[9/16] max-h-[430px] w-full max-w-[260px] flex-col justify-end overflow-hidden rounded-2xl bg-t1 p-4">
      <div className="absolute right-3 top-1/3 flex flex-col items-center gap-4 text-white" aria-hidden="true">
        <Heart className="h-6 w-6" />
        <MessageCircle className="h-6 w-6" />
        <Bookmark className="h-6 w-6" />
        <Share2 className="h-6 w-6" />
      </div>
      <div className="relative pr-10">
        <p className="font-display text-lg font-bold text-white">{mock.author}</p>
        <p className="mt-2 text-[15px] leading-snug text-white">{mock.body}</p>
        <SlotLine line={mock.offer} emptyNote={mock.emptyNote} dark />
        <p className="mt-3 flex items-center gap-1.5 text-xs text-white/80">
          <Music2 className="h-3.5 w-3.5" aria-hidden="true" />Sound
        </p>
      </div>
    </div>
  )
}

function YouTubeFrame({ mock }: { mock: ShowcaseMock }) {
  return (
    <div data-channel-card="youtube" className="overflow-hidden rounded-2xl border border-line bg-s0">
      <div className="flex aspect-video items-center justify-center bg-s2" aria-hidden="true">
        <SquarePlay className="h-12 w-12 text-t1" />
      </div>
      <div className="p-4">
        <p className="font-display text-xl font-bold leading-snug text-t1">{mock.title}</p>
        <div className="mt-3 flex items-center gap-2.5">
          <Mark letter={mock.author} />
          <p className="truncate text-sm font-semibold text-t1">{mock.author}</p>
        </div>
        {mock.body ? <p className="mt-3 text-[15px] leading-relaxed text-t2">{mock.body}</p> : null}
        <SlotLine line={mock.offer} emptyNote={mock.emptyNote} />
      </div>
    </div>
  )
}

function NewsletterFrame({ mock }: { mock: ShowcaseMock }) {
  return (
    <div data-channel-card="newsletter" className="overflow-hidden rounded-2xl border border-line bg-s0">
      <div className="flex items-center gap-2.5 border-b border-line px-4 py-3">
        <Mail className="h-4 w-4 text-t2" aria-hidden="true" />
        <p className="truncate text-sm font-semibold text-t1">{mock.author}</p>
      </div>
      <div className="p-5">
        <p className="font-display text-2xl font-bold leading-tight text-t1">{mock.title}</p>
        <p className="mt-3 text-[15px] leading-relaxed text-t1">{mock.body}</p>
        <SlotLine line={mock.offer} emptyNote={mock.emptyNote} />
      </div>
    </div>
  )
}

function FacebookFrame({ mock }: { mock: ShowcaseMock }) {
  return (
    <div data-channel-card="facebook" data-layout="facebook" className="mx-auto w-full max-w-[500px] rounded-2xl border border-line bg-s0 p-4">
      <div className="flex items-center gap-3">
        <Mark letter={mock.author} />
        <div className="min-w-0">
          <p className="truncate font-display text-base font-bold text-t1">{mock.author}</p>
          {mock.meta ? <p className="truncate text-sm text-t2">{mock.meta}</p> : null}
        </div>
      </div>
      {mock.body ? <p className="mt-3 text-[15px] leading-relaxed text-t1">{mock.body}</p> : null}
      <SlotLine line={mock.offer} emptyNote={mock.emptyNote} />
      <div data-fb-reactions className="mt-4 flex items-center justify-around text-t2" aria-hidden="true">
        <ThumbsUp className="h-4 w-4" />
        <MessageCircle className="h-4 w-4" />
        <Share2 className="h-4 w-4" />
      </div>
    </div>
  )
}

function BlogFrame({ mock }: { mock: ShowcaseMock }) {
  return (
    <div data-channel-card="blog" className="rounded-2xl border border-line bg-s0 p-5">
      <p className="text-[13px] text-t2">{mock.author}</p>
      <p className="mt-1 font-display text-2xl font-bold leading-tight text-t1">{mock.title}</p>
      <p className="mt-3 text-[16px] leading-relaxed text-t1">{mock.body}</p>
      <SlotLine line={mock.offer} emptyNote={mock.emptyNote} />
    </div>
  )
}

const waveHeights = [10, 22, 14, 30, 18, 26, 12, 34, 20, 28, 14, 24, 10, 30, 16, 26, 12, 20, 32, 14, 22, 10, 28, 18]

function PodcastFrame({ mock }: { mock: ShowcaseMock }) {
  return (
    <div data-channel-card="podcast" className="rounded-2xl border border-line bg-s0 p-4">
      <div className="flex items-center gap-3">
        <div className="flex h-12 w-12 shrink-0 items-center justify-center rounded-xl bg-t1 text-s0" aria-hidden="true">
          <Mic className="h-5 w-5" />
        </div>
        <div className="min-w-0">
          <p className="truncate text-[13px] text-t2">{mock.author}</p>
          <p className="mt-0.5 font-display text-lg font-bold leading-snug text-t1">{mock.title}</p>
        </div>
      </div>
      <div className="mt-4 flex h-9 items-end gap-[3px]" aria-hidden="true">
        <Play className="mb-1 h-4 w-4 shrink-0 fill-t1 text-t1" />
        {waveHeights.map((height, i) => (
          <div key={i} className="w-1 rounded-full bg-t1/70" style={{ height: `${height}px` }} />
        ))}
      </div>
      <SlotLine line={mock.offer} emptyNote={mock.emptyNote} />
    </div>
  )
}

const frames: Record<ShowcaseId, (props: { mock: ShowcaseMock }) => ReactNode> = {
  x: XFrame,
  pinterest: PinterestFrame,
  instagram: InstagramFrame,
  facebook: FacebookFrame,
  tiktok: TikTokFrame,
  youtube: YouTubeFrame,
  newsletter: NewsletterFrame,
  blog: BlogFrame,
  podcast: PodcastFrame,
}

export function PlatformPostFrame({ platform, mock }: { platform: ShowcaseId; mock: ShowcaseMock }) {
  const Frame = frames[platform] ?? frames.blog
  return <Frame mock={mock} />
}

type PastedCard = NonNullable<ReturnType<typeof previewView>['card']>

function shownText(text: string) {
  const value = text.trim()
  if (value.length <= 700) return value
  const cut = value.slice(0, 700)
  const last = cut.lastIndexOf(' ')
  return `${(last > 400 ? cut.slice(0, last) : cut).trimEnd()}…`
}

function articleParagraphs(text: string) {
  return text.replace(/\r\n/g, '\n').trim().split(/\n\s*\n/).map((block) => block.replace(/\s+/g, ' ').trim()).filter(Boolean)
}

function publishedStamp(iso: string | null | undefined) {
  if (!iso) return null
  const time = Date.parse(iso)
  if (Number.isNaN(time)) return null
  const date = new Date(time)
  const months = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']
  const stamp = `${date.getUTCDate()} ${months[date.getUTCMonth()]}`
  return date.getUTCFullYear() === new Date().getUTCFullYear() ? stamp : `${stamp} ${date.getUTCFullYear()}`
}

function shownDuration(seconds: number | null | undefined) {
  if (typeof seconds !== 'number' || seconds <= 0) return null
  const text = formatXDuration(seconds)
  return text && text !== '0:00' ? text : null
}

// oEmbed stores the video title and channel as the post text. Those lines
// already render above the offer, so they are not printed again beneath it.
function withoutRepeatedHeading(text: string, title: string, channel: string) {
  const drop = new Set([title.trim(), channel.trim()].filter(Boolean))
  return text
    .replace(/\r\n/g, '\n')
    .split(/\n+/)
    .map((line) => line.trim())
    .filter((line) => line && !drop.has(line))
    .join('\n\n')
}

function PreviewMark({ name, attr }: { name: string; attr: string }) {
  const { lang } = useLocale()
  return (
    <div className="mb-2 flex items-baseline justify-between gap-3">
      <p data-platform-name className="text-[13px] font-semibold leading-5 text-t1">{name}</p>
      <p data-preview-label {...{ [attr]: true }} className="text-[13px] leading-5 text-t2">{exampleCopy(lang).previewCaption}</p>
    </div>
  )
}

function MediaFrame({ url, alt, ratio, badge }: { url: string; alt: string; ratio: string; badge?: string | null }) {
  const [failed, setFailed] = useState(false)
  const show = Boolean(url) && !failed
  return (
    <div data-media-frame className="relative w-full overflow-hidden rounded-xl bg-s2" style={{ aspectRatio: ratio }} {...(show ? {} : { role: 'img', 'aria-label': alt })}>
      {show ? <img src={url} alt={alt} className="absolute inset-0 h-full w-full object-cover" onError={() => setFailed(true)} /> : null}
      {badge ? <span data-duration className="absolute bottom-2 right-2 rounded-md bg-t1 px-1.5 py-0.5 text-[12px] font-medium leading-4 text-s0">{badge}</span> : null}
    </div>
  )
}

function ChannelOffer({ card, showLabelledOffer, placement }: { card: PastedCard; showLabelledOffer: boolean; placement: 'card' | 'line' }) {
  const { t } = useLocale()
  const wire = t.preview.wire
  const offer = card.offer
  if (offer && offer.name) {
    const blurb = offer.blurb || ''
    const exampleMark = offer.publicInfo ? { 'data-public-info-offer': true } : {}
    const exampleLabel = offer.publicInfo ? <p data-public-info-label className="text-[13px] font-semibold leading-5 text-t1">{offer.exampleLabel}</p> : null
    if (placement === 'line') {
      return (
        <div {...exampleMark}>
          {exampleLabel}
          <p data-sponsored data-sponsored-placement data-episode-line className="mt-3 text-[15px] leading-6 text-t1">
            <span data-sponsored-label className="text-[11px] font-semibold uppercase tracking-[0.14em] text-t2">{wire.sponsored}</span>
            {' '}
            {offer.applyUrl ? (
              <a href={offer.applyUrl} rel="sponsored nofollow noreferrer" className="inline-flex min-h-11 items-center font-semibold text-t1 underline underline-offset-4">{offer.name}</a>
            ) : (
              <span className="font-semibold text-t1">{offer.name}</span>
            )}
            {blurb ? <span className="text-t2">{` — ${blurb}`}</span> : null}
          </p>
        </div>
      )
    }
    return (
      <div data-sponsored data-sponsored-placement {...exampleMark} className="mt-3 rounded-xl border border-line bg-s1 p-3">
        {exampleLabel}
        <p data-sponsored-label className={`${offer.publicInfo ? 'mt-1 ' : ''}text-[11px] font-semibold uppercase tracking-[0.14em] text-t2`}>{wire.sponsored}</p>
        <p className="mt-1 font-display text-lg font-semibold leading-snug text-t1">{offer.name}</p>
        {blurb ? <p className="mt-1 text-[15px] leading-relaxed text-t2">{blurb}</p> : null}
        {offer.applyUrl ? <a href={offer.applyUrl} rel="sponsored nofollow noreferrer" className="mt-1 inline-flex min-h-11 items-center text-sm font-semibold text-setup underline underline-offset-4">{wire.offerCta}</a> : null}
      </div>
    )
  }
  if (!showLabelledOffer) return null
  return <ExampleOffer label={wire.noMatch} />
}

function cardHeading(card: PastedCard, native: string | null | undefined) {
  if (native) return native
  return showCardTitle(card.channel, card.title, card.text) ? card.title : ''
}

export function YouTubeCard({ card, showLabelledOffer = true, pasted = true }: { card: PastedCard; showLabelledOffer?: boolean; pasted?: boolean }) {
  const { lang } = useLocale()
  const video = card.video
  const title = cardHeading(card, video?.title)
  const channelName = video?.channelName || (!video ? card.author : '')
  const image = video ? (video.thumbnailUrl || '') : card.imageUrl
  const caption = card.text ? shownText(withoutRepeatedHeading(card.text, title, channelName)) : ''
  const duration = shownDuration(video?.durationS)
  return (
    <div data-channel-card="youtube" data-layout="youtube" data-youtube-card {...(pasted ? { 'data-pasted-card': true } : {})} className={pasted ? 'min-w-0' : 'mx-auto w-full min-w-0 max-w-[720px] justify-self-center'}>
      <PreviewMark name="YouTube" attr="data-youtube-preview-label" />
      <article className="overflow-hidden rounded-2xl border border-line bg-s0">
        <div className="relative">
          <MediaFrame url={image} alt={exampleCopy(lang).imageAlt} ratio="16 / 9" badge={duration} />
          <span data-youtube-play aria-hidden="true" className="pointer-events-none absolute inset-0 flex items-center justify-center">
            <span className="flex h-12 w-12 items-center justify-center rounded-full bg-s0 text-t1">
              <Play className="ml-0.5 h-5 w-5 fill-current" />
            </span>
          </span>
        </div>
        <div className="grid gap-1 px-4 py-3">
          {title ? <p data-video-title className="font-display text-lg font-bold leading-snug text-t1">{title}</p> : null}
          {channelName ? <p data-video-channel className="truncate text-sm text-t2">{channelName}</p> : null}
          <ChannelOffer card={card} showLabelledOffer={showLabelledOffer} placement="card" />
          {caption ? <p data-card-text className="whitespace-pre-wrap break-words text-[15px] leading-relaxed text-t1">{caption}</p> : null}
        </div>
      </article>
    </div>
  )
}

function PageCard({ card, showLabelledOffer, surface, pasted }: { card: PastedCard; showLabelledOffer: boolean; surface: 'blog' | 'newsletter' | 'podcast'; pasted: boolean }) {
  const { lang } = useLocale()
  const article = card.article
  const title = cardHeading(card, article?.title)
  const publication = article?.siteName || ''
  const byline = card.author && card.author !== publication ? card.author : ''
  const when = publishedStamp(article?.publishedTime)
  const image = article ? (article.imageUrl || '') : card.imageUrl
  const parts = articleParagraphs(card.text || '')
  const first = parts[0] || ''
  const rest = parts.slice(1)
  const names = { blog: 'Blog', newsletter: 'Newsletter', podcast: 'Podcast' } as const
  const icons = { blog: null, newsletter: Mail, podcast: Mic } as const
  const Icon = icons[surface]
  const placement = surface === 'podcast' ? 'line' : 'card'
  return (
    <div data-channel-card={surface} data-layout={surface} {...(pasted ? { 'data-pasted-card': true } : {})} {...{ [`data-${surface}-card`]: true }} className={pasted ? 'min-w-0' : 'mx-auto w-full min-w-0 max-w-[640px] justify-self-center'}>
      <PreviewMark name={names[surface]} attr={`data-${surface}-preview-label`} />
      <article className="overflow-hidden rounded-2xl border border-line bg-s0">
        {Icon ? (
          <div {...(surface === 'newsletter' ? { 'data-newsletter-head': true } : { 'data-podcast-head': true })} className="flex items-center gap-2 border-b border-line px-4 py-3">
            <Icon className="h-4 w-4 text-t2" aria-hidden="true" />
            <p className="text-sm font-semibold text-t1">{names[surface]}</p>
          </div>
        ) : null}
        <div className="grid gap-2 px-4 py-3">
          {publication || byline || when ? (
            <p className="text-sm text-t2">
              {publication ? <span>{publication}</span> : null}
              {publication && (byline || when) ? <span aria-hidden="true"> · </span> : null}
              {byline ? <span>{byline}</span> : null}
              {byline && when ? <span aria-hidden="true"> · </span> : null}
              {when ? <time dateTime={article?.publishedTime || undefined}>{when}</time> : null}
            </p>
          ) : null}
          {title ? <p className="font-display text-2xl font-bold leading-tight text-t1">{title}</p> : null}
          {surface !== 'podcast' ? <MediaFrame url={image} alt={exampleCopy(lang).imageAlt} ratio={surface === 'newsletter' ? '2 / 1' : '16 / 9'} /> : null}
          {first ? <p data-card-text className="line-clamp-6 whitespace-pre-wrap break-words text-[16px] leading-relaxed text-t1">{first}</p> : null}
          <ChannelOffer card={card} showLabelledOffer={showLabelledOffer} placement={placement} />
          {rest.map((paragraph) => <p key={paragraph} data-card-rest className="whitespace-pre-wrap break-words text-[16px] leading-relaxed text-t1">{paragraph}</p>)}
        </div>
      </article>
    </div>
  )
}

export function BlogCard({ card, showLabelledOffer = true, pasted = true }: { card: PastedCard; showLabelledOffer?: boolean; pasted?: boolean }) {
  return <PageCard card={card} showLabelledOffer={showLabelledOffer} surface="blog" pasted={pasted} />
}

export function NewsletterCard({ card, showLabelledOffer = true, pasted = true }: { card: PastedCard; showLabelledOffer?: boolean; pasted?: boolean }) {
  return <PageCard card={card} showLabelledOffer={showLabelledOffer} surface="newsletter" pasted={pasted} />
}

export function PodcastCard({ card, showLabelledOffer = true, pasted = true }: { card: PastedCard; showLabelledOffer?: boolean; pasted?: boolean }) {
  return <PageCard card={card} showLabelledOffer={showLabelledOffer} surface="podcast" pasted={pasted} />
}

const socialNames = { instagram: 'Instagram', facebook: 'Facebook', pinterest: 'Pinterest', tiktok: 'TikTok' } as const
const socialWidth = { instagram: 'max-w-[400px]', facebook: 'max-w-[500px]', pinterest: 'max-w-[360px]', tiktok: 'max-w-[380px]' } as const

function ExampleAvatar({ dark }: { dark?: boolean }) {
  const letter = examplePost.author.slice(0, 1)
  return (
    <div aria-hidden="true" className={dark
      ? 'flex h-9 w-9 shrink-0 items-center justify-center rounded-full border border-white/40 font-display text-sm font-bold text-white'
      : 'flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-s2 font-display text-sm font-bold text-t1'}>{letter}</div>
  )
}

function exampleTitle() {
  const body = examplePost.body
  const splitAt = body.indexOf('. ')
  if (splitAt === -1) return { title: body, rest: '' }
  return { title: body.slice(0, splitAt + 1), rest: body.slice(splitAt + 2) }
}

function quietCard(channel: string, extra: Partial<PastedCard>): PastedCard {
  const { title, rest } = exampleTitle()
  return {
    channel,
    author: examplePost.author,
    text: rest,
    title,
    imageUrl: '',
    url: '',
    offer: null,
    x: {
      name: null,
      handle: null,
      avatarUrl: null,
      verified: null,
      createdAt: null,
      metrics: { replies: null, reposts: null, likes: null, views: null },
      media: [],
      postUrl: null,
      cardSource: null,
    },
    video: null,
    article: null,
    ...extra,
  }
}

export function YouTubeExample() {
  const { title } = exampleTitle()
  return (
    <YouTubeCard
      pasted={false}
      card={quietCard('youtube', {
        video: {
          title,
          channelName: `${examplePost.author} · @${examplePost.handle}`,
          thumbnailUrl: null,
          kind: 'video',
          durationS: null,
        },
      })}
    />
  )
}

export function NewsletterExample() {
  const { title, rest } = exampleTitle()
  return (
    <NewsletterCard
      pasted={false}
      card={quietCard('blog', {
        title,
        text: rest,
        author: `@${examplePost.handle}`,
        article: { siteName: examplePost.author, title, imageUrl: null, publishedTime: null },
      })}
    />
  )
}

export function PodcastExample() {
  const { title, rest } = exampleTitle()
  return (
    <PodcastCard
      pasted={false}
      card={quietCard('blog', {
        title,
        text: rest,
        author: `@${examplePost.handle}`,
        article: { siteName: examplePost.author, title, imageUrl: null, publishedTime: null },
      })}
    />
  )
}

export function SocialExample({ surface }: { surface: keyof typeof socialNames }) {
  const { lang, t } = useLocale()
  const chrome = exampleCopy(lang)
  const { title } = exampleTitle()
  const offer = <ExampleOffer label={t.preview.wire.noMatch} dark={surface === 'tiktok'} />
  const frame = (ratio: string, extra = '') => (
    <div data-media-frame role="img" aria-label={chrome.imageAlt} className={`w-full bg-s2 ${extra}`} style={{ aspectRatio: ratio }} />
  )
  let body: ReactNode
  const mark = <PreviewMark name={socialNames[surface]} attr="data-social-preview-label" />
  if (surface === 'instagram') {
    body = (
      <article data-channel-card="instagram" data-layout="instagram" data-social-card className="overflow-hidden rounded-2xl border border-line bg-s0">
        <div className="px-3 pt-3">{mark}</div>
        <div data-ig-header className="flex items-center gap-3 px-3 py-2.5">
          <ExampleAvatar />
          <div className="min-w-0">
            <p className="truncate text-sm font-semibold text-t1">{examplePost.author}</p>
            <p className="truncate text-sm text-t2">@{examplePost.handle}</p>
          </div>
        </div>
        {frame('4 / 5')}
        <div data-ig-actions className="flex items-center gap-4 px-3 py-2 text-t1" aria-hidden="true">
          <Heart className="h-5 w-5" />
          <MessageCircle className="h-5 w-5" />
          <Share2 className="h-5 w-5" />
          <Bookmark className="ml-auto h-5 w-5" />
        </div>
        <div data-ig-caption className="px-3 pb-3">
          <p className="text-[15px] leading-relaxed text-t1"><span className="font-semibold">{examplePost.author}</span>{` ${examplePost.body}`}</p>
          {offer}
        </div>
      </article>
    )
  } else if (surface === 'tiktok') {
    body = (
      <article data-channel-card="tiktok" data-layout="tiktok" data-social-card>
        {mark}
        <div className="relative mt-2 w-full overflow-hidden rounded-2xl bg-t1 text-white" style={{ aspectRatio: '9 / 16' }}>
        <div data-media-frame role="img" aria-label={chrome.imageAlt} className="absolute inset-0 bg-t1" />
        <div data-tiktok-rail className="absolute right-3 top-16 flex flex-col items-center gap-4 text-white" aria-hidden="true">
          <Heart className="h-6 w-6" />
          <MessageCircle className="h-6 w-6" />
          <Bookmark className="h-6 w-6" />
          <Share2 className="h-6 w-6" />
        </div>
        <div data-tiktok-caption className="absolute inset-x-3 bottom-3 pr-12">
          <p className="font-semibold">{examplePost.author}</p>
          <p className="text-sm text-white/80">@{examplePost.handle}</p>
          <p className="mt-1 line-clamp-3 text-sm leading-snug">{examplePost.body}</p>
          {offer}
        </div>
        </div>
      </article>
    )
  } else if (surface === 'pinterest') {
    body = (
      <article data-channel-card="pinterest" data-layout="pinterest" data-social-card>
        {mark}
        <div data-pin-media className="mt-2">{frame('2 / 3', 'overflow-hidden rounded-2xl')}</div>
        <p data-pin-title className="mt-3 font-display text-lg font-bold leading-snug text-t1">{title}</p>
        <div data-pin-creator className="mt-2 flex items-center gap-2">
          <ExampleAvatar />
          <div className="min-w-0">
            <p className="truncate text-sm font-semibold text-t1">{examplePost.author}</p>
            <p className="truncate text-sm text-t2">@{examplePost.handle}</p>
          </div>
        </div>
        <div data-pin-description>{offer}</div>
      </article>
    )
  } else {
    body = (
      <article data-channel-card="facebook" data-layout="facebook" data-social-card className="overflow-hidden rounded-2xl border border-line bg-s0">
        <div className="px-3 pt-3">{mark}</div>
        <div data-fb-header className="flex items-center gap-3 px-3 py-2.5">
          <ExampleAvatar />
          <div className="min-w-0">
            <p className="truncate text-sm font-semibold text-t1">{examplePost.author}</p>
            <p className="truncate text-sm text-t2"><time dateTime="2026-12-01">1 Dec</time>{` · @${examplePost.handle}`}</p>
          </div>
        </div>
        <p data-fb-text className="px-3 pb-3 text-[15px] leading-relaxed text-t1">{examplePost.body}</p>
        {frame('16 / 9')}
        <div data-fb-link className="border-t border-line px-3 py-1">{offer}</div>
        <div data-fb-reactions className="flex items-center justify-around border-t border-line py-3 text-t2" aria-hidden="true">
          <ThumbsUp className="h-5 w-5" />
          <MessageCircle className="h-5 w-5" />
          <Share2 className="h-5 w-5" />
        </div>
      </article>
    )
  }
  return (
    <div className={`mx-auto w-full justify-self-center ${socialWidth[surface]}`}>
      {body}
    </div>
  )
}

export function PastedPreviewCard({ card, showLabelledOffer = true, surface }: { card: PastedCard; showLabelledOffer?: boolean; surface?: string }) {
  if (surface === 'newsletter') return <NewsletterCard card={card} showLabelledOffer={showLabelledOffer} />
  if (surface === 'podcast') return <PodcastCard card={card} showLabelledOffer={showLabelledOffer} />
  if (surface === 'youtube' || card.channel === 'youtube') return <YouTubeCard card={card} showLabelledOffer={showLabelledOffer} />
  return <BlogCard card={card} showLabelledOffer={showLabelledOffer} />
}

function initials(name: string | null, handle: string | null) {
  const source = (name || handle || '').replace(/^@/, '').trim()
  if (!source) return ''
  const parts = source.split(/\s+/).filter(Boolean)
  if (parts.length >= 2) return `${parts[0][0]}${parts[1][0]}`.toUpperCase()
  return source.slice(0, 2).toUpperCase()
}

function XAvatar({ name, handle, url }: { name: string | null; handle: string | null; url: string | null }) {
  const [failed, setFailed] = useState(false)
  if (url && !failed) {
    return <img src={url} alt="" width={40} height={40} className="h-10 w-10 shrink-0 rounded-full object-cover" onError={() => setFailed(true)} />
  }
  return (
    <div aria-hidden="true" className="flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-s2 font-display text-sm font-bold text-t1">{initials(name, handle)}</div>
  )
}

function mediaFrameRatio(width: number | null, height: number | null) {
  if (!width || !height) return 16 / 9
  const natural = width / height
  return Math.min(16 / 9, Math.max(4 / 5, natural))
}

function XImage({ url, width, height, alt, kind, duration }: { url: string; width: number | null; height: number | null; alt: string; kind: 'image' | 'video'; duration: string | null }) {
  const [failed, setFailed] = useState(false)
  if (failed) return null
  return (
    <div data-x-media data-x-kind={kind} className="relative mt-3 w-full overflow-hidden rounded-2xl border border-line bg-s2 max-h-[420px] lg:max-h-[510px]" style={{ aspectRatio: mediaFrameRatio(width, height) }}>
      <img src={url} alt={alt} width={width ?? undefined} height={height ?? undefined} className="absolute left-1/2 top-0 h-full w-[calc(100%+16px)] max-w-none -translate-x-1/2 object-cover object-top" onError={() => setFailed(true)} />
      {kind === 'video' ? (
        <>
          <div data-x-play className="absolute inset-0 flex items-center justify-center" aria-hidden="true">
            <span className="flex h-16 w-16 items-center justify-center rounded-full bg-t1/75 text-s0">
              <Play className="ml-1 h-7 w-7 fill-current" />
            </span>
          </div>
          {duration && duration !== '0:00' ? <span data-x-duration className="absolute bottom-2 left-2 rounded-md bg-t1/80 px-1.5 py-0.5 text-[12px] font-medium leading-4 text-s0">{duration}</span> : null}
        </>
      ) : null}
    </div>
  )
}

function shownCount(count: number | null) {
  if (count === null || count <= 0) return null
  const shown = formatXCount(count)
  return shown && shown !== '0' ? shown : null
}

function XMetric({ name, count, label, icon }: { name: string; count: number | null; label: string; icon: ReactNode }) {
  if (name === 'reposts' || name === 'views') return null
  const shown = shownCount(count)
  if (!shown) return null
  return (
    <div data-x-metric={name} className="flex items-center gap-1.5 py-2 text-t2">
      <span aria-hidden="true" className="inline-flex">{icon}</span>
      <span className="sr-only">{`${shown} ${label}`}</span>
      <span aria-hidden="true" className="text-[13px] leading-4">{shown}</span>
    </div>
  )
}

function XOffer({ name, line, sponsored, applyUrl, cta, label }: { name: string; line: string; sponsored: string; applyUrl: string; cta: string; label?: string }) {
  const mark = (name || 'A').slice(0, 1).toUpperCase()
  return (
    <div data-x-offer {...(label ? { 'data-labelled-offer': true } : { 'data-sponsored': true, 'data-sponsored-placement': true })} className="mt-3 rounded-2xl border border-line bg-s0 px-3 py-3">
      {label ? <p data-labelled-offer-label className="text-[13px] font-semibold leading-5 text-t1">{label}</p> : null}
      <div className={label ? 'mt-2 flex items-start gap-3' : 'flex items-start gap-3'}>
        <div aria-hidden="true" className="flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-s2 text-[15px] font-bold text-t1">{mark}</div>
        <div className="min-w-0 flex-1">
          <p {...(label ? { 'data-labelled-offer-name': true } : {})} className="truncate text-[15px] font-bold leading-5 text-t1">{name}</p>
          {line ? <p {...(label ? { 'data-labelled-offer-line': true } : {})} className="truncate text-[15px] leading-5 text-t1">{line}</p> : null}
          <p {...(label ? { 'data-labelled-offer-chip': true } : { 'data-sponsored-label': true })} className="mt-0.5 text-[13px] leading-4 text-t2">{sponsored}</p>
          {applyUrl ? <a href={applyUrl} rel="sponsored nofollow noreferrer" className="mt-1 inline-flex min-h-11 items-center text-[15px] text-setup underline underline-offset-4">{cta}</a> : null}
        </div>
      </div>
    </div>
  )
}

export function XCardSkeleton() {
  return (
    <div data-x-skeleton aria-hidden="true" className="x-native min-w-0">
      <div className="mb-2 h-4 w-36 rounded-full bg-s2" />
      <div className="rounded-2xl border border-line bg-s0 px-4 py-3">
        <div className="flex items-start gap-3">
          <div className="h-10 w-10 rounded-full bg-s2" />
          <div className="grid flex-1 gap-2 pt-1">
            <div className="h-3 w-32 rounded-full bg-s2" />
            <div className="h-3 w-24 rounded-full bg-s2" />
          </div>
        </div>
        <div className="mt-3 h-4 w-full rounded-full bg-s2" />
        <div className="mt-2 h-4 w-4/5 rounded-full bg-s2" />
        <div className="mt-3 aspect-video rounded-2xl border border-line bg-s2" />
        <div className="mt-3 flex max-w-[425px] items-center justify-between">
          <div className="h-4 w-4 rounded-full bg-s2" />
          <div className="h-4 w-4 rounded-full bg-s2" />
          <div className="h-4 w-4 rounded-full bg-s2" />
          <div className="h-4 w-4 rounded-full bg-s2" />
        </div>
      </div>
    </div>
  )
}

export function XPostCard({ card, showLabelledOffer = true, decorative = false }: { card: PastedCard; showLabelledOffer?: boolean; decorative?: boolean }) {
  const { lang, t } = useLocale()
  const wire = t.preview.wire
  const chrome = exampleCopy(lang)
  const x = card.x
  const image = x?.media[0]
  const text = card.text ? shownText(stripXCardText(card.text)) : ''
  const runs = xTextRuns(text)
  const stamp = formatXTime(x?.createdAt ?? null)
  const icon = 'h-[18px] w-[18px]'
  return (
    <div {...(decorative ? { 'data-decorative-card': true } : { 'data-channel-card': 'x', 'data-layout': 'x', 'data-pasted-card': true, 'data-x-card': true })} className="x-native min-w-0">
      <p data-x-preview-label className="mb-2 text-[13px] leading-5 text-t2">{chrome.previewCaption}</p>
      <article className="rounded-2xl border border-line bg-s0 px-4 py-3">
        <div className="flex items-start gap-3">
          <XAvatar name={x?.name ?? null} handle={x?.handle ?? null} url={x?.avatarUrl ?? null} />
          <div className="min-w-0 flex-1">
            {x?.name || x?.verified === true ? (
              <p className="flex min-w-0 items-center gap-1 text-[15px] font-bold leading-5 text-t1">
                {x?.name ? <span className="truncate">{x.name}</span> : null}
                {x?.verified === true ? (
                  <span data-x-verified className="inline-flex shrink-0 items-center text-t1">
                    <CircleCheck className="h-[15px] w-[15px]" aria-hidden="true" />
                    <span className="sr-only">{chrome.verified}</span>
                  </span>
                ) : null}
              </p>
            ) : null}
            {x?.handle || stamp ? (
              <p className="truncate text-[15px] font-normal leading-5 text-t2">
                {x?.handle ? <span>@{x.handle}</span> : null}
                {x?.handle && stamp ? <span aria-hidden="true"> · </span> : null}
                {stamp ? <time dateTime={x?.createdAt ?? undefined}>{stamp}</time> : null}
              </p>
            ) : null}
          </div>
          <MoreHorizontal className="mt-0.5 h-[18px] w-[18px] shrink-0 text-t2" aria-hidden="true" />
        </div>
        {text ? (
          <p data-card-text className="mt-3 whitespace-pre-wrap break-words text-[15px] font-normal leading-5 text-t1">
            {runs.map((run, index) => run.kind === 'text'
              ? <span key={index}>{run.text}</span>
              : <span key={index} data-x-token={run.kind} className="text-setup">{run.text}</span>)}
          </p>
        ) : null}
        {image ? (
          <XImage url={image.url} width={image.width} height={image.height} alt={chrome.imageAlt} kind={image.kind} duration={image.durationS && image.durationS > 0 ? formatXDuration(image.durationS) : null} />
        ) : null}
        {shownCount(x?.metrics.replies ?? null) || shownCount(x?.metrics.likes ?? null) ? (
          <div data-x-actions className="mt-1 flex items-center gap-6">
            <XMetric name="replies" count={x?.metrics.replies ?? null} label={chrome.replies} icon={<MessageCircle className={icon} />} />
            <XMetric name="likes" count={x?.metrics.likes ?? null} label={chrome.likes} icon={<Heart className={icon} />} />
          </div>
        ) : null}
        {x?.postUrl ? (
          <a href={x.postUrl} rel="noopener noreferrer" className="inline-flex min-h-11 items-center text-[15px] text-setup underline underline-offset-4">{chrome.viewOnX}</a>
        ) : null}
      </article>
      {card.offer ? (
        <XOffer name={card.offer.name} line={card.offer.blurb || wire.fallbackBlurb} sponsored={wire.sponsored} applyUrl={card.offer.applyUrl} cta={wire.offerCta} label={card.offer.publicInfo ? card.offer.exampleLabel : undefined} />
      ) : showLabelledOffer ? (
        <XOffer name={examplePost.offerName} line={chrome.offerBlurb} sponsored={wire.sponsored} applyUrl="" cta="" label={wire.noMatch} />
      ) : null}
    </div>
  )
}

export function EmptyPreviewCard({ channel, prompt }: { channel: ShowcaseId; prompt: string }) {
  return (
    <div data-channel-card={channel} data-empty-card className="rounded-2xl border border-line bg-s0 p-5">
      <p className="font-display text-xl font-semibold leading-snug text-t1">{prompt}</p>
    </div>
  )
}
