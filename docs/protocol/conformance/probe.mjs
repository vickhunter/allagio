import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import {
  check, check04, checkMessage, digest, generateEd25519, publicJwk, signEnvelope,
} from '../sdk/src/index.mjs';
import {
  AUTO, BROWSER, DESTINATION, OrpClient, SENTINEL, acceptOffer, affiliateTerms, codeOf,
  directDeal, humanClicks, inbox, latest, listStanding, party, place, terms,
} from './test/helpers.mjs';

const here = dirname(fileURLToPath(import.meta.url));

// The phrase is the result for a check this command does not run.
// A public host never receives a join or a message. A loopback host receives
// the checks that are ordinary HTTP. Checks that need the reference host's
// in-process clock, empty page catalog, or provider test header stay on this
// result: those hooks are not part of the wire.
export const SKIP = 'skipped (needs auth/test host)';

const LEVELS = ['L0', 'L1', 'L2', 'L3'];

export const CATALOG = [
  { id: 'L0-SCHEMA', level: 'L0', kind: 'write', fn: l0Schema },
  { id: 'L0-HASH', level: 'L0', kind: 'write', fn: l0Hash },
  { id: 'L0-IDEMPOTENT', level: 'L0', kind: 'write', fn: l0Idempotent },
  { id: 'L0-REPLAY', level: 'L0', kind: 'write', fn: l0Replay },
  { id: 'L0-STALE', level: 'L0', kind: 'write', fn: l0Stale },
  { id: 'C1-UNIVERSAL-LINK-NO-ADAPTER', level: 'L1', kind: 'write', fn: c1Link },
  { id: 'C2-NO-EMAIL-NO-SIGNUP', level: 'L1', kind: 'write', fn: c2Signup },
  { id: 'L1-PLAIN-AFTER-REVOKE', level: 'L1', kind: 'write', fn: l1Plain },
  { id: 'L1-NO-PII', level: 'L1', kind: 'write', fn: l1NoPii },
  { id: 'L1-TEST-CLICKS', level: 'L1', kind: 'write', fn: l1TestClicks },
  { id: 'L1-POLICIES', level: 'L1', kind: 'read', fn: l1Policies },
  { id: 'L2-STEP-MODES', level: 'L2', kind: 'write', fn: l2Steps },
  { id: 'L2-CONSENT-HOST-ONLY', level: 'L2', kind: 'write', fn: l2Consent },
  { id: 'L2-NO-SELF-RECEIPT', level: 'L2', kind: 'write', fn: l2NoSelfReceipt },
  { id: 'L2-ATTESTATION-NO-REP', level: 'L2', kind: 'write', fn: l2Attestation },
  { id: 'L2-CLAIMS-UNCHECKED', level: 'L2', kind: 'hook', why: 'needs a host started with an empty page catalog' },
  { id: 'L2-RECHECK', level: 'L2', kind: 'hook', why: 'needs the reference host business clock' },
  { id: 'L3-KINDS', level: 'L3', kind: 'write', fn: l3Kinds },
  { id: 'L3-NEGOTIATE', level: 'L3', kind: 'write', fn: l3Negotiate },
  { id: 'L3-SPACE', level: 'L3', kind: 'write', fn: l3Space },
  { id: 'L3-DISPUTE', level: 'L3', kind: 'write', fn: l3Dispute },
  { id: 'L3-REPUTATION', level: 'L3', kind: 'write', fn: l3Reputation },
  { id: 'L3-PAYOUT', level: 'L3', kind: 'hook', why: 'needs the reference host provider header and business clock' },
];

export function isLoopback(origin) {
  let url;
  try {
    url = new URL(origin);
  } catch {
    return false;
  }
  if (url.protocol !== 'http:' && url.protocol !== 'https:') return false;
  const host = url.hostname.replace(/^\[|\]$/g, '').toLowerCase();
  return host === 'localhost' || host === '127.0.0.1' || host === '::1';
}

export function levelReached(checks) {
  let level = 'none';
  for (const name of LEVELS) {
    const rows = checks.filter((row) => row.level === name);
    if (rows.length > 0 && rows.every((row) => row.result === 'pass')) level = name;
    else break;
  }
  return level;
}

export function exitCode(level, requested) {
  if (!requested) return 0;
  const rank = { none: -1, L0: 0, L1: 1, L2: 2, L3: 3 };
  if (rank[requested] === undefined) return 2;
  return rank[level] >= rank[requested] ? 0 : 1;
}

export function formatTable(report) {
  const lines = [`${'check'.padEnd(32)} ${'level'.padEnd(5)} ${'result'}`];
  for (const row of report.checks) {
    const result = row.detail ? `${row.result} — ${row.detail}` : row.result;
    lines.push(`${row.id.padEnd(32)} ${row.level.padEnd(5)} ${result}`);
  }
  lines.push(`${'level reached'.padEnd(32)} ${''.padEnd(5)} ${report.level}`);
  return lines.join('\n');
}

async function getDiscovery(origin) {
  const res = await fetch(`${origin}/.well-known/orp.json`, {
    headers: { accept: 'application/json', 'user-agent': 'orp-conformance' },
    redirect: 'follow',
    signal: AbortSignal.timeout(20000),
  });
  const text = await res.text();
  let message = null;
  try {
    message = text ? JSON.parse(text) : null;
  } catch {
    message = null;
  }
  return { status: res.status, message, headers: res.headers, text };
}

export async function run(origin, options = {}) {
  const base = String(origin || '').replace(/\/$/, '');
  // allowWrites true is ignored for a public host. The command never joins or posts there.
  const allowWrites = isLoopback(base) && options.allowWrites !== false;
  let discovery;
  try {
    discovery = await getDiscovery(base);
  } catch (error) {
    discovery = { error };
  }
  const ctx = { origin: base, discovery };
  const checks = [];
  for (const spec of CATALOG) {
    if (spec.kind === 'hook' || (spec.kind === 'write' && !allowWrites)) {
      const detail = spec.kind === 'hook' ? spec.why : 'this check sends messages';
      checks.push({ id: spec.id, level: spec.level, result: SKIP, detail });
      continue;
    }
    try {
      await spec.fn(ctx);
      checks.push({ id: spec.id, level: spec.level, result: 'pass' });
    } catch (error) {
      checks.push({
        id: spec.id,
        level: spec.level,
        result: 'fail',
        detail: (error instanceof Error ? error.message : String(error)).split('\n')[0],
      });
    }
  }
  return {
    origin: base,
    allowWrites,
    level: levelReached(checks),
    checks,
  };
}

function asHost(ctx) {
  return { origin: ctx.origin };
}

function remember(bag, res) {
  if (res?.message && typeof res.message === 'object') bag.push(res.message);
}

async function l0Schema(ctx) {
  const host = asHost(ctx);
  const seen = [];
  const maker = await party(host, AUTO);
  const other = await party(host, AUTO);

  const missing = await maker.send({ orp: '0.3', type: 'hello', id: 'm_missing_ts', from: maker.party, body: { versions: ['0.3'] } });
  remember(seen, missing);
  assert.equal(missing.status, 400);
  assert.equal(codeOf(missing), 'invalid_message');

  const hello = maker.msg({ type: 'hello', body: { versions: ['0.3'] } });
  hello.orp = '9.9';
  const version = await maker.send(hello);
  remember(seen, version);
  assert.equal(version.status, 400);
  assert.equal(codeOf(version), 'unsupported_version');
  assert.deepEqual(version.message.body.supported, ['0.4', '0.3']);

  const ok04 = await maker.send(maker.msg({ orp: '0.4', type: 'hello', body: { versions: ['0.4'] } }));
  remember(seen, ok04);
  assert.equal(ok04.status, 200);
  assert.equal(ok04.message.orp, '0.4');
  assert.deepEqual(ok04.message.body.versions, ['0.4']);

  const critical = await maker.send(maker.msg({
    type: 'hello',
    critical: ['com.example.extra'],
    body: { versions: ['0.3'] },
  }));
  remember(seen, critical);
  assert.equal(critical.status, 400);
  assert.equal(codeOf(critical), 'unsupported_extension');

  const foreign = await maker.send(maker.msg({ type: 'hello', from: other.party, body: { versions: ['0.3'] } }));
  remember(seen, foreign);
  assert.equal(foreign.status, 403);
  assert.equal(codeOf(foreign), 'forbidden');

  const hostOnly = await maker.send(maker.msg({ type: 'results', re: 'm_re_0001', body: { items: [] } }));
  remember(seen, hostOnly);
  assert.equal(hostOnly.status, 403);
  assert.equal(codeOf(hostOnly), 'forbidden');

  const dirty = await maker.send(maker.msg({
    type: 'offer',
    body: { terms: affiliateTerms({ title: 'Notes\u200Bapp' }) },
  }));
  remember(seen, dirty);
  assert.equal(dirty.status, 400);
  assert.equal(codeOf(dirty), 'invalid_message');
  assert.match(dirty.message.body.field, /title/);

  const markup = await maker.send(maker.msg({
    type: 'offer',
    body: { terms: affiliateTerms({ title: 'Notes <b>app</b>' }) },
  }));
  remember(seen, markup);
  assert.equal(markup.status, 400);
  assert.equal(codeOf(markup), 'invalid_message');

  const secret = generateEd25519('party-key');
  const keyed = await OrpClient.join(host.origin, { key: publicJwk(secret) });
  assert.equal(keyed.token !== undefined, true, 'keyed join');
  const unsigned = await keyed.send(keyed.msg({ type: 'offer', body: { terms: affiliateTerms() } }));
  remember(seen, unsigned);
  assert.equal(unsigned.status, 401);
  assert.equal(codeOf(unsigned), 'unauthorized');
  const forged = keyed.msg({ type: 'offer', body: { terms: affiliateTerms() }, sig: 'aaaa..bbbb' });
  const badSig = await keyed.send(forged);
  remember(seen, badSig);
  assert.equal(badSig.status, 401);
  assert.equal(codeOf(badSig), 'bad_signature');
  const signedHello = signEnvelope(keyed.msg({ type: 'hello', body: { versions: ['0.3'] } }), secret);
  const okHello = await keyed.send(signedHello);
  remember(seen, okHello);
  assert.equal(okHello.status, 200);
  assert.equal(okHello.message.type, 'hello');

  for (const message of seen) {
    if (message.type === 'error' || message.body?.code) {
      const verdict = checkMessage(message);
      assert.equal(verdict.ok, true, `${message.orp} ${message.type} invalid at ${verdict.field}`);
    }
  }
  for (const message of await inbox(maker)) {
    const verdict = checkMessage(message);
    assert.equal(verdict.ok, true, `${message.orp} ${message.type} invalid at ${verdict.field}`);
  }
}

async function l0Hash(ctx) {
  const host = asHost(ctx);
  const maker = await party(host, AUTO);
  const pub = await party(host, AUTO);
  const offerTerms = affiliateTerms();
  const mismatch = await maker.send(maker.msg({
    type: 'offer',
    body: { terms: offerTerms, terms_hash: `sha256-${'b'.repeat(43)}` },
  }));
  assert.equal(mismatch.status, 409);
  assert.equal(codeOf(mismatch), 'terms_mismatch');

  const listed = await maker.send(maker.msg({
    type: 'offer',
    body: { terms: offerTerms, terms_hash: digest(offerTerms) },
  }));
  assert.equal(listed.status, 200);
  assert.equal(listed.message.body.terms_hash, digest(offerTerms));

  const offered = await maker.send(maker.msg({
    type: 'offer',
    to: pub.party,
    body: { terms: offerTerms },
  }));
  assert.equal(offered.status, 200);
  const dealId = offered.message.deal;
  const broken = await maker.send(maker.msg({
    type: 'counter',
    deal: dealId,
    prev: `sha256-${'a'.repeat(43)}`,
    body: { terms: affiliateTerms({ title: 'Notes counter one' }) },
  }));
  assert.equal(broken.status, 409);
  assert.equal(codeOf(broken), 'chain_broken');

  const first = maker.msg({
    type: 'counter',
    deal: dealId,
    body: { terms: affiliateTerms({ title: 'Notes counter two' }) },
  });
  const opened = await maker.send(first);
  assert.equal(opened.status, 200, opened.text);
  assert.equal(opened.message.body.round, 2);

  const linked = maker.msg({
    type: 'counter',
    deal: dealId,
    prev: digest(first),
    body: { terms: affiliateTerms({ title: 'Notes counter three' }) },
  });
  const good = await maker.send(linked);
  assert.equal(good.status, 200, good.text);
  assert.equal(good.message.body.round, 3);

  const omitted = await maker.send(maker.msg({
    type: 'counter',
    deal: dealId,
    body: { terms: affiliateTerms({ title: 'Notes counter four' }) },
  }));
  assert.equal(omitted.status, 409);
  assert.equal(codeOf(omitted), 'chain_broken');
  assert.equal(omitted.message.body.round === undefined || omitted.message.body.round !== 4, true);
}

async function l0Idempotent(ctx) {
  const maker = await party(asHost(ctx), AUTO);
  const message = maker.msg({ type: 'offer', body: { terms: affiliateTerms() } });
  const first = await maker.send(message);
  assert.equal(first.status, 200, first.text);
  const second = await maker.send(message);
  assert.equal(second.status, 200, second.text);
  assert.deepEqual(second.message, first.message);
}

async function l0Replay(ctx) {
  const maker = await party(asHost(ctx), AUTO);
  const message = maker.msg({ type: 'offer', body: { terms: affiliateTerms() } });
  const first = await maker.send(message);
  assert.equal(first.status, 200);
  const replay = await maker.send({
    ...message,
    body: { terms: affiliateTerms({ title: 'A different notes offer' }) },
  });
  assert.equal(replay.status, 409);
  assert.equal(codeOf(replay), 'replay');
}

async function l0Stale(ctx) {
  const maker = await party(asHost(ctx), AUTO);
  const stalePast = maker.msg({ type: 'hello', body: { versions: ['0.3'] } });
  stalePast.ts = new Date(Date.now() - 16 * 60 * 1000).toISOString();
  const past = await maker.send(stalePast);
  assert.equal(past.status, 400);
  assert.equal(codeOf(past), 'stale');

  const fresh = await maker.send({ ...stalePast, ts: new Date().toISOString(), id: maker.msg().id });
  assert.equal(fresh.status, 200, fresh.text);
  assert.equal(fresh.message.type, 'hello');

  const staleFuture = maker.msg({ type: 'hello', body: { versions: ['0.3'] } });
  staleFuture.ts = new Date(Date.now() + 16 * 60 * 1000).toISOString();
  const future = await maker.send(staleFuture);
  assert.equal(future.status, 400);
  assert.equal(codeOf(future), 'stale');

  const recent = maker.msg({ type: 'hello', body: { versions: ['0.3'] } });
  recent.ts = new Date(Date.now() - 60 * 1000).toISOString();
  const ok = await maker.send(recent);
  assert.equal(ok.status, 200);
  const messages = await inbox(maker);
  assert.ok(messages.some((message) => message.type === 'hello' && message.re === recent.id));
}

async function c1Link(ctx) {
  const host = asHost(ctx);
  const maker = await party(host, AUTO);
  const pub = await party(host, AUTO);
  const listed = await listStanding(maker);
  const accepted = await acceptOffer(pub, listed.body);
  assert.equal(accepted.status, 200, accepted.text);
  assert.equal(accepted.message.body.state, 'active');
  const link = accepted.message.body.tracking[0].link;
  assert.match(link, /\/go\//);

  const contexts = [
    {},
    { referer: 'https://x.com/acme/status/1' },
    { referer: 'https://blog.example/notes' },
  ];
  const vias = [];
  for (const headers of contexts) {
    const click = await OrpClient.click(link, { headers: { 'user-agent': BROWSER, ...headers } });
    assert.equal(click.status, 302);
    assert.equal(click.headers.get('cache-control'), 'no-store');
    assert.equal(click.headers.get('referrer-policy'), 'no-referrer');
    assert.equal(click.headers.get('x-robots-tag'), 'noindex');
    assert.equal(click.headers.get('set-cookie'), null);
    const location = new URL(click.location);
    assert.equal(location.origin + location.pathname, 'https://notes.example/pricing');
    assert.equal(location.searchParams.get('plan'), 'pro');
    const via = location.searchParams.get('via');
    assert.ok(via && via.length >= 8);
    assert.equal(location.searchParams.get('ref'), via);
    vias.push(via);
    if (vias.length === 1) {
      const early = await inbox(pub);
      const receipt = early.find((message) => message.type === 'receipt');
      assert.equal(receipt.body.method, 'link');
      assert.equal(receipt.body.result, 'verified');
      assert.equal(early.some((message) => message.type === 'execute'), false);
    }
  }
  assert.equal(new Set(vias).size, 3);
  const outcome = latest(await inbox(pub), 'outcome');
  assert.equal(humanClicks(outcome), 3);
  assert.equal((await inbox(maker)).some((message) => message.type === 'execute'), false);
  assert.equal(accepted.message.body.tracking[0].destination, DESTINATION);
}

async function c2Signup(ctx) {
  const host = asHost(ctx);
  const maker = await party(host, {
    steps: { list: 'auto', revoke: 'auto' },
    budget: { max_rate_bps: 5000 },
  });
  await listStanding(maker, affiliateTerms({ title: 'Acme Notes for a weekly letter' }));
  const text = `Weekly notes draft ${SENTINEL}`;
  const suggested = await OrpClient.suggest(host.origin, { text, join: {} });
  assert.equal(suggested.status, 200, suggested.text);
  assert.ok(suggested.message.items.length >= 1);
  for (const item of suggested.message.items) {
    assert.ok(item.pitch);
    assert.equal(item.pitch.includes(SENTINEL), false);
    assert.equal(item.pitch.includes(text), false);
  }
  assert.ok(suggested.message.joined.token.length >= 20);
  const taker = new OrpClient({
    origin: host.origin,
    token: suggested.message.joined.token,
    party: suggested.message.joined.party,
    claim: suggested.message.joined.claim,
  });
  const accepted = await acceptOffer(taker, suggested.message.items[0].offer);
  assert.equal(accepted.status, 200, accepted.text);
  assert.equal(accepted.message.body.state, 'awaiting');
  assert.match(accepted.message.body.waiting.url, /\/approve\//);
  const blob = JSON.stringify({ suggested: suggested.message, accepted: accepted.message }).toLowerCase();
  assert.equal(blob.includes('email'), false);
  assert.equal(blob.includes('password'), false);
  assert.equal(blob.includes('signup'), false);

  const emailed = await OrpClient.join(host.origin, { email: 'person@example.com' });
  assert.equal(emailed.status, 400);
  assert.equal(codeOf(emailed), 'invalid_message');
  const suggestEmail = await OrpClient.suggest(host.origin, { text: 'notes', email: 'person@example.com' });
  assert.equal(suggestEmail.status, 400);
  assert.equal(codeOf(suggestEmail), 'invalid_message');
}

async function l1Plain(ctx) {
  const host = asHost(ctx);
  const maker = await party(host, AUTO);
  const pub = await party(host, AUTO);
  const accepted = await acceptOffer(pub, (await listStanding(maker)).body);
  const link = accepted.message.body.tracking[0].link;
  const first = await OrpClient.click(link, { headers: { 'user-agent': BROWSER } });
  assert.equal(first.status, 302);
  assert.ok(new URL(first.location).searchParams.get('via'));

  const revoked = await maker.send(maker.msg({
    type: 'revoke',
    deal: accepted.message.deal,
    body: { scope: 'deal', reason: 'owner_request' },
  }));
  assert.equal(revoked.status, 200, revoked.text);
  assert.equal(revoked.message.body.state, 'revoked');
  assert.equal(revoked.message.body.tracking[0].status, 'plain');

  const plain = await OrpClient.click(link, { headers: { 'user-agent': BROWSER, referer: 'https://x.com/post/1' } });
  assert.equal(plain.status, 302);
  const plainUrl = new URL(plain.location);
  assert.equal(plainUrl.searchParams.get('plan'), 'pro');
  assert.equal(plainUrl.searchParams.get('via'), null);
  const outcome = latest(await inbox(pub), 'outcome');
  assert.equal(humanClicks(outcome), 1);

  const unknown = await OrpClient.click(`${host.origin}/go/not-a-real-token`, { headers: { 'user-agent': BROWSER } });
  assert.equal(unknown.status, 302);
  assert.equal(unknown.location, `${host.origin}/`);
}

async function l1NoPii(ctx) {
  const host = asHost(ctx);
  const maker = await party(host, AUTO);
  const pub = await party(host, AUTO);
  const accepted = await acceptOffer(pub, (await listStanding(maker)).body);
  const click = await OrpClient.click(accepted.message.body.tracking[0].link, {
    headers: {
      'user-agent': BROWSER,
      referer: 'https://blog.example/hello?utm=secret',
    },
  });
  assert.equal(click.status, 302);
  const outcome = latest(await inbox(pub), 'outcome');
  const sources = outcome.body.rows[0].sources || [];
  assert.equal(sources.some((row) => row.source.includes('/')), false);
  assert.equal(sources.some((row) => row.source.includes('utm')), false);
  const dumped = JSON.stringify(await inbox(pub));
  assert.equal(dumped.includes('Chrome/120'), false);
  assert.equal(dumped.includes('utm=secret'), false);
  assert.equal(dumped.includes('@'), false);
  for (const name of ['outcome-with-ip.json', 'outcome-with-emails.json']) {
    const example = JSON.parse(readFileSync(join(here, '..', 'schema', 'examples', 'invalid', name), 'utf8'));
    assert.equal(check('message', example.instance).ok, false);
  }
}

async function l1TestClicks(ctx) {
  const host = asHost(ctx);
  const maker = await party(host, AUTO);
  const pub = await party(host, AUTO);
  const accepted = await acceptOffer(pub, (await listStanding(maker)).body);
  const link = accepted.message.body.tracking[0].link;
  const flagged = await OrpClient.click(`${link}?orp_test=1`, { headers: { 'user-agent': BROWSER } });
  assert.equal(flagged.status, 302);
  const outcome = latest(await inbox(pub), 'outcome');
  const clicks = outcome.body.rows[0].clicks;
  assert.equal(clicks.human, 0);
  assert.equal(clicks.test, 1);
  const messages = await inbox(pub);
  assert.equal(messages.some((message) => message.type === 'receipt'), false);
}

function need(ok, message) {
  if (!ok) throw new Error(message);
}

async function l1Policies(ctx) {
  const found = ctx.discovery;
  need(!found?.error, found?.error?.message || 'discovery fetch failed');
  need(found.status === 200, `discovery HTTP ${found.status}`);
  need(found.headers.get('access-control-allow-origin') === '*', 'discovery is missing Access-Control-Allow-Origin: *');
  const verdict = check04('discovery', found.message);
  need(verdict.ok, `discovery invalid at ${verdict.field || 'document'}`);
  need(typeof found.message.policies?.terms === 'string' && found.message.policies.terms.length > 0, 'policies.terms is missing');
  need(typeof found.message.policies?.privacy === 'string' && found.message.policies.privacy.length > 0, 'policies.privacy is missing');
}

function steps(mode) {
  return { ...AUTO, steps: { ...AUTO.steps, accept: mode } };
}

async function l2Steps(ctx) {
  const host = asHost(ctx);
  const maker = await party(host, AUTO);
  const listed = await listStanding(maker);

  const off = await party(host, steps('off'));
  const refused = await acceptOffer(off, listed.body);
  assert.equal(refused.status, 403);
  assert.equal(codeOf(refused), 'step_off');
  assert.equal(refused.message.body.step, 'accept');

  const asking = await party(host);
  const waiting = await acceptOffer(asking, listed.body);
  assert.equal(waiting.status, 200, waiting.text);
  assert.equal(waiting.message.body.state, 'awaiting');
  assert.match(waiting.message.body.waiting.url, /\/approve\//);
  assert.ok(waiting.message.body.waiting.reasons.includes('step_ask'));
  const offererCopy = (await inbox(maker)).find((message) => message.type === 'deal' && message.deal === waiting.message.deal);
  assert.equal(offererCopy.body.waiting.url, undefined);
  assert.equal(offererCopy.body.waiting.reasons, undefined);
  assert.equal(offererCopy.body.waiting.party, asking.party);

  const autoParty = await party(host, AUTO);
  const active = await acceptOffer(autoParty, listed.body);
  assert.equal(active.status, 200, active.text);
  assert.equal(active.message.body.state, 'active');
  assert.equal(active.message.body.tracking[0].status, 'live');
  assert.match(active.message.body.tracking[0].link, /\/go\//);

  const strict = await party(host, {
    ...AUTO,
    brand: { disclosure: { label: 'Partner mention', lang: 'en' } },
  });
  const branded = await acceptOffer(strict, listed.body);
  assert.equal(branded.status, 403);
  assert.equal(codeOf(branded), 'brand_rule');
}

async function l2Consent(ctx) {
  const host = asHost(ctx);
  const maker = await party(host);
  const agentWiden = await maker.setConstraints(AUTO, maker.token);
  assert.equal(agentWiden.status, 403);
  assert.equal(codeOf(agentWiden), 'forbidden');
  await maker.claim();
  const owned = await maker.setConstraints(AUTO);
  assert.equal(owned.status, 200, owned.text);
  const tightened = structuredClone(AUTO);
  tightened.steps.accept = 'ask';
  const agentTighten = await maker.setConstraints(tightened, maker.token);
  assert.equal(agentTighten.status, 200, agentTighten.text);
  const agentLoosen = await maker.setConstraints(AUTO, maker.token);
  assert.equal(agentLoosen.status, 403);
  const ownerPost = await OrpClient.post(host.origin, maker.ownerToken, maker.msg({ type: 'hello', body: { versions: ['0.3'] } }));
  assert.equal(ownerPost.status, 403);
  assert.equal(codeOf(ownerPost), 'forbidden');

  const paying = structuredClone(AUTO);
  paying.steps.negotiate = 'ask';
  await maker.setConstraints(paying);
  const pub = await party(host, AUTO);
  const offered = await maker.send(maker.msg({
    type: 'offer',
    to: pub.party,
    body: { terms: affiliateTerms() },
  }));
  assert.equal(offered.status, 200, offered.text);
  const forged = await pub.send(pub.msg({
    type: 'consent',
    deal: offered.message.deal,
    body: {
      consent: 'cns_party01',
      party: pub.party,
      decision: 'approved',
      step: 'accept',
      terms_hash: offered.message.body.terms_hash,
      assurance: 'passkey',
      at: new Date().toISOString(),
    },
  }));
  assert.equal(forged.status, 403);
  assert.equal(codeOf(forged), 'forbidden');
}

async function l2NoSelfReceipt(ctx) {
  const host = asHost(ctx);
  const maker = await party(host, AUTO);
  const pub = await party(host, AUTO);
  const offerTerms = terms('affiliate', [
    { ...place(), proof: ['link', 'attestation'] },
    {
      id: 'commission',
      by: 'offerer',
      action: 'pay',
      per: 'conversion',
      rate_bps: 3000,
      window: 'P30D',
      rail: 'stripe',
      proof: ['provider'],
    },
  ]);
  const { accepted } = await directDeal(maker, pub, offerTerms);
  assert.equal(accepted.message.body.state, 'active');
  const claim = await pub.send(pub.msg({
    type: 'execute',
    deal: accepted.message.deal,
    body: { obligation: 'place' },
  }));
  assert.equal(claim.status, 200, claim.text);
  assert.equal(claim.message.body.obligations.find((row) => row.id === 'place').state, 'claimed');
  assert.equal((await inbox(pub)).some((message) => message.type === 'receipt'), false);

  const at = new Date().toISOString();
  const selfLink = await pub.send(pub.msg({
    type: 'receipt',
    deal: accepted.message.deal,
    body: { obligation: 'place', result: 'verified', method: 'link', at },
  }));
  assert.equal(selfLink.status, 403);
  assert.equal(codeOf(selfLink), 'forbidden');
  const selfAttest = await pub.send(pub.msg({
    type: 'receipt',
    deal: accepted.message.deal,
    body: { obligation: 'place', result: 'verified', method: 'attestation', at },
  }));
  assert.equal(selfAttest.status, 403);
  assert.equal(codeOf(selfAttest), 'forbidden');
  const attested = await maker.send(maker.msg({
    type: 'receipt',
    deal: accepted.message.deal,
    body: { obligation: 'place', result: 'verified', method: 'attestation', at },
  }));
  assert.equal(attested.status, 200, attested.text);
  assert.equal(attested.message.body.obligations.find((row) => row.id === 'place').state, 'verified');
}

async function l2Attestation(ctx) {
  const host = asHost(ctx);
  const maker = await party(host, AUTO);
  const pub = await party(host, AUTO);
  await pub.claim();
  const offerTerms = terms('sponsored', [
    { ...place(), proof: ['attestation'] },
    {
      id: 'fee',
      by: 'offerer',
      action: 'pay',
      per: 'deal',
      amount: { amount_minor: 2000, currency: 'USD' },
      after: 'place',
      rail: 'manual',
      proof: ['provider'],
    },
  ]);
  const { accepted } = await directDeal(maker, pub, offerTerms);
  const at = new Date().toISOString();
  const attested = await maker.send(maker.msg({
    type: 'receipt',
    deal: accepted.message.deal,
    body: { obligation: 'place', result: 'verified', method: 'attestation', at },
  }));
  assert.equal(attested.status, 200, attested.text);
  const before = await pub.send(pub.msg({ type: 'reputation', body: { subject: pub.party } }));
  assert.equal(before.message.body.score, null);
  assert.equal(before.message.body.components.evidence_weight, 0);
  assert.equal((await inbox(pub)).some((message) => message.type === 'payout' && message.body?.state === 'payable'), false);

  const linked = await directDeal(maker, pub, affiliateTerms());
  assert.equal(linked.accepted.message.body.state, 'active');
  await OrpClient.click(linked.accepted.message.body.tracking[0].link, { headers: { 'user-agent': BROWSER } });
  const after = await pub.send(pub.msg({ type: 'reputation', body: { subject: pub.party } }));
  assert.equal(after.message.body.algorithm, 'orp-rep-1');
  assert.ok(after.message.body.components.evidence_weight > 0);
  assert.equal(JSON.stringify(after.message.body.components).includes(maker.party), false);
}

const KINDS = [
  { kind: 'affiliate', tracking: true, obligations: () => affiliateTerms().obligations },
  {
    kind: 'sponsored',
    tracking: true,
    obligations: () => [
      place(),
      { id: 'fee', by: 'offerer', action: 'pay', per: 'deal', amount: { amount_minor: 2000, currency: 'USD' }, rail: 'manual', proof: ['provider'] },
    ],
  },
  { kind: 'swap', tracking: true, obligations: () => [place()] },
  { kind: 'traffic_swap', tracking: true, obligations: () => [place({ clicks: 5 })] },
  {
    kind: 'link_exchange',
    tracking: false,
    obligations: () => [{
      id: 'link',
      by: 'acceptor',
      action: 'place',
      content: { direct: true, brief: 'Link the notes page.' },
      destination: 'https://notes.example/pricing?plan=pro',
      proof: ['proof_url'],
    }],
  },
  {
    kind: 'repost',
    tracking: false,
    obligations: () => [{ id: 'share', by: 'acceptor', action: 'repost', target: 'https://notes.example/post', proof: ['attestation'] }],
  },
  {
    kind: 'comment',
    tracking: false,
    obligations: () => [{
      id: 'note',
      by: 'acceptor',
      action: 'comment',
      target: 'https://notes.example/post',
      content: { brief: 'A public note.' },
      proof: ['attestation'],
    }],
  },
  { kind: 'cross_sell', tracking: true, obligations: () => [place()] },
  {
    kind: 'data',
    tracking: false,
    obligations: () => [{
      id: 'dataset',
      by: 'acceptor',
      action: 'share',
      data: { class: 'aggregate', fields: ['clicks'], k_min: 50, purpose: 'Compare reach.', retention: 'P30D' },
      proof: ['attestation'],
    }],
  },
  { kind: 'partnership', tracking: true, obligations: () => [place()] },
];

async function l3Kinds(ctx) {
  const host = asHost(ctx);
  const maker = await party(host, AUTO);
  const pub = await party(host, AUTO);
  for (const spec of KINDS) {
    const { accepted } = await directDeal(maker, pub, terms(spec.kind, spec.obligations()));
    assert.equal(accepted.status, 200, `${spec.kind} ${accepted.text}`);
    assert.equal(accepted.message.body.state, 'active', spec.kind);
    assert.equal(accepted.message.body.terms.kind, spec.kind);
    const tracking = accepted.message.body.tracking || [];
    assert.equal(tracking.length > 0, spec.tracking, spec.kind);
  }
}

async function l3Negotiate(ctx) {
  const host = asHost(ctx);
  const maker = await party(host, AUTO);
  const pub = await party(host, AUTO);
  const request = pub.msg({
    type: 'request',
    to: maker.party,
    body: { kinds: ['affiliate'], actions: ['pay'], note: 'Any notes offer this week?' },
  });
  const sent = await pub.send(request);
  assert.equal(sent.status, 202);
  assert.equal(sent.message, null);
  const received = (await inbox(maker)).find((message) => message.id === request.id);
  assert.equal(received.type, 'request');

  const offerTerms = affiliateTerms();
  const offered = await maker.send(maker.msg({
    type: 'offer',
    to: pub.party,
    body: { terms: offerTerms },
  }));
  assert.equal(offered.status, 200, offered.text);
  assert.equal(offered.message.body.state, 'proposed');
  assert.deepEqual(offered.message.body.bound.map((item) => item.party), [maker.party]);
  const dealId = offered.message.deal;
  const counteredTerms = affiliateTerms({ title: 'Notes offer round two' });
  const countered = await pub.send(pub.msg({
    type: 'counter',
    deal: dealId,
    body: { terms: counteredTerms },
  }));
  assert.equal(countered.status, 200, countered.text);
  assert.equal(countered.message.body.round, 2);
  assert.equal(countered.message.body.terms_hash, digest(counteredTerms));
  assert.notEqual(countered.message.body.terms_hash, offered.message.body.terms_hash);
  assert.deepEqual(countered.message.body.bound.map((item) => item.party), [pub.party]);
  const accepted = await maker.send(maker.msg({
    type: 'accept',
    deal: dealId,
    body: { terms_hash: countered.message.body.terms_hash },
  }));
  assert.equal(accepted.status, 200, accepted.text);
  assert.equal(accepted.message.body.state, 'active');
  assert.equal(accepted.message.body.bound.length, 2);
}

async function l3Space(ctx) {
  const host = asHost(ctx);
  const owner = await party(host, AUTO);
  const reader = await party(host, AUTO);
  const space = {
    id: 'sp_news_1',
    kind: 'newsletter.issue',
    platform: 'newsletter',
    title: 'Notes weekly',
    locator: 'https://notes.example/news',
  };
  const listed = await owner.send(owner.msg({ type: 'space', body: { action: 'put', space } }));
  assert.equal(listed.status, 200, listed.text);
  assert.equal(listed.message.body.status, 'listed');
  assert.equal(listed.message.body.space.locator, space.locator);
  const found = await reader.send(reader.msg({ type: 'discover', body: { want: 'spaces' } }));
  assert.equal(found.status, 200, found.text);
  assert.equal(found.message.body.items[0].space.locator, undefined);
  assert.equal(found.message.body.items[0].space.id, space.id);
  const withdrawn = await owner.send(owner.msg({ type: 'space', body: { action: 'withdraw', id: space.id } }));
  assert.equal(withdrawn.status, 200, withdrawn.text);
  assert.equal(withdrawn.message.body.status, 'withdrawn');
  const after = await reader.send(reader.msg({ type: 'discover', body: { want: 'spaces' } }));
  assert.equal(after.message.body.items.length, 0);

  const fresh = await party(host);
  const waiting = await fresh.send(fresh.msg({
    type: 'space',
    body: { action: 'put', space: { ...space, id: 'sp_news_2' } },
  }));
  assert.equal(waiting.status, 200, waiting.text);
  assert.equal(waiting.message.body.status, 'waiting');
  assert.match(waiting.message.body.waiting.url, /\/approve\//);
  const hidden = await reader.send(reader.msg({ type: 'discover', body: { want: 'spaces' } }));
  assert.equal(hidden.message.body.items.some((item) => item.space.id === 'sp_news_2'), false);
}

async function l3Dispute(ctx) {
  const host = asHost(ctx);
  const maker = await party(host, AUTO);
  const pub = await party(host, AUTO);
  const { accepted } = await directDeal(maker, pub, affiliateTerms());
  const opened = await pub.send(pub.msg({
    type: 'dispute',
    deal: accepted.message.deal,
    body: {
      action: 'open',
      obligation: 'place',
      claim: 'not_done',
      statement: 'The placement never went up.',
    },
  }));
  assert.equal(opened.status, 200, opened.text);
  assert.equal(opened.message.body.state, 'disputed');
  const snapshot = await pub.deal(accepted.message.deal);
  assert.equal(snapshot.status, 200, snapshot.text);
  assert.equal(snapshot.message.body.state, 'disputed');
}

async function l3Reputation(ctx) {
  const host = asHost(ctx);
  const pub = await party(host, AUTO);
  await pub.claim();
  async function oneDeal() {
    const maker = await party(host, AUTO);
    const { accepted } = await directDeal(maker, pub, affiliateTerms({ title: `Notes deal ${maker.party.slice(-6)}` }));
    const click = await OrpClient.click(accepted.message.body.tracking[0].link, { headers: { 'user-agent': BROWSER } });
    assert.equal(click.status, 302);
    return maker;
  }
  const first = await oneDeal();
  const early = await pub.send(pub.msg({ type: 'reputation', body: { subject: pub.party } }));
  assert.equal(early.message.body.score, null);
  assert.equal(early.message.body.algorithm, 'orp-rep-1');
  for (let i = 0; i < 19; i += 1) await oneDeal();
  const scored = await pub.send(pub.msg({ type: 'reputation', body: { subject: pub.party } }));
  assert.equal(typeof scored.message.body.score, 'number');
  assert.equal(scored.message.body.algorithm, 'orp-rep-1');
  assert.equal(typeof scored.message.body.components.counterparties, 'number');
  assert.equal(scored.message.body.components.counterparties, 20);
  const dumped = JSON.stringify(scored.message.body.components);
  assert.equal(dumped.includes('orp:'), false);
  assert.equal(dumped.includes(first.party), false);
}
