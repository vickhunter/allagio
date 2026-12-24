import assert from 'node:assert/strict'
import test from 'node:test'

import { launchRefFrom } from './launch-ref.mjs'

test('a page ref is carried only when it matches the allowlist', () => {
  assert.equal(launchRefFrom('?ref=padova'), 'padova')
  assert.equal(launchRefFrom('ref=HN'), 'hn')
  assert.equal(launchRefFrom('?ref=test'), 'test')
  assert.equal(launchRefFrom('?ref=Not_A_Ref'), '')
  assert.equal(launchRefFrom('?ref=' + 'a'.repeat(33)), '')
  assert.equal(launchRefFrom(''), '')
})
