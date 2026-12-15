import { useLocale } from '@/i18n'
import { useSource, withSource } from '@/lib/source'
import { setupHref } from '@/home/hero-copy.mjs'
import { AgentClientChips } from '@/components/agent-logos'

export function ClientStrip() {
  const { t } = useLocale()
  const source = useSource()
  return (
    <section id="clients" aria-labelledby="clients-h" className="scroll-mt-24 border-t border-line px-4 py-10">
      <h2 id="clients-h" className="mx-auto max-w-2xl text-center text-lg font-semibold tracking-tight text-t1">{t.clients.heading}</h2>
      <AgentClientChips />
      <p className="mt-6 text-center">
        <a href={withSource(`${setupHref}#install`, source)} data-track="clients-agents" className="inline-flex min-h-11 items-center text-sm font-semibold text-t1 underline decoration-line-strong underline-offset-4 transition-colors hover:decoration-t1">
          {t.clients.link}
        </a>
      </p>
    </section>
  )
}
