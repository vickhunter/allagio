import { Facts } from './FormParts'
import { aboutLine, emptySpace, noun, openToLine, readersLine, type SpaceText } from './spaces'
import styles from './FormParts.module.css'

export function SpacePreview({ text, address }: { text: SpaceText; address?: string }) {
  const readers = readersLine(text.audience)
  return (
    <aside className={styles.preview} aria-label="What sponsors see">
      <p className={styles.caption}>What sponsors see</p>
      <h2>{text.title.trim() || `Your ${noun(text.kind)}`}</h2>
      <p>{aboutLine(text)}</p>
      <Facts facts={[
        ['Readers a month', readers && `${readers}, by their own count`],
        ['Open to', openToLine(text.welcomes)],
        ['Marks mentions as', text.label.trim() || emptySpace.label],
        ['House rules', text.house_rules.trim()],
      ]} />
      <h3>What they don’t see</h3>
      {address ? <p>Your name, your email and the web address, <a href={address} rel="noreferrer">{address}</a>. Only a sponsor you have a deal with gets the address.</p> : <p>Your name, your email and the web address.</p>}
    </aside>
  )
}
