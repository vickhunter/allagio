import { useEffect, useRef, useState, type FormEvent } from 'react'
import { audienceRanges } from '@/directory/client.mjs'
import { commonLanguages, languageLabel, otherLanguages } from '@/lib/languages'
import { categories } from '@/marketplace/categories.mjs'
import { ApiError, ownerApi } from './api'
import { Cards, Chips, Facts, Field, TextField, type FieldProblem } from './FormParts'
import { aboutLine, commonTopics, dealName, emptySpace, formProblem, mostTags, needsAddress, noun, openTo, openToLine, readersLine, readyToSend, spacePath, textOf, topicLabel, topicSlug, writingKinds, type OwnerSpace, type SpaceText } from './spaces'
import styles from './FormParts.module.css'

type Change = (changes: Partial<SpaceText>) => void

function Topics({ text, change, problem }: { text: SpaceText; change: Change; problem?: FieldProblem }) {
  const [adding, setAdding] = useState(false)
  const [words, setWords] = useState('')
  const slug = topicSlug(words)
  const full = text.topics.length >= mostTags

  function add() {
    if (!slug) return
    change({ topics: [...new Set([...text.topics, slug])] })
    setWords('')
    setAdding(false)
  }

  return (
    <Chips name="topics" legend="What it’s about" values={commonTopics} chosen={text.topics} most={mostTags} label={topicLabel} problem={problem} onChange={(topics) => change({ topics })}>
      {!adding && <button type="button" disabled={full} onClick={() => setAdding(true)}>Something else</button>}
      {adding && (
        <div className={styles.add}>
          <input
            autoFocus
            aria-label="Another subject"
            list="subjects"
            maxLength={40}
            value={words}
            onChange={({ target }) => setWords(target.value)}
            onKeyDown={(event) => { if (event.key === 'Enter') { event.preventDefault(); add() } }}
          />
          <datalist id="subjects">{categories.map(({ slug: value, label }) => <option key={value} value={label} />)}</datalist>
          <button type="button" disabled={!slug || full} onClick={add}>Add it</button>
        </div>
      )}
    </Chips>
  )
}

function Languages({ text, change, problem }: { text: SpaceText; change: Change; problem?: FieldProblem }) {
  const [adding, setAdding] = useState(false)
  const more = otherLanguages.filter((code) => !text.languages.includes(code)).sort((a, b) => languageLabel(a).localeCompare(languageLabel(b)))
  return (
    <Chips name="languages" legend="Language" values={commonLanguages} chosen={text.languages} most={mostTags} label={languageLabel} problem={problem} onChange={(languages) => change({ languages })}>
      {!adding && <button type="button" disabled={text.languages.length >= mostTags} onClick={() => setAdding(true)}>Another</button>}
      {adding && (
        <div className={styles.add}>
          <select autoFocus aria-label="Another language" value="" onChange={({ target }) => { change({ languages: [...text.languages, target.value] }); setAdding(false) }}>
            <option value="" disabled>Choose a language</option>
            {more.map((code) => <option key={code} value={code}>{languageLabel(code)}</option>)}
          </select>
        </div>
      )}
    </Chips>
  )
}

function Preview({ text }: { text: SpaceText }) {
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
      <p>Your name, your email and the web address.</p>
    </aside>
  )
}

export function SpaceForm({ space, onSaved, onChanged }: { space?: OwnerSpace; onSaved: (space: OwnerSpace) => void; onChanged?: (message: string) => void }) {
  const [text, setText] = useState(() => (space ? textOf(space) : emptySpace))
  const [busy, setBusy] = useState(false)
  const [problem, setProblem] = useState<FieldProblem>()
  const form = useRef<HTMLFormElement>(null)
  const what = noun(text.kind)
  const isWriting = writingKinds.some(({ value }) => value === text.kind)
  const isListed = space?.status === 'listed'

  const change: Change = (changes) => {
    setText((current) => ({ ...current, ...changes }))
    if (problem && problem.field in changes) setProblem(undefined)
  }

  useEffect(() => { if (problem) form.current?.querySelector<HTMLElement>('[aria-invalid]')?.focus() }, [problem])

  async function send(event: FormEvent) {
    event.preventDefault()
    const ready = readyToSend(text)
    const wrong = formProblem(ready)
    setProblem(wrong)
    if (wrong) return
    setBusy(true)
    try {
      const saved = await ownerApi<{ space: OwnerSpace }>(space ? spacePath(space) : '/spaces', space ? 'PATCH' : 'POST', space ? { ...ready, version: space.version } : ready)
      onSaved(saved.space)
    } catch (failure) {
      const { message, field } = failure as ApiError
      if (field === 'version') return onChanged?.(message)
      setProblem({ field: field ?? '', message })
      setBusy(false)
    }
  }

  return (
    <>
      <section className={styles.top}>
        <h1>{isListed ? 'What changed?' : 'What do you write?'}</h1>
        <p>{isListed ? 'Sponsors see the new text as soon as you save it. Deals and offers you already have stay as they are.' : 'Fill this in once. Sponsors find you, and nothing is agreed until you say yes.'}</p>
      </section>
      <section className={styles.low}>
        <form ref={form} className={styles.form} aria-busy={busy} onSubmit={send}>
          {isWriting && <Cards name="kind" legend="Your blog or newsletter" cards={writingKinds} chosen={text.kind} onChange={(kind) => change({ kind })} />}
          <TextField name="title" label="Its name" hint="Every sponsor sees this." problem={problem} required maxLength={120} value={text.title} onChange={(title) => change({ title })} />
          <TextField
            name="url"
            label="Web address"
            hint={`Only a sponsor you have a deal with sees it.${needsAddress(text.kind) ? '' : ' No web page? Leave it empty, and the sponsor confirms each mention.'}`}
            problem={problem}
            required={needsAddress(text.kind)}
            inputMode="url"
            autoCapitalize="none"
            spellCheck={false}
            maxLength={2000}
            value={text.url}
            onChange={(url) => change({ url })}
          />
          <Topics text={text} change={change} problem={problem} />
          <Languages text={text} change={change} problem={problem} />
          <Field name="audience" label="Readers a month" hint="A range is enough. Sponsors read that it’s your own count." problem={problem}>
            {(described) => (
              <select {...described} value={text.audience} onChange={({ target }) => change({ audience: target.value })}>
                <option value="">I’d rather not say</option>
                {[...audienceRanges].map(([size, range]) => <option key={size} value={size}>{range}</option>)}
              </select>
            )}
          </Field>
          <Chips name="welcomes" legend="What you’re open to" values={openTo} chosen={text.welcomes} label={dealName} problem={problem} onChange={(welcomes) => change({ welcomes })} />
          <TextField name="label" label="How you mark a paid mention" hint="Readers see this word next to every mention." problem={problem} minLength={2} maxLength={80} value={text.label} onChange={(label) => change({ label })} />
          <Field name="house_rules" label="House rules, if you have any" hint="Sponsors read them before they make an offer." problem={problem}>
            {(described) => <textarea {...described} rows={3} maxLength={500} value={text.house_rules} onChange={({ target }) => change({ house_rules: target.value })} />}
          </Field>
          <div>
            <button type="submit" className={styles.send} disabled={busy}>{isListed ? 'Save the changes' : `List my ${what}`}</button>
            {!isListed && <p className={styles.after}>Sponsors can find it at once. You can change it or take it down at any time.</p>}
          </div>
          <p role="alert" className={styles.problem}>{problem && !(problem.field in emptySpace) ? problem.message : ''}</p>
        </form>
        <Preview text={text} />
      </section>
    </>
  )
}
