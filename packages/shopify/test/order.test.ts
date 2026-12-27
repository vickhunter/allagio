import "./env.ts";
import assert from "node:assert/strict";
import { test } from "node:test";
import { AllagioError, type RefundReport, type SaleReport } from "../app/allagio.server.ts";
import { clickIds, goodsAmounts } from "../app/order.ts";
import { syncOrder } from "../app/sync.server.ts";
import { CLICK, money, OLDER_CLICK, paidOrder, visit } from "./orders.ts";

function recorder(unknownClicks: string[] = []) {
  const sales: SaleReport[] = [];
  const refunds: RefundReport[] = [];
  return {
    sales,
    refunds,
    async reportSale(sale: SaleReport) {
      if (unknownClicks.includes(sale.click_id)) throw new AllagioError(404, "sale was not found");
      sales.push(sale);
      return { status: "recorded" };
    },
    async reportRefund(refund: RefundReport) {
      refunds.push(refund);
      return { status: "refunded" };
    },
  };
}

test("the most recent click comes first and other links are ignored", () => {
  assert.deepEqual(clickIds(paidOrder()), [CLICK, OLDER_CLICK]);
  const order = paidOrder({
    customerJourneySummary: {
      ready: true,
      firstVisit: { landingPage: "https://shop.example.com/?via=someone-else", occurredAt: "2026-12-10T10:00:00Z" },
      lastVisit: { landingPage: "not an address", occurredAt: "2026-12-11T10:00:00Z" },
      moments: null,
    },
  });
  assert.deepEqual(clickIds(order), []);
});

test("the sale is the goods without tax and shipping", () => {
  assert.equal(goodsAmounts(paidOrder()).net, 10_000);
  const taxesIncluded = paidOrder({ taxesIncluded: true, subtotalPriceSet: money("120.00") });
  assert.equal(goodsAmounts(taxesIncluded).net, 10_000);
});

test("refunds are measured in goods without tax and shipping", () => {
  const refunded = (total: string, shipping = "0.00") =>
    goodsAmounts(paidOrder({ totalRefundedSet: money(total), totalRefundedShippingSet: money(shipping) })).refundedNet;
  assert.equal(refunded("60.00"), 5_000);
  assert.equal(refunded("10.00", "10.00"), 0);
  assert.equal(refunded("132.00", "10.00"), 10_000);
});

test("refunding only the shipping does not lower the commission", () => {
  const shippingOnly = paidOrder({
    totalRefundedSet: money("12.00"),
    totalRefundedShippingSet: money("10.00"),
    refunds: [{ refundShippingLines: { nodes: [{ taxAmountSet: money("2.00") }] } }],
  });
  assert.equal(goodsAmounts(shippingOnly).refundedNet, 0);
});

test("a sale is reported once for the latest known click, with its refund", async () => {
  const allagio = recorder([CLICK]);
  const order = paidOrder({ displayFinancialStatus: "PARTIALLY_REFUNDED", totalRefundedSet: money("60.00") });
  assert.equal(await syncOrder("order-code", order, allagio), "sent");
  assert.deepEqual(allagio.sales, [
    {
      click_id: OLDER_CLICK,
      event_id: "order-code",
      object_id: "order-code",
      amount_minor: 10_000,
      currency: "EUR",
      occurred_at: "2026-12-20T10:00:00Z",
    },
  ]);
  assert.deepEqual(allagio.refunds, [
    {
      event_id: "order-code-refunded-5000",
      object_id: "order-code",
      amount_refunded_minor: 5_000,
      currency: "EUR",
    },
  ]);
});

test("orders that must not count are not reported", async () => {
  const journey = { ready: true, firstVisit: null, lastVisit: null, moments: null };
  const skipped = {
    missing: null,
    test: paidOrder({ test: true }),
    unpaid: paidOrder({ displayFinancialStatus: "PENDING" }),
    free: paidOrder({ subtotalPriceSet: money("0.00"), totalTaxSet: money("0.00"), shippingLines: { nodes: [] } }),
    direct: paidOrder({ customerJourneySummary: journey }),
    "in person": paidOrder({ customerJourneySummary: null }),
  };
  for (const [name, order] of Object.entries(skipped)) {
    const allagio = recorder();
    assert.equal(await syncOrder("order-code", order, allagio), "not_linked", name);
    assert.equal(allagio.sales.length, 0, name);
  }
});

test("an order waits until Shopify has worked out the visits", async () => {
  const order = paidOrder({
    customerJourneySummary: { ready: false, firstVisit: null, lastVisit: visit(CLICK, "2026-12-18T10:00:00Z"), moments: null },
  });
  assert.equal(await syncOrder("order-code", order, recorder()), "not_ready");
});
