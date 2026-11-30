import { useState, type KeyboardEvent } from 'react'
import { AtSign, Camera, FileText, Mail, Mic, Music2, Pin, SquarePlay } from 'lucide-react'

import { cn } from '@/lib/utils'
import { EmptyPreviewCard, PlatformPostFrame } from '@/components/platform-frames'
import { PostPreview } from '@/components/PostPreview'
import { useLocale } from '@/i18n'
import type { PreviewGroups } from '@/lib/preview-groups.mjs'
import type { ShowcaseId, ShowcaseMock, ShowcasePlatform } from '@/i18n/messages'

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

function mockFromPreview(preview: PreviewGroups, fallback: ShowcaseMock): ShowcaseMock {
  return {
    author: preview.author || fallback.author,
    handle: '',
    title: preview.title || fallback.title,
    body: preview.excerpt || fallback.body,
    offer: preview.suggestion?.line || fallback.offer,
    meta: '',
  }
}

function SlotPanel({ platform }: { platform: ShowcasePlatform }) {
  const { t } = useLocale()
  return (
    <div className="flex h-full flex-col justify-center rounded-2xl border border-line bg-s1 p-6">
      <p className="text-[11px] font-semibold uppercase tracking-[0.14em] text-t2">{t.showcase.slotKicker}</p>
      <p className="mt-2 font-display text-2xl font-bold leading-tight text-t1">{t.showcase.slotHeading}</p>
      <p className="mt-3 text-[15px] leading-relaxed text-t2">{t.showcase.slotBody}</p>
      <p className="mt-4 text-sm text-t2">On {platform.name}</p>
    </div>
  )
}

export function PlatformShowcase() {
  const { t } = useLocale()
  const platforms = t.showcase.platforms
  const [active, setActive] = useState(0)
  const [drawn, setDrawn] = useState<Partial<Record<ShowcaseId, ShowcaseMock>>>({})
  const platform = platforms[active]
  const drawnMock = drawn[platform.id]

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

  function onDrawn(tab: ShowcaseId, preview: PreviewGroups | null) {
    setDrawn((current) => {
      const next = { ...current }
      if (!preview) delete next[tab]
      else {
        const base = platforms.find((item) => item.id === tab)
        if (base) next[tab] = mockFromPreview(preview, base.mock)
      }
      return next
    })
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
      <div className="mt-5">
        <PostPreview channel={platform.id} onDrawn={onDrawn} />
      </div>
      <div id="showcase-panel" role="tabpanel" aria-labelledby={`showcase-tab-${platform.id}`} className="mt-5">
        <div key={platform.id} className="grid items-start gap-5 lg:grid-cols-[minmax(0,1.15fr)_minmax(260px,0.85fr)]">
          {drawnMock
            ? <PlatformPostFrame platform={platform.id} mock={drawnMock} />
            : <EmptyPreviewCard channel={platform.id} prompt={t.showcase.emptyPrompt} offer={platform.mock.offer} />}
          <SlotPanel platform={platform} />
        </div>
      </div>
    </div>
  )
}
