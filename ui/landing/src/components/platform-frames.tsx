import { useState, type ReactNode } from 'react'
import {
  Bookmark,
  ChartColumn,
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
} from 'lucide-react'

import { sponsoredSlotParts } from '@/home/preview-section.mjs'
import { exampleCopy, examplePost } from '@/home/priya-card.mjs'
import { formatXCount, formatXDuration, formatXTime, normalizeCardText, showCardTitle, stripXCardText, xTextRuns, type previewView } from '@/home/preview-contract.mjs'
import { useLocale } from '@/i18n'
import type { ShowcaseId, ShowcaseMock } from '@/i18n/messages'

export function platformFromHostname(hostname: string): ShowcaseId {
  const host = hostname.toLowerCase()
  if (/(^|\.)(x\.com|twitter\.com)$/.test(host)) return 'x'
  if (/(^|\.)pinterest\.com$/.test(host) || /(^|\.)pin\.it$/.test(host)) return 'pinterest'
  if (/(^|\.)instagram\.com$/.test(host)) return 'instagram'
  if (/(^|\.)tiktok\.com$/.test(host)) return 'tiktok'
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

export function PastedPreviewCard({ card, showLabelledOffer = true }: { card: PastedCard; showLabelledOffer?: boolean }) {
  const { t } = useLocale()
  const wire = t.preview.wire
  const showTitle = showCardTitle(card.channel, card.title, card.text)
  const blog = card.channel === 'blog' || card.channel === 'generic'
  const normalized = normalizeCardText(card.channel, card.text)
  const text = blog ? normalized : (normalized ? shownText(normalized) : '')
  return (
    <article data-channel-card={card.channel} data-pasted-card className="min-w-0 rounded-2xl border border-line bg-s0 p-5">
      {card.imageUrl ? <img src={card.imageUrl} alt="" className="mb-4 max-h-72 w-full rounded-xl object-cover" /> : null}
      {(card.avatarUrl || card.author || card.handle) ? (
        <div className="flex items-center gap-3">
          {card.avatarUrl ? <img src={card.avatarUrl} alt="" className="h-10 w-10 shrink-0 rounded-full object-cover" /> : null}
          <div className="min-w-0">
            {card.author ? <p className="truncate text-sm font-semibold text-t1">{card.author}</p> : null}
            {card.handle ? <p className="truncate text-sm text-t2">@{card.handle}</p> : null}
          </div>
        </div>
      ) : null}
      {showTitle ? <p className="mt-2 font-display text-2xl font-bold leading-tight text-t1">{card.title}</p> : null}
      {text ? <p data-card-text className={blog ? 'mt-3 line-clamp-3 whitespace-pre-wrap break-words text-[16px] leading-relaxed text-t1' : 'mt-3 whitespace-pre-wrap break-words text-[16px] leading-relaxed text-t1'}>{text}</p> : null}
      {card.offer ? (
        <div data-sponsored data-sponsored-placement {...(card.offer.example ? { 'data-example-offer': true } : {})} className="mt-4 rounded-xl border border-line bg-s2/60 p-3">
          {card.offer.example ? <p data-example-offer-label className="text-[13px] font-semibold leading-5 text-t1">{card.offer.exampleLabel}</p> : null}
          <p data-sponsored-label className="mt-1 text-[11px] font-semibold uppercase tracking-[0.14em] text-t2">{wire.sponsored}</p>
          <p className="mt-1 font-display text-lg font-semibold leading-snug text-t1">{card.offer.name}</p>
          <p className="mt-1 break-words text-[15px] leading-relaxed text-t1">{card.offer.blurb || wire.fallbackBlurb}</p>
          {card.offer.applyUrl ? <a href={card.offer.applyUrl} className="mt-3 inline-flex min-h-11 items-center text-sm font-semibold text-t1 underline underline-offset-4">{wire.offerCta}</a> : null}
        </div>
      ) : showLabelledOffer ? (
        <ExampleOffer label={wire.noMatch} />
      ) : null}
    </article>
  )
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
          {duration ? <span data-x-duration className="absolute bottom-2 left-2 rounded-md bg-t1/80 px-1.5 py-0.5 text-[12px] font-medium leading-4 text-s0">{duration}</span> : null}
        </>
      ) : null}
    </div>
  )
}

function XMetric({ name, count, label, icon }: { name: string; count: number | null; label: string; icon: ReactNode }) {
  const shown = formatXCount(count)
  return (
    <div data-x-metric={name} className="flex items-center gap-1.5 py-2 text-t2">
      <span aria-hidden="true" className="inline-flex">{icon}</span>
      <span className="sr-only">{shown === null ? label : `${shown} ${label}`}</span>
      {shown !== null ? <span aria-hidden="true" className="text-[13px] leading-4">{shown}</span> : null}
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

export function XPostCard({ card, showLabelledOffer = true }: { card: PastedCard; showLabelledOffer?: boolean }) {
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
    <div data-channel-card="x" data-pasted-card data-x-card className="x-native min-w-0">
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
          <XImage url={image.url} width={image.width} height={image.height} alt={chrome.imageAlt} kind={image.kind} duration={formatXDuration(image.durationS)} />
        ) : null}
        <div data-x-actions className="mt-1 flex items-center justify-between">
          <XMetric name="replies" count={x?.metrics.replies ?? null} label={chrome.replies} icon={<MessageCircle className={icon} />} />
          <XMetric name="reposts" count={x?.metrics.reposts ?? null} label={chrome.reposts} icon={<Repeat2 className={icon} />} />
          <XMetric name="likes" count={x?.metrics.likes ?? null} label={chrome.likes} icon={<Heart className={icon} />} />
          <XMetric name="views" count={x?.metrics.views ?? null} label={chrome.views} icon={<ChartColumn className={icon} />} />
        </div>
        {x?.postUrl ? (
          <a href={x.postUrl} rel="noopener noreferrer" className="inline-flex min-h-11 items-center text-[15px] text-setup underline underline-offset-4">{chrome.viewOnX}</a>
        ) : null}
      </article>
      {card.offer ? (
        <XOffer name={card.offer.name} line={card.offer.blurb || wire.fallbackBlurb} sponsored={wire.sponsored} applyUrl={card.offer.applyUrl} cta={wire.offerCta} label={card.offer.example ? card.offer.exampleLabel : undefined} />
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
