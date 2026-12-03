import { useState } from 'react'

import { feedOffer } from '@/home/default-feed.mjs'

type FeedPost = {
  channel: 'blog' | 'x'
  url: string
  title: string
  text: string
  author: string
  date: string
  dateLabel: string
}

type OfferSeed = Record<string, { name?: string; blurb: string; applyUrl: string }>
type Pairing = { url: string; key: string }

function OfferLine({ post, seed, pairings, pending, offerCta }: { post: FeedPost; seed: OfferSeed; pairings: Pairing[]; pending: boolean; offerCta: string }) {
  const [open, setOpen] = useState(false)
  if (pending) {
    return <div data-offer-skeleton aria-hidden="true" className="mt-4 h-11 rounded-xl bg-s2" />
  }
  const offer = feedOffer(post, seed, pairings)
  if (!offer) return null
  const detail = offer.blurb || offer.applyUrl
  return (
    <div data-default-offer={offer.name} className="mt-4 border-t border-line pt-3">
      {detail ? (
        <button
          type="button"
          aria-expanded={open}
          onClick={() => setOpen((current) => !current)}
          className="min-h-11 text-left font-display text-lg font-semibold text-t1"
        >
          {offer.name}
        </button>
      ) : (
        <p className="font-display text-lg font-semibold text-t1">{offer.name}</p>
      )}
      {open && detail ? (
        <div className="mt-2">
          {offer.blurb ? <p className="text-[15px] leading-relaxed text-t1">{offer.blurb}</p> : null}
          {offer.applyUrl ? (
            <a href={offer.applyUrl} rel="sponsored nofollow noreferrer" className="mt-2 inline-flex min-h-11 items-center text-sm font-semibold text-t1 underline underline-offset-4">
              {offerCta}
            </a>
          ) : null}
        </div>
      ) : null}
    </div>
  )
}

export function DefaultFeed({
  channel,
  channelName,
  posts,
  seed,
  pairings,
  pending,
  offerCta,
}: {
  channel: string
  channelName: string
  posts: FeedPost[]
  seed: OfferSeed
  pairings: Pairing[]
  pending: boolean
  offerCta: string
}) {
  return (
    <div data-default-feed data-channel-card={channel} aria-busy={pending} className="grid gap-4">
      {posts.map((post) => (
        <article key={post.url} data-default-card data-post-url={post.url} className="rounded-2xl border border-line bg-s0 p-5">
          <p className="text-[13px] text-t2">
            {channelName}
            {' · '}
            <time dateTime={post.date}>{post.dateLabel}</time>
          </p>
          <p className="mt-2 text-sm font-semibold text-t1">{post.author}</p>
          <h3 className="mt-2 font-display text-2xl font-bold leading-tight text-t1">
            <a href={post.url} className="text-t1 underline-offset-4 hover:underline">{post.title}</a>
          </h3>
          {post.text ? <p className="mt-3 whitespace-pre-wrap break-words text-[16px] leading-relaxed text-t1">{post.text}</p> : null}
          <OfferLine post={post} seed={seed} pairings={pairings} pending={pending} offerCta={offerCta} />
        </article>
      ))}
    </div>
  )
}
