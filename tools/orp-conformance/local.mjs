import { spawn } from 'node:child_process';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { CATALOG, levelReached } from '../../docs/protocol/conformance/probe.mjs';

const protocolDir = join(dirname(fileURLToPath(import.meta.url)), '../../docs/protocol');
const suiteFiles = ['l0', 'l1', 'l2', 'l3'].map((name) => join(protocolDir, 'conformance', 'test', `${name}.test.mjs`));

function runSuite() {
  return new Promise((resolve, reject) => {
    const env = { ...process.env };
    for (const key of Object.keys(env)) {
      if (key.startsWith('NODE_TEST_') || key === 'NODE_CHANNEL_FD') delete env[key];
    }
    const child = spawn(process.execPath, ['--test', '--test-reporter=tap', ...suiteFiles], {
      cwd: protocolDir,
      env,
    });
    let stdout = '';
    let stderr = '';
    child.stdout.on('data', (chunk) => { stdout += chunk; });
    child.stderr.on('data', (chunk) => { stderr += chunk; });
    child.on('error', reject);
    child.on('close', (code) => resolve({ code, stdout, stderr }));
  });
}

export function parseTap(stdout) {
  const results = new Map();
  let name = '';
  let result = '';
  let errorLines = [];
  let inError = false;

  function finish() {
    if (!name) return;
    let detail = '';
    if (result === 'fail') {
      const bits = errorLines.map((line) => line.trim()).filter(Boolean);
      detail = bits[0] || 'failed';
      if (detail.startsWith('Expected values') && bits.length > 1) {
        detail = `${detail} ${bits.slice(1, 3).join(' ')}`;
      }
      detail = detail.replace(/\s+/g, ' ').slice(0, 240);
    }
    results.set(name, { result: result || 'fail', detail });
    name = '';
    result = '';
    errorLines = [];
    inError = false;
  }

  for (const line of stdout.split('\n')) {
    const started = line.match(/^# Subtest: (.+)$/);
    if (started) {
      finish();
      name = started[1];
      continue;
    }
    const row = line.match(/^(not ok|ok) \d+ - ([^#]+?)(?: # SKIP\b.*)?$/);
    if (row && row[2] === name) {
      if (line.includes('# SKIP')) result = 'skip';
      else result = row[1] === 'ok' ? 'pass' : 'fail';
      continue;
    }
    if (name && result === 'fail' && line.startsWith('  error: |-')) {
      inError = true;
      continue;
    }
    if (inError) {
      if (line.startsWith('    ')) errorLines.push(line);
      else if (line.trim() !== '') inError = false;
    }
  }
  finish();
  return results;
}

export async function runLocal() {
  const suite = await runSuite();
  const parsed = parseTap(suite.stdout);
  const checks = CATALOG.map((spec) => {
    const row = parsed.get(spec.id);
    if (!row) {
      const crashed = suite.code !== 0 && !suite.stdout.includes('# Subtest:');
      return {
        id: spec.id,
        level: spec.level,
        result: 'fail',
        detail: crashed ? (suite.stderr.trim().split('\n')[0] || 'the reference host suite did not start') : 'the reference host suite did not report this check',
      };
    }
    if (row.result === 'skip') {
      return { id: spec.id, level: spec.level, result: 'skipped (needs auth/test host)', detail: 'the reference host suite skipped this check' };
    }
    return { id: spec.id, level: spec.level, result: row.result, detail: row.detail };
  });
  return {
    origin: 'reference-host',
    allowWrites: true,
    level: levelReached(checks),
    checks,
  };
}
