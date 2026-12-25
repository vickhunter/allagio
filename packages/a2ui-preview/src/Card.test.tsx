import { test } from "node:test";
import assert from "node:assert/strict";
import { renderToStaticMarkup } from "react-dom/server";
import { A2UICard } from "./Card";
import { owner, sponsored } from "./samples";

const render = (message: unknown) => renderToStaticMarkup(<A2UICard message={message} />);
const unavailable = '<p role="alert">Card unavailable.</p>';

test("Sponsored shows disclosure, aggregate history and the tracked CTA", () => {
  const html = render(JSON.stringify(sponsored));
  assert.match(html, /<aside aria-label="Sponsored placement"|<aside class="a2ui-card" aria-label="Sponsored placement"/);
  assert.match(html, />Sponsored<\/span>/);
  assert.match(html, /18 verified placements · 90 days/);
  assert.match(html, /rel="sponsored nofollow noopener noreferrer"/);
  assert.ok(html.includes(sponsored.createSurface.dataModel.tracked_url));
  assert.doesNotMatch(html, /<script|<iframe/);
});

test("optional history and plain text escaping", () => {
  const card = structuredClone(sponsored);
  Reflect.deleteProperty(card.createSurface.dataModel, "verified_badge");
  card.createSurface.dataModel.headline = '<img src=x onerror="run()">';
  const html = render(card);
  assert.doesNotMatch(html, /<img|verified placement/);
  assert.match(html, /&lt;img/);
});

test("owner decisions only navigate to the hosted owner review", () => {
  const html = render(owner);
  assert.match(html, /\$500/);
  assert.match(html, /18 verified placements · 90 days/);
  assert.match(html, /Nothing goes live without your approval · Test mode — no real money moves/);
  assert.match(html, />Approve<\/button>/);
  assert.match(html, />Decline<\/button>/);
  assert.match(html, /method="get"/i);
  const url = owner.createSurface.dataModel.owner_approval_url;
  assert.ok(html.includes('action="' + url + '"'));
  assert.ok(html.includes('href="' + url + '"'));
  assert.doesNotMatch(html, /\/approve|\/revoke|method="post"/i);
});

test("both catalogs reject unknown components, altered bindings, cycles and injected actions", () => {
  const whitelist = new Set(["Card", "Column", "Row", "Text", "Badge", "Divider", "Button"]);
  for (const sample of [owner, sponsored]) {
    assert.deepEqual(new Set(sample.createSurface.components.map(node => node.component)), whitelist);
    for (const index of sample.createSurface.components.keys()) {
      const card = structuredClone(sample);
      card.createSurface.components[index].component = "WebView";
      assert.equal(render(card), unavailable);
    }
    for (const override of [{ child: "root" }, { action: "agent.approve" }, { html: "<script>" }]) {
      const card = structuredClone(sample);
      Object.assign(card.createSurface.components[0], override);
      assert.equal(render(card), unavailable);
    }
    const card = structuredClone(sample);
    card.createSurface.components[3].text = { "@path": "/summary" };
    assert.equal(render(card), unavailable);
  }
});

test("wrong version, MIME, malformed, unknown and incomplete messages fail closed", () => {
  for (const message of [null, "", "{", [], {}, { ...owner, version: "0.9" },
    { ...owner, extra: "unexpected" }, { version: "1.0", createSurface: 1 }]) {
    assert.equal(render(message), unavailable);
  }
  const wrong = structuredClone(owner);
  wrong.createSurface.catalogId = "a2ui://other/v1";
  assert.equal(render(wrong), unavailable);
  assert.equal(renderToStaticMarkup(<A2UICard message={owner} mediaType="text/html" fallback="Unavailable" />), "Unavailable");
});

test("both templates require Sponsored and exclude extra data", () => {
  for (const sample of [owner, sponsored]) {
    for (const override of [{ disclosure_label: "" }, { disclosure_label: "Partner" }, { email: "private" }]) {
      const card = structuredClone(sample);
      Object.assign(card.createSurface.dataModel, override);
      assert.equal(render(card), unavailable);
    }
  }
});

test("rejects unsafe navigation and invalid metrics", () => {
  for (const url of ["javascript:alert(1)", "//example.org", "data:,x", "https://u:p@example.org/", "http://"]) {
    const card = structuredClone(sponsored);
    card.createSurface.dataModel.tracked_url = url;
    assert.equal(render(card), unavailable);
  }
  for (const override of [
    { owner_approval_url: "https://other.example/owner/placements/abc" },
    { owner_approval_url: owner.createSurface.dataModel.owner_approval_url + "/approve" },
    { verified_placements_90d: -1 },
    { max_liability: { currency: "USD", amount_minor: 0.5 } },
  ]) {
    const card = structuredClone(owner);
    Object.assign(card.createSurface.dataModel, override);
    assert.equal(render(card), unavailable);
  }
});
