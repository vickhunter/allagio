import { SiteFooter } from '@/overnight/SiteFooter'
import { SkipLink } from '@/overnight/SkipLink'
import { AskBeforeBed } from './sections/AskBeforeBed'
import { ConnectAgent } from './sections/ConnectAgent'
import { Hero } from './sections/Hero'
import { LiveDeals } from './sections/LiveDeals'
import { Placements } from './sections/Placements'
import { TradeMention } from './sections/TradeMention'
import { TwoSides } from './sections/TwoSides'
import { YouDecide } from './sections/YouDecide'

export function App() {
  return (
    <>
      <SkipLink />
      <main>
        <Hero />
        <AskBeforeBed />
        <Placements />
        <YouDecide />
        <TwoSides />
        <TradeMention />
        <LiveDeals />
        <ConnectAgent />
      </main>
      <SiteFooter />
    </>
  )
}
