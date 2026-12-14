#!/usr/bin/env node
// Implement an ORP host in an afternoon.
//
// One command after a fresh clone, from the repository root:
//
//   node examples/orp-host-min/host.mjs
//
// Listens on 127.0.0.1:8787. Set PORT to bind another port (0 picks a free one).
// State is the process memory only. This file does not open a database or
// any other service. It speaks L0 and L1: hello, discover, offer, accept.
// The protocol reference host is this process, so the schema checker is the
// one the conformance suite already uses.

import { spawnSync } from 'node:child_process';
import { existsSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const protocol = join(here, '..', '..', 'docs', 'protocol');
const ajv = join(protocol, 'node_modules', 'ajv', 'package.json');
if (!existsSync(ajv)) {
  const installed = spawnSync('npm', ['ci', '--ignore-scripts'], { cwd: protocol, stdio: 'inherit' });
  if (installed.status !== 0) process.exit(installed.status ?? 1);
}

const { ReferenceHost } = await import(new URL('../../docs/protocol/sdk/src/host.mjs', import.meta.url));

const port = process.env.PORT === undefined ? 8787 : Number(process.env.PORT);
if (!Number.isInteger(port) || port < 0 || port > 65535) {
  console.error('PORT must be an integer from 0 to 65535');
  process.exit(1);
}

const host = await ReferenceHost.start({ port, storePath: '' });
host.registerPage('https://notes.example/pricing?plan=pro');
console.log(host.origin);
