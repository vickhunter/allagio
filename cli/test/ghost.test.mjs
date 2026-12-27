import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { run } from '../lib/main.mjs';

const ID = '11111111-2222-4333-8444-555555555555';
const COPY = 'I keep notes in "Paper & Pen".';
const paragraph = { type: 'paragraph', version: 1, children: [] };
const paywall = { type: 'paywall', version: 1 };

function setup({ status = 'published', children = [paragraph], post = {}, commitStatus = 200, saveStatus = 200, env = {} } = {}) {
  const config = path.join(fs.mkdtempSync(path.join(os.tmpdir(), 'allagio-ghost-')), 'config.json');
  fs.writeFileSync(config, JSON.stringify({ access_token: 'site-key', key_header: 'X-API-Key' }));
  const surface = 'https://blog.example/my-post/';
  const stored = {
    id: 'p1', title: 'My post', status, updated_at: 'v1',
    url: status === 'published' ? surface : 'https://blog.example/p/preview/',
    lexical: JSON.stringify({ root: { type: 'root', version: 1, children } }),
    ...post,
  };
  const placement = {
    copy: COPY, disclosure: 'Affiliate link.', surface_url: surface, fallback_url: 'https://paper.example/buy',
    receipt: { tracked_link: `/v1/go/${ID}`, publication_status: 'awaiting_evidence' },
  };
  const calls = [];
  const printed = [];
  const answer = (code, body) => ({ status: code, text: async () => JSON.stringify(body) });
  const io = {
    env: {
      ALLAGIO_URL: 'https://allagio.example', OFFER_RAILS_CONFIG: config,
      GHOST_API_URL: 'https://blog.example', GHOST_ADMIN_API_KEY: 'abc123:00ff', ...env,
    },
    cwd: path.dirname(config),
    stdout: (text) => printed.push(text),
    stderr: (text) => printed.push(text),
    async fetch(url, options) {
      const { host, pathname } = new URL(url);
      const body = options.body && JSON.parse(options.body);
      calls.push({ host, method: options.method, pathname, body, headers: options.headers });
      if (host === 'blog.example') {
        if (options.method === 'GET') return answer(200, { posts: [stored] });
        if (saveStatus === 200) Object.assign(stored, body.posts[0], { updated_at: 'v2' });
        return answer(saveStatus, { posts: [stored] });
      }
      if (pathname.endsWith('/commit')) {
        return answer(commitStatus, commitStatus === 200 ? { placement } : { error: 'placement not approved' });
      }
      if (pathname.endsWith('/receipt')) placement.receipt.publication_status = 'publisher_reported';
      if (pathname.endsWith('/removed')) placement.removed_at = '2026-12-27T00:00:00Z';
      return answer(200, { surface_url: surface });
    },
  };
  return {
    calls,
    children: () => JSON.parse(stored.lexical).root.children,
    saves: () => calls.filter(({ method }) => method === 'PUT'),
    receipts: () => calls.filter(({ pathname }) => pathname.endsWith('/receipt')),
    output: () => printed.join(''),
    ghost: (action) => run(['ghost', action, ID], io),
  };
}

test('adds the approved mention once, before the paywall, and reports it', async () => {
  const blog = setup({ children: [paragraph, paywall, paragraph] });
  assert.equal((await blog.ghost('add')).exitCode, 0);
  assert.equal((await blog.ghost('add')).exitCode, 0);
  assert.deepEqual(blog.children().map(({ type }) => type), ['paragraph', 'html', 'paywall', 'paragraph']);
  const { html } = blog.children()[1];
  assert.match(html, /<small>Affiliate link\.<\/small>/);
  assert.match(html, /I keep notes in &quot;Paper &amp; Pen&quot;\./);
  assert.match(html, new RegExp(`href="https://allagio\\.example/v1/go/${ID}" rel="sponsored nofollow">paper\\.example<`));
  assert.equal(blog.saves().length, 1);
  assert.equal(blog.saves()[0].body.posts[0].updated_at, 'v1');
  assert.equal(blog.receipts().length, 1);
  assert.equal(blog.receipts()[0].body.published_text, `Affiliate link.\n${COPY}\nhttps://allagio.example/v1/go/${ID}`);
});

test('leaves a draft unpublished and does not report it', async () => {
  const blog = setup({ status: 'draft' });
  assert.equal((await blog.ghost('add')).exitCode, 0);
  assert.deepEqual(Object.keys(blog.saves()[0].body.posts[0]).sort(), ['lexical', 'updated_at']);
  assert.equal(blog.receipts().length, 0);
  assert.match(blog.output(), /Publish it in Ghost/);
});

test('removing the mention restores the post for good', async () => {
  const blog = setup({ children: [paragraph, paywall] });
  await blog.ghost('add');
  assert.equal((await blog.ghost('remove')).exitCode, 0);
  assert.deepEqual(blog.children(), [paragraph, paywall]);
  assert.ok(blog.calls.some(({ pathname }) => pathname === `/v1/placements/${ID}/removed`));
  assert.equal((await blog.ghost('add')).exitCode, 1);
  assert.deepEqual(blog.children(), [paragraph, paywall]);
});

test('nothing changes in Ghost without approval', async () => {
  const blog = setup({ commitStatus: 403 });
  assert.equal((await blog.ghost('add')).exitCode, 1);
  assert.ok(blog.calls.every(({ host }) => host === 'allagio.example'));
});

for (const [name, options, message] of [
  ['a post edited at the same time', { saveStatus: 409 }, /Nothing was changed/],
  ['a post that was only emailed', { status: 'sent' }, /only sent by email/],
  ['a post at another address', { post: { url: 'https://blog.example/other/' } }, /no post at/],
  ['a post in the old format', { post: { lexical: null } }, /old format/],
]) {
  test(`refuses ${name}`, async () => {
    const blog = setup(options);
    assert.equal((await blog.ghost('add')).exitCode, 1);
    assert.match(blog.output(), message);
    assert.equal(blog.receipts().length, 0);
  });
}

test('keeps the Ghost key away from Allagio and out of the output', async () => {
  const blog = setup();
  await blog.ghost('add');
  const toAllagio = JSON.stringify(blog.calls.filter(({ host }) => host === 'allagio.example'));
  assert.doesNotMatch(toAllagio + blog.output(), /abc123|00ff/);
  const { authorization } = blog.saves()[0].headers;
  const claims = JSON.parse(Buffer.from(authorization.split('.')[1], 'base64url'));
  assert.equal(claims.aud, '/admin/');
  assert.equal(claims.exp - claims.iat, 300);
});

test('asks for the Ghost settings before it calls anything', async () => {
  const blog = setup({ env: { GHOST_ADMIN_API_KEY: '' } });
  assert.equal((await blog.ghost('add')).exitCode, 1);
  assert.match(blog.output(), /Settings, Integrations/);
  assert.equal(blog.calls.length, 0);
});
