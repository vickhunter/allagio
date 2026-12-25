import type { ShopifyOrder } from "../app/order.ts";

export const CLICK = "11111111-1111-4111-8111-111111111111";
export const OLDER_CLICK = "22222222-2222-4222-8222-222222222222";

export const money = (amount: string, currencyCode = "EUR") => ({ shopMoney: { amount, currencyCode } });

export const visit = (clickId: string, occurredAt: string) => ({
  landingPage: `https://shop.example.com/products/mug?via=${clickId}`,
  occurredAt,
});

export function paidOrder(change: Partial<ShopifyOrder> = {}): ShopifyOrder {
  return {
    test: false,
    createdAt: "2026-12-20T10:00:00Z",
    displayFinancialStatus: "PAID",
    taxesIncluded: false,
    subtotalPriceSet: money("100.00"),
    totalTaxSet: money("22.00"),
    shippingLines: { nodes: [{ taxLines: [{ priceSet: money("2.00") }] }] },
    totalRefundedSet: money("0.00"),
    totalRefundedShippingSet: money("0.00"),
    refunds: [],
    customerJourneySummary: {
      ready: true,
      firstVisit: visit(OLDER_CLICK, "2026-12-10T10:00:00Z"),
      lastVisit: { landingPage: "https://shop.example.com/", occurredAt: "2026-12-20T09:00:00Z" },
      moments: { nodes: [visit(CLICK, "2026-12-18T10:00:00Z"), {}] },
    },
    ...change,
  };
}
