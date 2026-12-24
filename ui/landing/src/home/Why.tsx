import { BadgePercent, Compass, ShieldCheck } from 'lucide-react'

import { useLocale } from '@/i18n'

const icons = [Compass, BadgePercent, ShieldCheck]

export function Why() {
  const { t } = useLocale()
  return (
    <section id="why" aria-labelledby="why-h" className="scroll-mt-24 border-t border-line bg-inv text-tinv">
      <div className="container mx-auto px-4 py-16 md:px-8 md:py-24">
        <div className="mx-auto max-w-5xl">
          <h2
            id="why-h"
            className="h-display editorial-title max-w-3xl text-4xl font-normal tracking-tight text-balance sm:text-6xl"
          >
            {t.why.heading}
          </h2>
        </div>
        <div className="mx-auto mt-12 grid max-w-5xl gap-8 border-t border-tinv/15 pt-8 sm:grid-cols-3">
          {t.why.cards.map((card, i) => {
            const Icon = icons[i]
            return (
              <article key={card.title} className="text-left">
                <span className="inline-flex size-10 items-center justify-center rounded-xl border border-tinv/15 bg-tinv/5 text-maker-brand">
                  <Icon className="size-5" aria-hidden="true" />
                </span>
                <h3 className="mt-4 text-xl font-semibold tracking-tight text-tinv">
                  {card.title}
                </h3>
                <p className="mt-2 text-sm leading-relaxed text-tinv2">
                  {card.body}
                </p>
              </article>
            )
          })}
        </div>
        <p className="mx-auto mt-10 max-w-2xl text-sm leading-relaxed text-tinv2">
          {t.why.trust}
        </p>
      </div>
    </section>
  )
}
