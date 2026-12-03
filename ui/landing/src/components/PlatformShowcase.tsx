import { useEffect, useState, type KeyboardEvent } from 'react'
import { AtSign, Camera, FileText, Mail, Mic, Music2, Pin, SquarePlay } from 'lucide-react'

import { DefaultFeed } from '@/components/DefaultFeed'
import { cn } from '@/lib/utils'
import { EmptyPreviewCard, PastedPreviewCard } from '@/components/platform-frames'
import { PostPreview } from '@/components/PostPreview'
import { feedFor, parseDefaultOffers } from '@/home/default-feed.mjs'
import { useLocale } from '@/i18n'
import type { previewView } from '@/home/preview-contract.mjs'
import type { ShowcaseId } from '@/i18n/messages'

type PastedCard = NonNullable<ReturnType<typeof previewView>['card']>

const tabIcons: Record<ShowcaseId, typeof AtSign> = {
  x: AtSign,
  pinterest: Pin,
  instagram: Camera,
  tiktok: Music2,
  youtube: SquarePlay,
  newsletter: Mail,
  blog: FileText,
  podcast: Mic,
}

function SlotPanel() {
  const { t } = useLocale()
  return (
    <div data-slot-panel className="rounded-2xl border border-line bg-s1 p-6">
      <p className="text-[15px] leading-relaxed text-t1">{t.showcase.slotNote}</p>
    </div>
  )
}

export function PlatformShowcase() {
  const { t } = useLocale()
  const platforms = t.showcase.platforms
  const [active, setActive] = useState(0)
  const [drawn, setDrawn] = useState<Partial<Record<ShowcaseId, PastedCard | null>>>({})
  const [seed, setSeed] = useState<Record<string, { blurb: string; applyUrl: string }>>({})
  const [offersPending, setOffersPending] = useState(true)
  const platform = platforms[active]
  const drawnCard = drawn[platform.id]
  const attempted = Object.prototype.hasOwnProperty.call(drawn, platform.id)
  const posts = feedFor(platform.id)

  useEffect(() => {
    const controller = new AbortController()
    fetch('/api/preview/default-offers', {
      headers: { accept: 'application/json' },
      cache: 'no-store',
      signal: controller.signal,
    })
      .then(async (response) => {
        if (!response.ok) throw new Error('default offers unavailable')
        return response.json()
      })
      .then((body) => {
        if (!controller.signal.aborted) setSeed(parseDefaultOffers(body))
      })
      .catch(() => {
        if (!controller.signal.aborted) setSeed({})
      })
      .finally(() => {
        if (!controller.signal.aborted) setOffersPending(false)
      })
    return () => controller.abort()
  }, [])

  function handleKeyDown(event: KeyboardEvent<HTMLDivElement>) {
    const last = platforms.length - 1
    let next: number | null = null
    if (event.key === 'ArrowRight') next = active === last ? 0 : active + 1
    else if (event.key === 'ArrowLeft') next = active === 0 ? last : active - 1
    else if (event.key === 'Home') next = 0
    else if (event.key === 'End') next = last
    if (next === null) return
    event.preventDefault()
    setActive(next)
    document.getElementById(`showcase-tab-${platforms[next].id}`)?.focus()
  }

  function onDrawn(tab: ShowcaseId, card: PastedCard | null) {
    setDrawn((current) => ({ ...current, [tab]: card }))
  }

  return (
    <div>
      <div
        role="tablist"
        aria-label={t.showcase.tabsLabel}
        onKeyDown={handleKeyDown}
        className="flex gap-2 overflow-x-auto pb-1 [-ms-overflow-style:none] [scrollbar-width:none] [&::-webkit-scrollbar]:hidden"
      >
        {platforms.map((item, i) => {
          const Icon = tabIcons[item.id]
          const selected = i === active
          return (
            <button
              key={item.id}
              id={`showcase-tab-${item.id}`}
              type="button"
              role="tab"
              aria-selected={selected}
              aria-controls="showcase-panel"
              tabIndex={selected ? 0 : -1}
              onClick={() => setActive(i)}
              className={cn(
                'inline-flex min-h-11 shrink-0 items-center gap-1.5 rounded-full border px-3.5 text-[13px] font-semibold transition-colors',
                selected ? 'border-t1 bg-t1 text-s0' : 'border-line bg-s1 text-t2 hover:text-t1'
              )}
            >
              <Icon className="h-3.5 w-3.5" aria-hidden="true" />
              {item.name}
            </button>
          )
        })}
      </div>
      <div className="mt-8 flex items-center gap-4">
        <span className="h-px flex-1 bg-line" aria-hidden="true" />
        <span className="text-[13px] font-semibold uppercase tracking-[0.12em] text-t2">{t.previewSection.tryLabel}</span>
        <span className="h-px flex-1 bg-line" aria-hidden="true" />
      </div>
      <div className="mt-5">
        <PostPreview channel={platform.id} onDrawn={onDrawn} />
      </div>
      <div id="showcase-panel" role="tabpanel" aria-labelledby={`showcase-tab-${platform.id}`} className="mt-5">
        <div key={platform.id} className="grid items-start gap-5 lg:grid-cols-[minmax(0,1.15fr)_minmax(260px,0.85fr)]">
          {drawnCard
            ? <PastedPreviewCard card={drawnCard} />
            : attempted || posts.length === 0
              ? <EmptyPreviewCard channel={platform.id} prompt={t.showcase.emptyPrompt} />
              : (
                <DefaultFeed
                  channel={platform.id}
                  channelName={platform.name}
                  posts={posts}
                  seed={seed}
                  pending={offersPending}
                  offerCta={t.preview.wire.offerCta}
                />
              )}
          <SlotPanel />
        </div>
      </div>
    </div>
  )
}
