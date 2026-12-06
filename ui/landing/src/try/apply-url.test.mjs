import assert from 'node:assert/strict'
import test from 'node:test'
import { publicApplyUrl } from './apply-url.mjs'

test('referralCode drops the offer link', () => {
  assert.equal(publicApplyUrl('https://elevenlabs.io/?referralCode=abc'), '')
  assert.equal(publicApplyUrl('https://elevenlabs.io/?referralcode=abc'), '')
  assert.equal(publicApplyUrl('https://elevenlabs.io/?plan=pro'), 'https://elevenlabs.io/?plan=pro')
})
