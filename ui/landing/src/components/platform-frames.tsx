import type { ReactNode } from 'react'
import {
  Bookmark,
  Heart,
  Mail,
  MessageCircle,
  Mic,
  Music2,
  Pin,
  Play,
  Repeat2,
  Share2,
  SquarePlay,
} from 'lucide-react'

import { displayOfferLine, offerCta, offerSlotLabel, sponsoredLabel } from '@/home/preview-section.mjs'
import { showCardTitle, type previewView } from '@/home/preview-contract.mjs'
import type { ShowcaseId, ShowcaseMock } from '@/i18n/messages'

export function platformFromHostname(hostname: string): ShowcaseId {
  const host = hostname.toLowerCase()
  if (/(^|\.)(x\.com|twitter\.com)$/.test(host)) return 'x'
  if (host.includes('pinterest.') || /(^|\.)pin\.it$/.test(host)) return 'pinterest'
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

function SlotLine({ line, dark }: { line: string; dark?: boolean }) {
  const shown = displayOfferLine(line)
  return (
    <div data-offer-slot className={dark
      ? 'mt-3 rounded-xl border border-dashed border-white/40 p-3'
      : 'mt-3 rounded-xl border border-dashed border-line bg-s2/60 p-3'}>
      <p className={dark ? 'text-[11px] font-semibold uppercase tracking-[0.14em] text-white/70' : 'text-[11px] font-semibold uppercase tracking-[0.14em] text-t2'}>{offerSlotLabel}</p>
      {shown ? <p className={dark ? 'mt-1 text-[15px] leading-snug text-white' : 'mt-1 font-display text-lg font-semibold leading-snug text-t1'}>{shown}</p> : null}
    </div>
  )
}

function XFrame({ mock }: { mock: ShowcaseMock }) {
  return (
    <div data-channel-card="x" className="rounded-2xl border border-line bg-s0 p-4">
      <div className="flex items-center gap-3">
        <Mark letter={mock.author} />
        <p className="min-w-0 truncate font-display text-base font-bold text-t1">{mock.author}</p>
        <span className="ml-auto font-display text-lg font-bold text-t1" aria-hidden="true">𝕏</span>
      </div>
      {mock.body ? <p className="mt-4 text-[17px] leading-relaxed text-t1">{mock.body}</p> : null}
      <SlotLine line={mock.offer} />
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
      <SlotLine line={mock.offer} />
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
        <SlotLine line={mock.offer} />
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
        <SlotLine line={mock.offer} dark />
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
        <SlotLine line={mock.offer} />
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
        <SlotLine line={mock.offer} />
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
      <SlotLine line={mock.offer} />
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
      <SlotLine line={mock.offer} />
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

export function PastedPreviewCard({ card }: { card: PastedCard }) {
  const showTitle = showCardTitle(card.channel, card.title, card.text)
  const text = card.text ? shownText(card.text) : ''
  return (
    <article data-channel-card={card.channel} data-pasted-card className="min-w-0 rounded-2xl border border-line bg-s0 p-5">
      {card.imageUrl ? <img src={card.imageUrl} alt="" className="mb-4 max-h-72 w-full rounded-xl object-cover" /> : null}
      {card.author ? <p className="text-sm font-semibold text-t1">{card.author}</p> : null}
      {showTitle ? <p className="mt-2 font-display text-2xl font-bold leading-tight text-t1">{card.title}</p> : null}
      {text ? <p className="mt-3 whitespace-pre-wrap break-words text-[16px] leading-relaxed text-t1">{text}</p> : null}
      {card.offer ? (
        <div data-sponsored className="mt-4 rounded-xl border border-dashed border-line bg-s2/60 p-3">
          <p className="text-[11px] font-semibold uppercase tracking-[0.14em] text-t2">{sponsoredLabel}</p>
          <p className="mt-1 font-display text-lg font-semibold leading-snug text-t1">{card.offer.name}</p>
          <p className="mt-1 break-words text-[15px] leading-relaxed text-t1">{card.offer.blurb}</p>
          {card.offer.applyUrl ? <a href={card.offer.applyUrl} className="mt-3 inline-flex min-h-11 items-center text-sm font-semibold text-t1 underline underline-offset-4">{offerCta}</a> : null}
        </div>
      ) : <SlotLine line="" />}
    </article>
  )
}

export function EmptyPreviewCard({ channel, prompt, offer }: { channel: ShowcaseId; prompt: string; offer: string }) {
  return (
    <div data-channel-card={channel} data-empty-card className="rounded-2xl border border-line bg-s0 p-5">
      <p className="font-display text-xl font-semibold leading-snug text-t1">{prompt}</p>
      <SlotLine line={offer} />
    </div>
  )
}
