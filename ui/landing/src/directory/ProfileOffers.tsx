import { CargoBoat } from '@/overnight/CargoBoat'
import { offerLabel, offerPrice, openOffersTitle } from './offers'
import type { DirectoryCard } from './types'
import styles from './Profile.module.css'

export function ProfileOffers({ member }: { member: DirectoryCard }) {
  const { kind, offers = [], open_offers: open } = member
  const maker = kind === 'maker'
  const bargain = maker ? 'Each price is a starting point. Your agent can ask for a better one.' : 'Each price is a starting point. Your agent can bargain.'
  const more = open - offers.length

  return (
    <section className={styles.offers}>
      <div>
        <h2>{maker || open === 0 ? openOffersTitle(open) : 'What you can ask for'}</h2>
        <p>{open === 0 ? 'Nothing is on offer today. Come back, or look at the marketplace.' : bargain}</p>
        {more > 0 && <p>And {more} more. Your agent can find them all.</p>}
      </div>
      <ul>
        {offers.map((offer, index) => (
          <li key={index}>
            <CargoBoat
              label={offerLabel(offer)}
              title={<h3>{offer.link ? <a href={offer.link}>{offer.title}</a> : offer.title}</h3>}
              price={offerPrice(offer)}
              hull={offer.link ? 'sun' : maker ? 'gold' : 'noon'}
            />
          </li>
        ))}
      </ul>
    </section>
  )
}
