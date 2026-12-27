import { useState } from 'react'
import page from '@/overnight/page.module.css'
import { matching } from './copy'
import styles from './PostMatches.module.css'

export function PostMatches() {
  const [selected, setSelected] = useState(matching.posts[0])
  return (
    <section className={`${page.band} ${styles.matches}`}>
      <div>
        <h2 className={page.heading}>{matching.title}</h2>
        <p className={styles.lead}>{matching.lead}</p>
        <div className={styles.posts} role="radiogroup" aria-label="Post">
          {matching.posts.map((post) => (
            <label key={post.id}>
              <input type="radio" name="post" checked={post === selected} onChange={() => setSelected(post)} />
              <b>{post.title}</b>
              <span>{post.place}</span>
            </label>
          ))}
        </div>
      </div>
      <div className={styles.result}>
        <div aria-live="polite">
          {selected.offers.map(({ score, name, reason, pays }) => (
            <article key={name}>
              <b className={styles.score}>{score}</b>
              <div>
                <h3>{name}</h3>
                <p>{reason}</p>
                <p className={styles.pays}>{pays}</p>
              </div>
            </article>
          ))}
          {selected.offers.length === 0 && (
            <div className={styles.none}>
              <h3>Nothing fits this one.</h3>
              <p>That is a normal answer. Your agent won’t fill the space with something your readers don’t need.</p>
            </div>
          )}
        </div>
        <p className={styles.note}>Example posts, offers and scores. The score is out of 100.</p>
      </div>
    </section>
  )
}
