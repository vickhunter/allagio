import assert from 'node:assert/strict'
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { dirname, join } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import { channelUnsupported, detectLinkPlatform, displayOfferLine, previewSectionCopy, previewUrlDecision, previewWireCopy, sectionCopy, sectionFailsCopyLint, showcaseCopy, showcaseMockFromPreview, sponsoredSlotParts, unsupportedSocialHost } from './preview-section.mjs'
import { previewCopyByLocale } from './preview-locale-copy.mjs'
import { exampleLocales } from './priya-card.mjs'
import { adaptPreview, closestLead } from '../lib/preview-groups.mjs'

const srcRoot = join(dirname(fileURLToPath(import.meta.url)), '..')
const bannedPlaceholders = [
  'The post text sits here.',
  'The caption sits here.',
  'The pin text sits here.',
  'The description sits here.',
  'The issue text sits here.',
  'Pin title',
  'Video title',
  'Post title',
  'Issue title',
  'Episode title',
  'The offer sits here.',
  'The offer sits on this line.',
  "'Author'",
  '"Author"',
]

function sourceFiles(dir, out = []) {
  for (const name of readdirSync(dir)) {
    if (name === 'node_modules' || name === 'dist') continue
    const path = join(dir, name)
    if (statSync(path).isDirectory()) sourceFiles(path, out)
    else if (/\.(mjs|ts|tsx)$/.test(name) && !name.endsWith('.test.mjs')) out.push(path)
  }
  return out
}

test('example chrome is translated in every locale', () => {
  const all = exampleLocales()
  for (const lang of ['es', 'fr', 'hi', 'zh']) {
    assert.notEqual(all[lang].label, all.en.label, lang)
    assert.notEqual(all[lang].negotiation, all.en.negotiation, lang)
    assert.notEqual(all[lang].viewOnX, all.en.viewOnX, lang)
    assert.notEqual(all[lang].previewCaption, all.en.previewCaption, lang)
    assert.notEqual(all[lang].imageAlt, all.en.imageAlt, lang)
    assert.notEqual(all[lang].replies, all.en.replies, lang)
    assert.notEqual(all[lang].offerBlurb, all.en.offerBlurb, lang)
    assert.notEqual(all[lang].termsValue, all.en.termsValue, lang)
  }
})

test('the illustrative example card has no link', () => {
  const text = readFileSync(join(srcRoot, 'home/priya-card.mjs'), 'utf8')
  assert.equal(text.includes('http'), false)
  assert.equal(text.includes('apply_url'), false)
  assert.match(text, /Priya/)
  assert.match(text, /Agent negotiation/)
})

test('the retired no-match sentence stays out of the preview sources', () => {
  const retired = 'No listed offer matches this post yet.'
  for (const path of sourceFiles(srcRoot)) {
    assert.equal(readFileSync(path, 'utf8').includes(retired), false, path)
  }
  assert.equal(sectionCopy().includes(retired), false)
})

test('preview section copy allows the disclosure and fails partner, official, open source, and Victor', () => {
  const text = sectionCopy()
  assert.match(text, /This is a preview\. Allagio is in test mode and moves no money\./)
  assert.match(text, /Paste a public post link/)
  assert.equal(text.includes('example.com'), false)
  assert.equal(sectionFailsCopyLint(text), false)
  for (const extra of ['a partner', 'our partners', 'an official post', 'open source', 'open-source', 'Victor']) {
    assert.equal(sectionFailsCopyLint(`${text}\n${extra}`), true, extra)
  }
})

test('a generic partner sentence stays blank, and a named offer keeps its name', () => {
  assert.equal(displayOfferLine(''), '')
  assert.equal(displayOfferLine('Sponsored — a partner whose product fits this post would take this line.'), '')
  assert.equal(displayOfferLine('Sponsored — Field Notes: a pocket notebook.'), 'Field Notes: a pocket notebook.')
})

test('placeholder authors, captions, and titles do not return', () => {
  assert.match(sectionCopy(), /Paste a link above to see your post here/)
  for (const platform of showcaseCopy.platforms) {
    assert.equal(platform.mock.author, '')
    assert.equal(platform.mock.handle, '')
    assert.equal(platform.mock.title, '')
    assert.equal(platform.mock.body, '')
    assert.equal(platform.mock.meta, '')
    assert.equal(platform.mock.offer, '')
  }
  for (const path of sourceFiles(srcRoot)) {
    const text = readFileSync(path, 'utf8')
    for (const phrase of bannedPlaceholders) {
      assert.equal(text.includes(phrase), false, `${path} still has ${phrase}`)
    }
  }
})

test('unsupported social hosts use exact registrable domains or dot suffixes', () => {
  assert.equal(unsupportedSocialHost('notlinkedin.com'), false)
  assert.equal(unsupportedSocialHost('linkedin.com.evil.test'), false)
  assert.equal(unsupportedSocialHost('www.linkedin.com'), true)
  assert.equal(unsupportedSocialHost('m.tiktok.com'), true)
  assert.equal(unsupportedSocialHost('m.facebook.com'), true)
  assert.equal(unsupportedSocialHost('www.fb.watch'), true)
  assert.equal(unsupportedSocialHost('notfacebook.com'), false)
  assert.equal(unsupportedSocialHost('www.pinterest.co.uk'), true)
  assert.equal(unsupportedSocialHost('pinterest.ph'), true)
  assert.equal(unsupportedSocialHost('pinterest.ru'), true)
  assert.equal(unsupportedSocialHost('pinterest.com.evil.test'), false)
  assert.equal(channelUnsupported('blog', 'https://www.linkedin.com/feed/update/1'), true)
  assert.equal(channelUnsupported('blog', 'https://notlinkedin.com/post'), false)
  assert.equal(channelUnsupported('blog', 'https://linkedin.com.evil.test/post'), false)
})

test('the pasted URL platform is detected before the selected tab', () => {
  const cases = [
    ['blog', 'https://x.com/someone/status/1', 'mismatch', 'x'],
    ['x', 'https://journal.test/post', 'mismatch', 'page'],
    ['instagram', 'https://x.com/someone/status/1', 'mismatch', 'x'],
    ['x', 'https://www.instagram.com/p/1', 'unsupported', 'unsupported'],
    ['blog', 'https://www.facebook.com/user/posts/1', 'unsupported', 'unsupported'],
    ['facebook', 'https://x.com/someone/status/1', 'mismatch', 'x'],
    ['newsletter', 'https://journal.test/post', 'ok', 'page'],
    ['blog', 'https://journal.test/post', 'ok', 'page'],
    ['podcast', 'https://journal.test/post', 'ok', 'page'],
    ['x', 'https://twitter.com/someone/status/1', 'ok', 'x'],
    ['youtube', 'https://youtu.be/abc', 'ok', 'youtube'],
  ]
  for (const [tab, url, state, platform] of cases) {
    assert.deepEqual(previewUrlDecision(tab, url), { state, platform }, `${tab} ${url}`)
  }
  assert.equal(detectLinkPlatform('https://www.youtube.com/watch?v=abc'), 'youtube')
})

test('a real no-match response maps to an empty offer slot and the no-match note', () => {
  const result = adaptPreview({ title: 'Sourdough timing', text: 'A crumb and a starter.', offer: null, offers: [], slot: null })
  assert.equal(result.kind, 'closest')
  assert.equal(result.suggestion, null)
  assert.equal(result.verified.length, 0)
  assert.equal(result.suggested.length, 0)
  const mock = showcaseMockFromPreview(result, { author: '', handle: '', title: '', body: '', offer: '', meta: '' }, closestLead)
  assert.equal(mock.offer, '')
  assert.equal(displayOfferLine(mock.offer), '')
  assert.equal(mock.emptyNote, 'Example offer, not a real listing')
})

test('the live generic no-match suggestion is suppressed before drawing the card', () => {
  const result = adaptPreview({
    title: 'Sourdough timing',
    text: 'A crumb and a starter.',
    offer: null,
    offers: [],
    slot: null,
    suggestion: {
      kind: 'partner_mention',
      name: 'Suggested partner',
      line: 'Sponsored — a partner whose product fits this post would take this line.',
      note: 'No listed program matched; a matching partner could fill this slot.',
    },
  })
  assert.equal(result.kind, 'closest')
  assert.equal(result.suggestion, null)
  const mock = showcaseMockFromPreview(result, { author: '', handle: '', title: '', body: '', offer: '', meta: '' }, closestLead)
  assert.equal(mock.offer, '')
  assert.equal(mock.emptyNote, 'Example offer, not a real listing')
})

test('the sponsored disclosure is separate from a filled offer and absent when empty', () => {
  assert.deepEqual(sponsoredSlotParts('Sponsored — Field Notes: a pocket notebook.', 'Sponsored, via Allagio'), {
    label: 'Sponsored, via Allagio',
    line: 'Field Notes: a pocket notebook.',
  })
  assert.equal(sponsoredSlotParts('', 'Sponsored, via Allagio'), null)
})

function sourceValue(source, key) {
  const match = source.match(new RegExp(`${key}: '((?:\\\\'|[^'])*)'`))
  return match ? match[1].replace(/\\'/g, "'") : ''
}

test('localized preview and showcase copy does not fall back to English', () => {
  const englishSection = Object.values(previewSectionCopy)
  const englishShowcase = [
    showcaseCopy.tabsLabel,
    showcaseCopy.slotNote,
    showcaseCopy.emptyPrompt,
    showcaseCopy.unsupported,
    showcaseCopy.unsupportedNext,
    showcaseCopy.mismatchX,
    showcaseCopy.mismatchYouTube,
    showcaseCopy.mismatchPage,
  ]
  const englishWire = [
    previewWireCopy.sponsored,
    previewWireCopy.offerCta,
    previewWireCopy.noMatch,
    previewWireCopy.fallbackBlurb,
    previewWireCopy.mismatchMessage,
    previewWireCopy.mismatchNext,
    ...Object.values(previewWireCopy.errors).flatMap((copy) => [copy.message, copy.next]),
  ]
  const brands = new Set(['X', 'Pinterest', 'Instagram', 'Facebook', 'TikTok', 'YouTube'])
  for (const locale of ['es', 'fr', 'hi', 'zh']) {
    const copy = previewCopyByLocale[locale]
    assert.equal(copy.pastePlaceholder === 'Paste a public post link', false, `${locale} placeholder`)
    for (const [index, value] of Object.values(copy.previewSection).entries()) {
      assert.equal(value === englishSection[index], false, `${locale} previewSection ${index}`)
    }
    const localizedShowcase = [
      copy.showcase.tabsLabel,
      copy.showcase.slotNote,
      copy.showcase.emptyPrompt,
      copy.showcase.unsupported,
      copy.showcase.unsupportedNext,
      copy.showcase.mismatchX,
      copy.showcase.mismatchYouTube,
      copy.showcase.mismatchPage,
    ]
    for (const [index, value] of localizedShowcase.entries()) {
      assert.equal(value === englishShowcase[index], false, `${locale} showcase ${index}`)
    }
    const localizedWire = [
      copy.wire.sponsored,
      copy.wire.offerCta,
      copy.wire.noMatch,
      copy.wire.fallbackBlurb,
      copy.wire.mismatchMessage,
      copy.wire.mismatchNext,
      ...Object.values(copy.wire.errors).flatMap((issue) => [issue.message, issue.next]),
    ]
    for (const [index, value] of localizedWire.entries()) {
      assert.equal(value === englishWire[index], false, `${locale} wire ${index}`)
    }
    assert.equal(copy.wire.tabs.blog === 'Blog', false, `${locale} blog tab`)
    for (const platform of copy.showcase.platforms) {
      if (brands.has(platform.name)) continue
      assert.equal(platform.name === 'Newsletter' || platform.name === 'Blog' || platform.name === 'Podcast', false, `${locale} ${platform.id}`)
    }

    const source = readFileSync(join(srcRoot, 'i18n', `${locale}.ts`), 'utf8')
    for (const key of ['pathCaption', 'placementNote', 'verifiedHeading']) {
      assert.notEqual(sourceValue(source, key), '', `${locale} ${key}`)
    }
    assert.equal(sourceValue(source, 'closestLead') === closestLead, false, `${locale} closestLead`)
    assert.equal(sourceValue(source, 'sponsored') === 'Sponsored, via Allagio', false, `${locale} sponsored`)
    const expected = {
      es: ['Ofertas listadas', 'Ejemplo de venta · solo conceptual'],
      fr: ['Offres listées', 'Exemple de vente · conceptuel'],
      hi: ['सूचीबद्ध ऑफ़र', 'बिक्री का उदाहरण · सैद्धांतिक'],
      zh: ['已列出的报价', '成交示例 · 仅示意'],
    }[locale]
    assert.equal(sourceValue(source, 'verifiedHeading'), expected[0], `${locale} verifiedHeading`)
    const ctaBlock = source.slice(source.indexOf('  cta: {'))
    const ctaEyebrow = sourceValue(ctaBlock, 'eyebrow')
    assert.equal(ctaEyebrow, expected[1], `${locale} cta eyebrow`)
    assert.equal(ctaEyebrow === 'See a full walkthrough', false, `${locale} cta eyebrow`)
    assert.equal(source.includes('Paste a full public http or https link.'), false, `${locale} 400 guidance`)
  }
})
