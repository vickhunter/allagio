import "./env.ts";
import assert from "node:assert/strict";
import { createHmac } from "node:crypto";
import { readFile } from "node:fs/promises";
import { createServer, type IncomingMessage } from "node:http";
import { after, before, beforeEach, test } from "node:test";
import { Session } from "@shopify/shopify-api";
import type { Offer, SaleReport } from "../app/allagio.server.ts";
import type { ShopifyProduct } from "../app/listings.server.ts";
import type { ShopifyOrder } from "../app/order.ts";
import { ALLAGIO_PORT } from "./env.ts";
import { CLICK, paidOrder } from "./orders.ts";

const { db } = await import("../app/db.server.ts");
const { allagioFor, connectionState, finishConnection, renewIdleConnections, SignInNeeded, startConnection } = await import(
  "../app/connection.server.ts"
);
const { orderQueue, processDueOrders } = await import("../app/jobs.server.ts");
const { changeStatus, findListing, listProduct, parseTerms, tieListingsToConnection } = await import("../app/listings.server.ts");
const { closeUninstalledShops } = await import("../app/shop-data.server.ts");
const { sessionStorage } = await import("../app/shopify.server.ts");
const callback = await import("../app/routes/allagio-callback.ts");
const webhooks = {
  app: (await import("../app/routes/webhooks-app.ts")).action,
  orders: (await import("../app/routes/webhooks-orders.ts")).action,
  privacy: (await import("../app/routes/webhooks-privacy.ts")).action,
};

const SHOP = "mugs.myshopify.com";
const PRODUCT = "gid://shopify/Product/1";
const PRODUCT_ID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa";
const TERMS = { commissionPercent: 12.5, refundWindowDays: 30 };
const MUG: ShopifyProduct = {
  shop: {
    currencyCode: "EUR",
    primaryDomain: { url: "https://mugs.example.com" },
    shopPolicies: [{ type: "PRIVACY_POLICY", url: "https://mugs.example.com/policies/privacy-policy" }],
  },
  product: {
    title: "Blue mug",
    description: "A mug made by hand.",
    onlineStoreUrl: "https://mugs.example.com/products/blue-mug",
    priceRangeV2: { minVariantPrice: { amount: "18.0" }, maxVariantPrice: { amount: "24.0" } },
  },
};

const allagio = {
  ready: true,
  tokenLifetime: 3600,
  refreshWorks: true,
  saleStatus: 200,
  refusedTokens: [] as string[],
  productsKnown: true,
  offers: [] as Offer[],
  sales: [] as SaleReport[],
  requests: [] as { path: string; body: any; token?: string }[],
  issued: 0,
};

function answer(path: string, method: string, body: any): [number, unknown] {
  const offer = allagio.offers.find(({ id }) => path.includes(id));
  if (path === "/oauth/register") return [201, { client_id: "client" }];
  if (path === "/oauth/token") {
    if (body.grant_type === "refresh_token" && !allagio.refreshWorks) return [400, { error: "invalid_grant" }];
    allagio.issued += 1;
    const tokens = { access_token: `access-${allagio.issued}`, refresh_token: `refresh-${allagio.issued}` };
    return [200, { ...tokens, expires_in: allagio.tokenLifetime }];
  }
  if (path === "/oauth/revoke") return [200, {}];
  if (path === "/v1/maker/products") return [200, { id: PRODUCT_ID }];
  if (path.endsWith("/assess")) {
    const hints = [
      { check: "privacy_policy", status: "fail", evidence: "marker not found" },
      { check: "payment_provider", status: "warn", evidence: "unknown" },
    ];
    return [200, { readiness_status: allagio.ready ? "ready" : "failing", fix_hints: hints }];
  }
  if (path.startsWith("/v1/maker/products/")) {
    return allagio.productsKnown ? [200, { id: PRODUCT_ID }] : [404, { error: "product not found" }];
  }
  if (path === "/v1/maker/offers" && method === "GET") return [200, { offers: allagio.offers }];
  if (path === "/v1/maker/offers") {
    const id = `bbbbbbbb-bbbb-4bbb-8bbb-${String(allagio.offers.length).padStart(12, "0")}`;
    allagio.offers.push({ id, product_id: PRODUCT_ID, status: "draft" });
    return [200, allagio.offers.at(-1)];
  }
  if (path.endsWith("/submit")) {
    offer!.status = "listed";
    return [200, { status: "listed" }];
  }
  if (offer && method === "PATCH") {
    if (body.status) offer.status = body.status;
    return [200, offer];
  }
  if (path === "/v1/maker/sales") {
    if (allagio.saleStatus === 200) allagio.sales.push(body);
    return [allagio.saleStatus, { error: "currency does not match the click", status: "recorded" }];
  }
  return [404, { error: "not found" }];
}

async function readBody(request: IncomingMessage) {
  let raw = "";
  for await (const chunk of request) raw += chunk;
  if (!raw) return undefined;
  const isForm = request.headers["content-type"]?.includes("urlencoded");
  return isForm ? Object.fromEntries(new URLSearchParams(raw)) : JSON.parse(raw);
}

const server = createServer(async (request, response) => {
  const body = await readBody(request);
  allagio.requests.push({ path: request.url!, body, token: request.headers.authorization });
  const refused = allagio.refusedTokens.some((token) => request.headers.authorization === `Bearer ${token}`);
  const [status, reply] = refused ? [401, { error: "unauthorized" }] : answer(request.url!, request.method!, body);
  response.writeHead(status, { "Content-Type": "application/json" }).end(JSON.stringify(reply));
});

function webhook(topic: string, payload: object, secret = "test-secret") {
  const body = JSON.stringify(payload);
  return {
    request: new Request("https://app.example.com/webhooks", {
      method: "POST",
      body,
      headers: {
        "Content-Type": "application/json",
        "X-Shopify-Api-Version": "2026-10",
        "X-Shopify-Shop-Domain": SHOP,
        "X-Shopify-Topic": topic,
        "X-Shopify-Webhook-Id": "1",
        "X-Shopify-Hmac-Sha256": createHmac("sha256", secret).update(body).digest("base64"),
      },
    }),
  } as any;
}

async function connect() {
  const state = new URL(await startConnection(SHOP)).searchParams.get("state")!;
  assert.equal(await finishConnection(SHOP, state, "code"), true);
}

async function dueNow() {
  await db.query("UPDATE allagio_order_jobs SET next_attempt_at=NOW()");
}

const shopifyAnswers = (order: ShopifyOrder | null) => async () => order;

before(async () => {
  await db.query(await readFile(new URL("../app/schema.sql", import.meta.url), "utf8"));
  await new Promise<void>((resolve) => server.listen(ALLAGIO_PORT, "127.0.0.1", resolve));
});

after(async () => {
  server.close();
  await db.end();
  await sessionStorage.disconnect();
});

beforeEach(async () => {
  await db.query(
    "TRUNCATE allagio_clients, allagio_connect_requests, allagio_connections, allagio_listings, allagio_order_jobs",
  );
  Object.assign(allagio, {
    ready: true,
    tokenLifetime: 3600,
    refreshWorks: true,
    saleStatus: 200,
    refusedTokens: [],
    productsKnown: true,
    offers: [],
    sales: [],
    requests: [],
    issued: 0,
  });
});

test("connecting asks for maker access and returns to the shop that asked", async () => {
  const url = new URL(await startConnection(SHOP));
  assert.equal(url.pathname, "/oauth/authorize");
  assert.equal(url.searchParams.get("scope"), "maker");
  assert.equal(url.searchParams.get("code_challenge_method"), "S256");

  const state = url.searchParams.get("state")!;
  const back = await callback.loader({ request: new Request(`https://app.example.com/allagio/callback?state=${state}&code=c`) } as any);
  assert.equal(back.headers.get("Location"), `https://${SHOP}/admin/apps/test-key/app/connected?state=${state}&code=c`);

  assert.equal(await finishConnection("other.myshopify.com", state, "c"), false);
  assert.equal(await finishConnection(SHOP, state, "c"), true);
  assert.equal(await connectionState(SHOP), "connected");
});

test("opening the return page twice connects once and never looks failed", async () => {
  const state = new URL(await startConnection(SHOP)).searchParams.get("state")!;
  const twice = [finishConnection(SHOP, state, "c"), finishConnection(SHOP, state, "c")];
  assert.deepEqual(await Promise.all(twice), [true, true]);
  assert.equal(await finishConnection(SHOP, state, "c"), true);
  assert.equal(allagio.issued, 1);
});

test("an unknown connection link goes nowhere", async () => {
  const response = await callback.loader({ request: new Request("https://app.example.com/allagio/callback?state=x") } as any);
  assert.equal(response.status, 400);
});

test("tokens are stored encrypted", async () => {
  await connect();
  const { rows } = await db.query("SELECT access_token, refresh_token FROM allagio_connections");
  assert.ok(!JSON.stringify(rows).includes("access-1"));
  assert.ok(!JSON.stringify(rows).includes("refresh-1"));
});

test("an expired token is refreshed once, even for simultaneous requests", async () => {
  allagio.tokenLifetime = 0;
  await connect();
  allagio.tokenLifetime = 3600;
  await Promise.all([allagioFor(SHOP), allagioFor(SHOP), allagioFor(SHOP)]);
  assert.equal(allagio.issued, 2);
});

test("a shop without sales stays signed in", async () => {
  await connect();
  await renewIdleConnections();
  assert.equal(allagio.issued, 1);
  await db.query("UPDATE allagio_connections SET expires_at=NOW() - INTERVAL '8 days'");
  await renewIdleConnections();
  await renewIdleConnections();
  assert.equal(allagio.issued, 2);
  assert.equal(await connectionState(SHOP), "connected");
});

test("a connection that ended asks for a new sign-in", async () => {
  allagio.tokenLifetime = 0;
  await connect();
  allagio.refreshWorks = false;
  await assert.rejects(allagioFor(SHOP), SignInNeeded);
  assert.equal(await connectionState(SHOP), "signed_out");
});

test("many expired requests at once do not run out of database connections", async () => {
  allagio.tokenLifetime = 0;
  await connect();
  await Promise.all(Array.from({ length: 15 }, () => allagioFor(SHOP)));
});

test("a token refused early is refreshed before asking for a new sign-in", async () => {
  await connect();
  allagio.refusedTokens = ["access-1"];
  await listProduct(SHOP, PRODUCT, MUG, TERMS);
  assert.equal(await connectionState(SHOP), "connected");
  assert.equal(allagio.offers[0]!.status, "listed");
});

test("a ready product is listed with the chosen terms", async () => {
  await connect();
  const listing = await listProduct(SHOP, PRODUCT, MUG, TERMS);
  assert.deepEqual(listing.fixes, []);
  assert.equal(allagio.offers[0]!.status, "listed");
  const offer = allagio.requests.find(({ path, body }) => path === "/v1/maker/offers" && body)!.body;
  assert.deepEqual(offer, {
    product_id: PRODUCT_ID,
    commission_type: "percentage",
    pause_on_disconnect: true,
    commission_value: 12.5,
    commission_currency: "EUR",
    cookie_duration_days: 30,
    refund_window_days: 30,
    landing_url: "https://mugs.example.com/products/blue-mug?utm_source=allagio&utm_medium=affiliate",
    ref_param: "ref",
  });
  const assessment = allagio.requests.find(({ path }) => path.endsWith("/assess"))!.body;
  assert.deepEqual(assessment.shop_facts, {
    price: "18 EUR",
    description: "A mug made by hand.",
    privacy_policy_url: "https://mugs.example.com/policies/privacy-policy",
  });
  await assert.rejects(listProduct(SHOP, PRODUCT, MUG, TERMS), /already listed/);
});

test("a product that is not ready is kept with its fixes and can be tried again", async () => {
  await connect();
  allagio.ready = false;
  const listing = await listProduct(SHOP, PRODUCT, MUG, TERMS);
  assert.deepEqual(listing.fixes.map(({ check }) => check), ["privacy_policy"]);
  assert.equal(allagio.offers.length, 0);

  allagio.ready = true;
  await listProduct(SHOP, PRODUCT, MUG, TERMS);
  assert.deepEqual((await findListing(SHOP, PRODUCT))!.fixes, []);
  assert.equal(allagio.offers[0]!.status, "listed");
});

test("a stopped product can be listed again with new terms", async () => {
  await connect();
  await listProduct(SHOP, PRODUCT, MUG, TERMS);
  await changeStatus(SHOP, PRODUCT, "retired");
  await listProduct(SHOP, PRODUCT, MUG, { ...TERMS, commissionPercent: 20 });
  assert.deepEqual(allagio.offers.map(({ status }) => status), ["retired", "listed"]);
  assert.equal((await findListing(SHOP, PRODUCT))!.commissionPercent, 20);
});

test("a product can be listed again from another Allagio account", async () => {
  await connect();
  await listProduct(SHOP, PRODUCT, MUG, TERMS);
  allagio.offers = [];
  allagio.productsKnown = false;
  await listProduct(SHOP, PRODUCT, MUG, TERMS);
  assert.equal(allagio.offers[0]!.status, "listed");
});

test("a long description is cut on a whole character", async () => {
  await connect();
  await listProduct(SHOP, PRODUCT, { ...MUG, product: { ...MUG.product!, description: "碗".repeat(300) } }, TERMS);
  const { tagline } = allagio.requests.find(({ path }) => path === "/v1/maker/products")!.body;
  assert.equal(tagline, "碗".repeat(166));
});

test("hidden products and unsupported currencies are refused before anything is sent", async () => {
  await connect();
  const sent = allagio.requests.length;
  const hidden = { ...MUG, product: { ...MUG.product!, onlineStoreUrl: null } };
  const yen = { ...MUG, shop: { ...MUG.shop, currencyCode: "JPY" } };
  await assert.rejects(listProduct(SHOP, PRODUCT, hidden, TERMS), /Online Store/);
  await assert.rejects(listProduct(SHOP, PRODUCT, yen, TERMS), /dollars, euros and pounds/);
  assert.equal(allagio.requests.length, sent);
});

test("terms outside the limits are refused", () => {
  const form = (commission: string, refundWindow: string) => {
    const data = new FormData();
    data.set("commission", commission);
    data.set("refundWindow", refundWindow);
    return data;
  };
  assert.deepEqual(parseTerms(form("12.5", "30")), TERMS);
  for (const [commission, days] of [["", "30"], ["0", "30"], ["91", "30"], ["10", "46"], ["10", "1.5"]] as const) {
    assert.throws(() => parseTerms(form(commission, days)));
  }
});

test("a webhook without Shopify's signature is refused", async () => {
  await assert.rejects(
    webhooks.orders(webhook("orders/paid", { id: 77 }, "wrong")),
    (response: unknown) => response instanceof Response && response.status === 401,
  );
});

test("orders of a shop without listings are not kept", async () => {
  await webhooks.orders(webhook("orders/paid", { id: 77 }));
  assert.equal((await orderQueue(SHOP)).waiting, 0);
});

test("a paid order reaches Allagio and is then forgotten", async () => {
  await connect();
  await listProduct(SHOP, PRODUCT, MUG, TERMS);
  await webhooks.orders(webhook("orders/paid", { id: 77 }));
  await webhooks.orders(webhook("refunds/create", { id: 5, order_id: 77 }));
  assert.equal((await orderQueue(SHOP)).waiting, 1);

  assert.equal(await processDueOrders(shopifyAnswers(paidOrder())), 1);
  assert.equal(allagio.sales[0]!.click_id, CLICK);
  assert.deepEqual(await orderQueue(SHOP), { waiting: 0, problems: [] });
});

test("Allagio gets the same code for an order each time, and never its number", async () => {
  await connect();
  await listProduct(SHOP, PRODUCT, MUG, TERMS);
  const number = 6_123_456_789_012;
  for (const [topic, payload] of [
    ["orders/paid", { id: number }],
    ["refunds/create", { id: 5, order_id: number }],
    ["orders/paid", { id: 78 }],
  ] as const) {
    await webhooks.orders(webhook(topic, payload));
    await processDueOrders(shopifyAnswers(paidOrder()));
  }
  const [first, again, other] = allagio.sales.map(({ object_id }) => object_id);
  assert.match(first!, /^shopify-[0-9a-f]{64}$/);
  assert.equal(first, again);
  assert.notEqual(first, other);
  assert.ok(!JSON.stringify(allagio.requests).includes(String(number)));
});

test("a refund that arrives while the order is being sent is not lost", async () => {
  await connect();
  await listProduct(SHOP, PRODUCT, MUG, TERMS);
  await webhooks.orders(webhook("orders/paid", { id: 77 }));
  await processDueOrders(async () => {
    await webhooks.orders(webhook("refunds/create", { id: 5, order_id: 77 }));
    return paidOrder();
  });
  assert.equal((await orderQueue(SHOP)).waiting, 1);
  assert.equal(await processDueOrders(shopifyAnswers(paidOrder())), 1);
  assert.equal((await orderQueue(SHOP)).waiting, 0);
});

test("sales wait while the shop is signed out and go out after signing in", async () => {
  await connect();
  await listProduct(SHOP, PRODUCT, MUG, TERMS);
  await webhooks.orders(webhook("orders/paid", { id: 77 }));
  allagio.saleStatus = 401;
  await processDueOrders(shopifyAnswers(paidOrder()));
  assert.equal(await connectionState(SHOP), "signed_out");
  await dueNow();
  assert.equal(await processDueOrders(shopifyAnswers(paidOrder())), 0);

  allagio.saleStatus = 200;
  await connect();
  await processDueOrders(shopifyAnswers(paidOrder()));
  assert.equal(allagio.sales.length, 1);
});

test("a temporary failure is tried again, a refusal is shown to the merchant", async () => {
  await connect();
  await listProduct(SHOP, PRODUCT, MUG, TERMS);
  await webhooks.orders(webhook("orders/paid", { id: 77 }));
  allagio.saleStatus = 503;
  await processDueOrders(shopifyAnswers(paidOrder()));
  assert.equal((await orderQueue(SHOP)).waiting, 1);
  assert.equal(await processDueOrders(shopifyAnswers(paidOrder())), 0);

  await dueNow();
  allagio.saleStatus = 400;
  await processDueOrders(shopifyAnswers(paidOrder()));
  assert.deepEqual(await orderQueue(SHOP), {
    waiting: 0,
    problems: [{ orderId: "77", problem: "currency does not match the click" }],
  });
});

test("removing the app pauses the listings and deletes the access", async () => {
  await connect();
  await listProduct(SHOP, PRODUCT, MUG, TERMS);
  await sessionStorage.storeSession(new Session({ id: `offline_${SHOP}`, shop: SHOP, state: "", isOnline: false, accessToken: "t" }));
  await webhooks.app(webhook("app/uninstalled", {}));
  assert.equal(await connectionState(SHOP), "none");
  await closeUninstalledShops();
  assert.equal(allagio.offers[0]!.status, "paused");
  assert.deepEqual(allagio.requests.at(-1)!.body, { client_id: "client", token: "refresh-1" });
  assert.equal(allagio.requests.at(-1)!.path, "/oauth/revoke");
  assert.equal((await db.query("SELECT 1 FROM allagio_connections")).rowCount, 0);
  assert.deepEqual(await sessionStorage.findSessionsByShop(SHOP), []);
  assert.ok(await findListing(SHOP, PRODUCT));

  await webhooks.privacy(webhook("shop/redact", {}));
  assert.equal(await findListing(SHOP, PRODUCT), undefined);
});

test("a shop's erasure request pauses the listings first when the uninstall message never came", async () => {
  await connect();
  await listProduct(SHOP, PRODUCT, MUG, TERMS);
  await sessionStorage.storeSession(new Session({ id: `offline_${SHOP}`, shop: SHOP, state: "", isOnline: false, accessToken: "t" }));
  await webhooks.privacy(webhook("shop/redact", {}));
  assert.equal(await connectionState(SHOP), "none");
  assert.deepEqual(await sessionStorage.findSessionsByShop(SHOP), []);
  await closeUninstalledShops();
  assert.equal(allagio.offers[0]!.status, "paused");
  assert.equal(await findListing(SHOP, PRODUCT), undefined);
  assert.equal((await db.query("SELECT 1 FROM allagio_connections")).rowCount, 0);
});

test("listings end with the connection they were made or renewed with", async () => {
  await connect();
  await listProduct(SHOP, PRODUCT, MUG, TERMS);
  const created = allagio.requests.find(({ path, body }) => path === "/v1/maker/offers" && body)!;
  assert.equal(created.body.pause_on_disconnect, true);

  allagio.offers.push({ id: "cccccccc-cccc-4ccc-8ccc-cccccccccccc", product_id: PRODUCT_ID, status: "listed" });
  await connect();
  await tieListingsToConnection(SHOP);
  const tied = allagio.requests.filter(({ body }) => body?.pause_on_disconnect && !body.product_id);
  assert.deepEqual(tied.map(({ path, token }) => [path, token]), [
    [`/v1/maker/offers/${allagio.offers[0]!.id}`, "Bearer access-2"],
  ]);
  assert.equal(allagio.offers[0]!.status, "listed");
});

test("an uninstall while Allagio is down is finished later, and reinstalling cancels it", async () => {
  await connect();
  await listProduct(SHOP, PRODUCT, MUG, TERMS);
  allagio.tokenLifetime = 3600;
  await db.query("UPDATE allagio_connections SET uninstalled=TRUE");
  server.close();
  server.closeAllConnections();
  await closeUninstalledShops();
  await new Promise<void>((resolve) => server.listen(ALLAGIO_PORT, "127.0.0.1", resolve));
  assert.equal((await db.query("SELECT 1 FROM allagio_connections")).rowCount, 1);

  await connect();
  await closeUninstalledShops();
  assert.equal(allagio.offers[0]!.status, "listed");
  assert.equal(await connectionState(SHOP), "connected");
});

test("an error page that is not Allagio's never drops a sale", async () => {
  await connect();
  await listProduct(SHOP, PRODUCT, MUG, TERMS);
  await webhooks.orders(webhook("orders/paid", { id: 77 }));
  allagio.saleStatus = 404;
  await processDueOrders(shopifyAnswers(paidOrder()));
  assert.equal((await orderQueue(SHOP)).waiting, 1);
});

test("a customer's erasure request removes their waiting orders", async () => {
  await connect();
  await listProduct(SHOP, PRODUCT, MUG, TERMS);
  await webhooks.orders(webhook("orders/paid", { id: 77 }));
  await webhooks.orders(webhook("orders/paid", { id: 78 }));
  await webhooks.privacy(webhook("customers/redact", { orders_to_redact: [77] }));
  assert.equal((await orderQueue(SHOP)).waiting, 1);
});
