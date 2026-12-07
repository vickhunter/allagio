import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import { run } from '../lib/main.mjs';
import { AGENT_BLOCK_MESSAGE, TRY_ORIGIN, TRY_USER_AGENT, formatTry, isLibraryAgentBlock, tryOrigin } from '../lib/try.mjs';

function ioWith(fetch) {
  const stdout = [];
  const stderr = [];
  const calls = [];
  return {
    io: {
      env: {},
      cwd: process.cwd(),
      stdout(chunk) { stdout.push(chunk); },
      stderr(chunk) { stderr.push(chunk); },
      sleep() { return Promise.resolve(); },
      readLine: async () => '',
      fetch: async (url, opts = {}) => {
        calls.push({ url, opts });
        return fetch(url, opts);
      },
    },
    stdout: () => stdout.join(''),
    stderr: () => stderr.join(''),
    calls,
  };
}

function jsonResponse(status, body, raw) {
  const text = raw !== undefined ? raw : JSON.stringify(body);
  return { status, text: async () => text };
}

test('try talks to allagio.dev and ignores the legacy API default', () => {
  assert.equal(tryOrigin({}), TRY_ORIGIN);
  assert.equal(tryOrigin({ OFFER_RAILS_URL: 'https://offer-rails.onrender.com' }), TRY_ORIGIN);
  assert.equal(tryOrigin({ ALLAGIO_URL: 'https://preview.example' }), 'https://preview.example');
});

test('a joined offer prints the card and says no money moves', () => {
  const formatted = formatTry({
    author: 'ada',
    text: 'A public post about notebooks.',
    offer: { name: 'Field Notes', blurb: 'A pocket notebook.', apply_url: 'https://apply.example/field' },
  });
  assert.equal(formatted.exitCode, 0);
  assert.match(formatted.text, /^test mode, no money moves\n/);
  assert.match(formatted.text, /Sponsored offer: Field Notes\n/);
  assert.match(formatted.text, /A pocket notebook\.\n/);
  assert.match(formatted.text, /https:\/\/apply\.example\/field\n$/);
});

test('an empty catalog is a clean no-offer, not an error', async () => {
  const harness = ioWith(async (url, opts) => {
    assert.equal(url, 'https://allagio.dev/api/preview');
    assert.equal(opts.headers['user-agent'], TRY_USER_AGENT);
    assert.equal(opts.headers.authorization, undefined);
    assert.equal(opts.headers['x-api-key'], undefined);
    assert.equal(JSON.parse(opts.body).url, 'https://x.com/jack/status/20');
    return jsonResponse(200, {
      author: 'jack',
      text: 'just setting up my twttr',
      demo: true,
      offer: null,
    });
  });
  const result = await run(['try', 'https://x.com/jack/status/20'], harness.io);
  assert.equal(result.exitCode, 0);
  const text = harness.stdout();
  assert.match(text, /^test mode, no money moves\n/);
  assert.match(text, /jack: just setting up my twttr\n/);
  assert.match(text, /No sponsored offer for this post\.\n$/);
  assert.equal(/error|failed|null/i.test(text), false);
  assert.equal(harness.stderr(), '');
});

test('a page with no text is not called a no-offer', () => {
  const formatted = formatTry({ author: 'ada', text: '   ', offer: null });
  assert.equal(formatted.exitCode, 1);
  assert.match(formatted.text, /That page returned no text\./);
  assert.equal(formatted.text.includes('No sponsored offer'), false);
});

test('blocked user-agent explained', async () => {
  const harness = ioWith(async () => jsonResponse(403, null, 'error code: 1010'));
  const result = await run(['try', 'https://x.com/jack/status/20'], harness.io);
  assert.equal(result.exitCode, 1);
  assert.equal(harness.stdout(), '');
  assert.match(harness.stderr(), /Cloudflare error 1010/);
  assert.match(harness.stderr(), /A library-default User-Agent is refused and never reaches Allagio/);
  assert.match(harness.stderr(), /Send a named User-Agent, such as AllagioCLI\/0\.1\.0 \(\+https:\/\/allagio\.dev\)/);
  const readme = readFileSync(new URL('../README.md', import.meta.url), 'utf8');
  const reference = readFileSync(new URL('../../affilio-wp/admin/build/landing-v9/reference.md', import.meta.url), 'utf8');
  for (const doc of [readme, reference]) {
    assert.match(doc, /Cloudflare error 1010/);
    assert.match(doc, /library-default User-Agent/);
    assert.match(doc, /named User-Agent/);
  }
});

test('HTTP 403 tells the user to send a named User-Agent', async () => {
  const harness = ioWith(async () => jsonResponse(403, null, 'error code: 1010'));
  const result = await run(['try', 'https://x.com/jack/status/20'], harness.io);
  assert.equal(result.exitCode, 1);
  assert.equal(harness.stderr(), `${AGENT_BLOCK_MESSAGE}\n`);
  assert.match(harness.stderr(), /Send a named User-Agent, such as AllagioCLI\/0\.1\.0 \(\+https:\/\/allagio\.dev\)\./);
  assert.equal(harness.stdout(), '');
  assert.equal(isLibraryAgentBlock(403, ''), true);
  assert.equal(isLibraryAgentBlock(200, 'Cloudflare error 1010'), true);
  assert.equal(isLibraryAgentBlock(422, 'that page could not be read'), false);
});

test('a missing URL prints usage', async () => {
  const harness = ioWith(async () => {
    throw new Error('fetch should not run');
  });
  const result = await run(['try'], harness.io);
  assert.equal(result.exitCode, 1);
  assert.match(harness.stderr(), /usage: allagio try <x-post-url>/);
});
