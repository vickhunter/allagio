import { apiBase } from './api.mjs';

export const TRY_ORIGIN = 'https://allagio.dev';
export const TRY_USER_AGENT = 'AllagioCLI/0.1.0 (+https://allagio.dev)';
export const TRY_TIMEOUT_MS = 50000;

export const AGENT_BLOCK_MESSAGE = [
  'Allagio blocked this request (HTTP 403 or Cloudflare error 1010).',
  'A library-default User-Agent is refused and never reaches Allagio.',
  'Send a named User-Agent, such as AllagioCLI/0.1.0 (+https://allagio.dev).',
].join('\n');

export function tryOrigin(env = {}) {
  const raw = String(env.ALLAGIO_URL || '').trim();
  if (!raw) return TRY_ORIGIN;
  return apiBase({ ALLAGIO_URL: raw });
}

export function isLibraryAgentBlock(status, text) {
  const body = String(text || '');
  return status === 403 || /(?:error code:\s*1010|\b1010\b)/i.test(body);
}

function oneLine(value, limit = 160) {
  const text = String(value || '').replace(/\s+/g, ' ').trim();
  if (text.length <= limit) return text;
  return `${text.slice(0, limit - 1)}…`;
}

export function formatTry(body) {
  const lines = ['test mode, no money moves'];
  const text = oneLine(body && body.text);
  const author = oneLine(body && body.author, 80);
  if (author && text) lines.push(`${author}: ${text}`);
  else if (text) lines.push(text);
  const offer = body && body.offer;
  if (offer && offer.name) {
    lines.push(`Sponsored offer: ${oneLine(offer.name, 120)}`);
    if (offer.blurb) lines.push(oneLine(offer.blurb));
    if (typeof offer.apply_url === 'string' && offer.apply_url.startsWith('https://')) {
      lines.push(offer.apply_url);
    }
    return { exitCode: 0, text: `${lines.join('\n')}\n` };
  }
  if (!text) {
    lines.push('That page returned no text.');
    return { exitCode: 1, text: `${lines.join('\n')}\n` };
  }
  lines.push('No sponsored offer for this post.');
  return { exitCode: 0, text: `${lines.join('\n')}\n` };
}

export async function tryCommand(rawURL, io) {
  const target = String(rawURL || '').trim();
  let parsed;
  try {
    parsed = new URL(target);
  } catch {
    parsed = null;
  }
  if (!parsed || (parsed.protocol !== 'https:' && parsed.protocol !== 'http:')) {
    io.stderr('usage: allagio try <x-post-url>\n');
    return { exitCode: 1 };
  }
  const origin = tryOrigin(io.env);
  const timeout = typeof AbortSignal !== 'undefined' && typeof AbortSignal.timeout === 'function'
    ? AbortSignal.timeout(TRY_TIMEOUT_MS)
    : undefined;
  let res;
  try {
    res = await io.fetch(`${origin}/api/preview`, {
      method: 'POST',
      headers: {
        accept: 'application/json',
        'content-type': 'application/json',
        'user-agent': TRY_USER_AGENT,
      },
      body: JSON.stringify({ url: parsed.toString() }),
      signal: timeout,
    });
  } catch (err) {
    const name = err && err.name;
    if (name === 'TimeoutError' || name === 'AbortError') {
      io.stderr('The preview did not finish within 50 seconds.\n');
      return { exitCode: 1 };
    }
    io.stderr(`The preview could not be reached.\n`);
    return { exitCode: 1 };
  }
  const text = await res.text();
  if (isLibraryAgentBlock(res.status, text)) {
    io.stderr(`${AGENT_BLOCK_MESSAGE}\n`);
    return { exitCode: 1 };
  }
  let json = null;
  if (text) {
    try {
      json = JSON.parse(text);
    } catch {
      json = null;
    }
  }
  if (res.status !== 200 || !json) {
    const message = json && (json.error || json.message);
    io.stderr(`${message || 'That page could not be read.'}\n`);
    return { exitCode: 1 };
  }
  const formatted = formatTry(json);
  io.stdout(formatted.text);
  return { exitCode: formatted.exitCode };
}
