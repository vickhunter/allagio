import crypto from 'node:crypto';
import { apiBase, apiRequest } from './api.mjs';
import { authHeaders, loadConfig } from './config.mjs';

const PLACEMENT_ID = /^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i;
const ADMIN_KEY = /^([0-9a-f]+):((?:[0-9a-f]{2})+)$/i;

export async function ghostCommand(action, placementID, io) {
  if (!['add', 'remove'].includes(action) || !PLACEMENT_ID.test(placementID || '')) {
    io.stderr('Use: allagio ghost add <placement-id>, or allagio ghost remove <placement-id>\n');
    return { exitCode: 1 };
  }
  try {
    const ghost = ghostSite(io);
    const headers = authHeaders(loadConfig(io));
    const change = action === 'add' ? addPlacement : removePlacement;
    io.stdout(`${await change(ghost, placementID, headers, io)}\n`);
    return { exitCode: 0 };
  } catch (error) {
    io.stderr(`${error.message}\n`);
    return { exitCode: 1 };
  }
}

async function addPlacement(ghost, id, headers, io) {
  const { placement } = await allagio(io, 'POST', `/v1/placements/${id}/commit`, headers);
  if (placement.removed_at) throw new Error('This mention was removed. Prepare a new one in Allagio.');
  const block = {
    copy: placement.copy,
    disclosure: placement.disclosure,
    link: new URL(placement.receipt.tracked_link, apiBase(io.env)).href,
    label: new URL(placement.fallback_url).host,
  };
  const post = await ghost.findPost(placement.surface_url);
  if (post.status === 'sent') throw new Error('This post was only sent by email, so it cannot change any more.');

  const content = readContent(post);
  if (!content.root.children.some((node) => holdsPlacement(node, id))) {
    insertBlock(content, id, block);
    await ghost.savePost(post, content);
  }
  if (post.status !== 'published') {
    return 'Added to the draft. Publish it in Ghost, then run this command again so Allagio can check it.';
  }
  if (placement.receipt.publication_status !== 'publisher_reported') {
    await recordReceipt(io, headers, id, placement.surface_url, post.title, block);
  }
  return `The mention is live: ${placement.surface_url}`;
}

async function removePlacement(ghost, id, headers, io) {
  const { surface_url: surfaceURL } = await allagio(io, 'GET', `/v1/placements/${id}`, headers);
  const post = await ghost.findPost(surfaceURL);
  const content = readContent(post);
  const kept = content.root.children.filter((node) => !holdsPlacement(node, id));
  if (kept.length !== content.root.children.length) {
    content.root.children = kept;
    await ghost.savePost(post, content);
  }
  await allagio(io, 'POST', `/v1/placements/${id}/removed`, headers);
  return 'The mention is removed. The rest of the post is unchanged.';
}

async function recordReceipt(io, headers, id, surfaceURL, title, block) {
  await allagio(io, 'POST', `/v1/placements/${id}/receipt`, headers, {
    surface_url: surfaceURL,
    published_text: `${block.disclosure}\n${block.copy}\n${block.link}`,
    evidence: 'Added to the Ghost post by the Allagio CLI.',
    post_title: title,
  });
}

async function allagio(io, method, path, headers, body) {
  const { status, json } = await apiRequest(io, path, { method, headers, body });
  if (status < 300) return json;
  throw new Error(`Allagio refused (${status}): ${json.message || json.error || 'no reason given'}`);
}

function ghostSite(io) {
  const key = ADMIN_KEY.exec(String(io.env.GHOST_ADMIN_API_KEY || '').trim());
  if (!io.env.GHOST_API_URL || !key) {
    throw new Error('Set GHOST_API_URL and GHOST_ADMIN_API_KEY. Ghost shows both under Settings, Integrations, Add custom integration.');
  }
  const base = apiBase({ ALLAGIO_URL: io.env.GHOST_API_URL });
  const request = async (method, path, body) => {
    const response = await io.fetch(`${base}/ghost/api/admin/${path}`, {
      method,
      redirect: 'error',
      headers: {
        authorization: `Ghost ${adminToken(key[1], key[2])}`,
        'accept-version': 'v5.0',
        ...(body ? { 'content-type': 'application/json' } : {}),
      },
      body: body && JSON.stringify(body),
    });
    if (response.status === 409) throw new Error('Someone edited the post at the same time. Nothing was changed. Run the command again.');
    if (response.status >= 300) throw new Error(`Ghost refused (${response.status}).`);
    return JSON.parse(await response.text());
  };
  return {
    async findPost(surfaceURL) {
      const slug = new URL(surfaceURL).pathname.split('/').filter(Boolean).pop() || '';
      if (!/^[\w-]+$/.test(slug)) throw new Error('The placement address is not a Ghost post.');
      const { posts } = await request('GET', `posts/?filter=slug:'${slug}'&formats=lexical&limit=1`);
      const post = posts[0];
      if (!post || (post.status === 'published' && !sameAddress(post.url, surfaceURL))) {
        throw new Error(`Ghost has no post at ${surfaceURL}`);
      }
      return post;
    },
    savePost(post, content) {
      return request('PUT', `posts/${post.id}/?save_revision=true`, {
        posts: [{ lexical: JSON.stringify(content), updated_at: post.updated_at }],
      });
    },
  };
}

function adminToken(id, secret) {
  const encode = (value) => Buffer.from(JSON.stringify(value)).toString('base64url');
  const now = Math.floor(Date.now() / 1000);
  const unsigned = `${encode({ alg: 'HS256', typ: 'JWT', kid: id })}.${encode({ iat: now, exp: now + 300, aud: '/admin/' })}`;
  const signature = crypto.createHmac('sha256', Buffer.from(secret, 'hex')).update(unsigned).digest('base64url');
  return `${unsigned}.${signature}`;
}

function sameAddress(left, right) {
  const address = (value) => {
    const { host, pathname } = new URL(value);
    return host + pathname.replace(/\/+$/, '');
  };
  return address(left) === address(right);
}

function readContent(post) {
  if (!post.lexical) throw new Error('This post uses Ghost\'s old format. Open it in the Ghost editor, save it, then try again.');
  return JSON.parse(post.lexical);
}

function holdsPlacement(node, id) {
  return node.type === 'html' && String(node.html).includes(`data-allagio-placement="${id}"`);
}

function insertBlock(content, id, { copy, disclosure, link, label }) {
  const { children } = content.root;
  const html = [
    `<div data-allagio-placement="${id}">`,
    `<p><small>${escapeHTML(disclosure)}</small></p>`,
    `<p>${escapeHTML(copy)} <a href="${escapeHTML(link)}" rel="sponsored nofollow">${escapeHTML(label)}</a></p>`,
    '</div>',
  ].join('');
  const paywall = children.findIndex((node) => node.type === 'paywall');
  children.splice(paywall === -1 ? children.length : paywall, 0, { type: 'html', version: 1, html });
}

function escapeHTML(value) {
  const entities = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' };
  return String(value).replace(/[&<>"]/g, (character) => entities[character]);
}
