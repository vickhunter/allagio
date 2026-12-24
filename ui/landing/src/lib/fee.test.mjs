import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import { euro, notebookSplit, splitSale } from './fee.mjs'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '../..')

test('the notebook split is 24, publisher 2.40, no Allagio fee, maker keeps 21.60', () => {
  assert.deepEqual(notebookSplit, splitSale(2400, 1000, 0))
  assert.equal(notebookSplit.publisherCents, 240)
  assert.equal(notebookSplit.feeCents, 0)
  assert.equal(notebookSplit.makerCents, 2160)
  assert.equal(notebookSplit.saleCents - notebookSplit.publisherCents - notebookSplit.feeCents, notebookSplit.makerCents)
  assert.equal(euro(notebookSplit.saleCents), '€24.00')
  assert.equal(euro(notebookSplit.publisherCents), '€2.40')
  assert.equal(euro(notebookSplit.feeCents), '€0.00')
  assert.equal(euro(notebookSplit.makerCents), '€21.60')
})

test('home, makers, and the how-it-works figure do not type the maker figure', () => {
  const files = [
    'src/content.ts',
    'src/home/App.tsx',
    'src/home/HowItWorks.tsx',
    'src/makers/App.tsx',
    'public/how-it-works/index.html',
  ]
  const banned = ['21.60', '21.36', '€2.40', '€0.24', '€0.00', '€24.00']
  for (const file of files) {
    const text = readFileSync(resolve(root, file), 'utf8')
    for (const needle of banned) {
      assert.equal(text.includes(needle), false, `${file} types ${needle}`)
    }
  }
  const content = readFileSync(resolve(root, 'src/content.ts'), 'utf8')
  const makers = readFileSync(resolve(root, 'src/makers/App.tsx'), 'utf8')
  const home = readFileSync(resolve(root, 'src/i18n/en.ts'), 'utf8')
  const figure = readFileSync(resolve(root, 'public/how-it-works/index.html'), 'utf8')
  assert.match(content, /from '@\/lib\/fee\.mjs'/)
  assert.match(makers, /example\.maker/)
  assert.match(makers, /example\.fee/)
  assert.match(home, /example\.maker/)
  assert.match(figure, /\/landing-v9\/fee\.mjs/)
  assert.match(figure, /notebookSplit/)
  assert.equal(figure.includes('price * (1 - OFFER.rate)'), false)
})

test('fee copy is free with 0% fee and does not name a 10% fee', () => {
  const content = readFileSync(resolve(root, 'src/content.ts'), 'utf8')
  const feeSources = [
    readFileSync(resolve(root, 'src/lib/fee.mjs'), 'utf8'),
    readFileSync(resolve(root, '../../affilio-wp/admin/build/landing-v9/fee.mjs'), 'utf8'),
  ]
  const feeLine = content.split('\n').find((line) => line.includes('Does Allagio take a fee'))
  const payLine = content.split('\n').find((line) => line.includes("k: 'pay'"))
  assert.ok(feeLine, 'missing fee FAQ')
  assert.ok(payLine, 'missing maker fee line')
  const rendered = [feeLine, payLine].map((line) => line
    .replaceAll('${example.price}', euro(notebookSplit.saleCents))
    .replaceAll('${example.commission}', `${notebookSplit.commissionBps / 100}%`)
    .replaceAll('${example.publisher}', euro(notebookSplit.publisherCents))
    .replaceAll('${example.fee}', euro(notebookSplit.feeCents))
    .replaceAll('${example.maker}', euro(notebookSplit.makerCents)))
  const bannedFee = /10%\s*fee|fee is 10%|10% of the publisher commission/i
  const bannedCopy = /\bads?\b|fully automatic/i
  for (const line of [feeLine, payLine]) {
    assert.equal(line.includes('10%'), false, line)
    assert.doesNotMatch(line, bannedCopy)
  }
  for (const line of rendered) {
    assert.match(line, /free with 0% fee/)
    assert.match(line, /0% fee/)
    assert.doesNotMatch(line, bannedFee)
    assert.doesNotMatch(line, bannedCopy)
  }
  assert.match(rendered[0], /free with 0% fee on every deal/)
  assert.equal(notebookSplit.feeOfCommissionBps, 0)
  assert.equal(euro(notebookSplit.feeCents), '€0.00')
  for (const source of feeSources) {
    assert.match(source, /0% fee/)
    assert.doesNotMatch(source, bannedFee)
    assert.doesNotMatch(source, bannedCopy)
    assert.equal(source.includes('splitSale(2400, 1000, 0)'), true)
  }
})
