import assert from "node:assert/strict";
import { existsSync, readFileSync, readdirSync } from "node:fs";
import { dirname, join, relative, resolve } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const repo = resolve(root, "../..");
const code = join(repo, "affilio-api/internal");
const read = (path) => readFileSync(join(root, path), "utf8");
const pages = readdirSync(root, { recursive: true }).filter((path) => path.endsWith(".md"));
const productPages = pages.filter((path) => /^(guide|v1)\//.test(path) && path !== "guide/method.md");

const RULE = /^- \*\*([A-Z]{2}\d{2})\*\* `([^`]+)` (.+)$/gm;
const TAGS = new Set(["Confirmed", "From code", "From protocol", "Recommended", "Proposal", "Withdrawn"]);
const rules = pages.flatMap((page) =>
  [...read(page).matchAll(RULE)].map(([, id, tag, text]) => ({ id, tag, text, page })),
);
const byId = new Map(rules.map((rule) => [rule.id, rule]));
const firstCells = (page) => read(page).split("\n").filter((line) => line.startsWith("| ")).map((line) => line.split("|").map((cell) => cell.trim()).slice(1, -1));

const slug = (heading) => heading.toLowerCase().replace(/[`*]/g, "").replace(/[^\p{L}\p{N}\s-]/gu, "").trim().replace(/\s/g, "-");

test("every rule bullet has a unique code and a known tag", () => {
  const bullets = pages.flatMap((page) => [...read(page).matchAll(/^- \*\*[A-Z]{2}\d{2}\*\*/gm)]);
  assert.ok(rules.length > 0);
  assert.equal(rules.length, bullets.length);
  assert.equal(byId.size, rules.length);
  assert.deepEqual(rules.filter(({ tag }) => !TAGS.has(tag)), []);
});

test("every rule code that is mentioned exists", () => {
  const known = new Set(byId.keys());
  for (const page of ["guide/quality.md", "to-confirm.md", "architecture/gaps.md", "guide/decision-tables.md"]) {
    for (const [, id] of read(page).matchAll(/^(?:\| |## )\**([A-Z]{1,2}\d{2})\b/gm)) known.add(id);
  }
  const unknown = pages.flatMap((page) =>
    [...read(page).matchAll(/\b(?:AP|LM|DL|DS|PT|PF|PV|PR|EX|WP|SH|NL|SI|QS|DT|G|Q)\d{2}\b/g)]
      .filter(([id]) => !known.has(id))
      .map(([id]) => `${page}: ${id}`),
  );
  assert.deepEqual(unknown, []);
});

test("every confirmed rule has a decision, and every decided rule is confirmed", () => {
  const decided = new Set(firstCells("decisions.md").flatMap((cells) => cells[2].match(/[A-Z]{2}\d{2}/g) ?? []));
  const confirmed = rules.filter(({ tag }) => tag === "Confirmed").map(({ id }) => id);
  assert.deepEqual([...decided].sort(), confirmed.sort());
});

test("every rule taken from the code is in the rule map", () => {
  const mapped = new Set(firstCells("architecture/rule-map.md").map(([id]) => id));
  assert.deepEqual(rules.filter(({ id, tag }) => tag === "From code" && !mapped.has(id)).map(({ id }) => id), []);
});

test("every pointer to code still finds its target", () => {
  const pointers = ["architecture/rule-map.md", "architecture/gaps.md"].flatMap((page) =>
    [...read(page).matchAll(/`([\w/.-]+\.(?:go|php|ts|tsx|mjs))` `([^`]+)`/g)].map(([, file, name]) => ({ file, name })),
  );
  assert.ok(pointers.length > 0);
  const stale = pointers.filter(({ file, name }) => {
    const path = join(/^(affilio-wp|packages|cli)\//.test(file) ? repo : code, file);
    return !existsSync(path) || !readFileSync(path, "utf8").includes(name);
  });
  assert.deepEqual(stale, []);
});

test("every local link resolves", () => {
  const broken = pages.flatMap((page) =>
    [...read(page).matchAll(/\]\((?!https?:)([^)]+)\)/g)].flatMap(([, target]) => {
      const [path, anchor] = target.split("#");
      const file = path ? resolve(root, dirname(page), path) : join(root, page);
      if (!existsSync(file)) return [`${page}: ${target}`];
      if (!anchor) return [];
      const headings = [...readFileSync(file, "utf8").matchAll(/^#+ (.+)$/gm)].map(([, heading]) => slug(heading));
      return headings.includes(anchor) ? [] : [`${page}: ${target}`];
    }),
  );
  assert.deepEqual(broken, []);
});

test("every page can be reached from the README", () => {
  const seen = new Set();
  const visit = (page) => {
    if (seen.has(page) || !pages.includes(page)) return;
    seen.add(page);
    for (const [, target] of read(page).matchAll(/\]\((?!https?:)([^)#]+)[^)]*\)/g)) {
      visit(relative(root, resolve(root, dirname(page), target)));
    }
  };
  visit("README.md");
  assert.deepEqual(pages.filter((page) => !seen.has(page)), []);
});

test("product pages say what, not how", () => {
  const technical = /\b(API|HTTP|SQL|PostgreSQL|database|endpoint|migration|JSON|webhook|terms_hash|Go code|handler|MCP)\b/i;
  const found = productPages.flatMap((page) =>
    read(page).split("\n").filter((line) => technical.test(line)).map((line) => `${page}: ${line}`),
  );
  assert.deepEqual(found, []);
});
