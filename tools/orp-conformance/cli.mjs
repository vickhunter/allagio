#!/usr/bin/env node
import { spawnSync } from 'node:child_process';
import { existsSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const protocolDir = join(dirname(fileURLToPath(import.meta.url)), '../../docs/protocol');
if (!existsSync(join(protocolDir, 'node_modules/ajv/package.json'))) {
  const install = spawnSync('npm', ['install', '--omit=dev', '--no-audit', '--no-fund'], {
    cwd: protocolDir,
    stdio: 'inherit',
  });
  if (install.status !== 0) process.exit(install.status ?? 1);
}

const { exitCode, formatTable, run } = await import('../../docs/protocol/conformance/probe.mjs');
const { runLocal } = await import('./local.mjs');

const usage = `Usage: npx --yes ./tools/orp-conformance <host-url> [--level L0|L1|L2|L3]
       npx --yes ./tools/orp-conformance --local [--level L0|L1|L2|L3]

--local starts the reference host from the conformance suite and runs every
L0-L3 check, including the clock, empty page catalog, and provider header.
A host URL only GETs /.well-known/orp.json unless the host is loopback
(localhost, 127.0.0.1, or ::1). Exit status is 1 when the level reached is
below --level.`;

function parseArgs(argv) {
  let level = '';
  let local = false;
  const urls = [];
  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i];
    if (arg === '--help' || arg === '-h') return { help: true };
    if (arg === '--local') {
      local = true;
      continue;
    }
    if (arg === '--level') {
      level = argv[i + 1] || '';
      i += 1;
      continue;
    }
    if (arg.startsWith('--level=')) {
      level = arg.slice('--level='.length);
      continue;
    }
    urls.push(arg);
  }
  return { level, local, urls };
}

const parsed = parseArgs(process.argv.slice(2));
if (parsed.help || (parsed.local && parsed.urls.length !== 0) || (!parsed.local && parsed.urls?.length !== 1)) {
  process.stderr.write(`${usage}\n`);
  process.exit(parsed.help ? 0 : 2);
}
if (parsed.level && !['L0', 'L1', 'L2', 'L3'].includes(parsed.level)) {
  process.stderr.write(`${usage}\n`);
  process.exit(2);
}

try {
  let report;
  if (parsed.local) {
    report = await runLocal();
  } else {
    let url;
    try {
      url = new URL(parsed.urls[0]);
    } catch {
      process.stderr.write(`${usage}\n`);
      process.exit(2);
    }
    if (url.protocol !== 'http:' && url.protocol !== 'https:') {
      process.stderr.write(`${usage}\n`);
      process.exit(2);
    }
    report = await run(url.origin);
  }
  process.stdout.write(`${formatTable(report)}\n`);
  process.exit(exitCode(report.level, parsed.level));
} catch (error) {
  process.stderr.write(`${error instanceof Error ? error.message : String(error)}\n`);
  process.exit(2);
}
