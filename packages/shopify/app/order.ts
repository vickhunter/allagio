import { toMinor } from "./money.ts";

type Money = { shopMoney: { amount: string; currencyCode: string } };
type Visit = { landingPage?: string | null; occurredAt?: string };

export type ShopifyOrder = {
  test: boolean;
  createdAt: string;
  displayFinancialStatus: string | null;
  taxesIncluded: boolean;
  subtotalPriceSet: Money | null;
  totalTaxSet: Money | null;
  shippingLines: { nodes: { taxLines: { priceSet: Money }[] }[] };
  totalRefundedSet: Money;
  totalRefundedShippingSet: Money;
  refunds: { refundShippingLines: { nodes: { taxAmountSet: Money }[] } }[];
  customerJourneySummary: {
    ready: boolean;
    firstVisit: Visit | null;
    lastVisit: Visit | null;
    moments: { nodes: Visit[] } | null;
  } | null;
};

export const ORDER_QUERY = `#graphql
  query AllagioOrder($id: ID!) {
    order(id: $id) {
      test
      createdAt
      displayFinancialStatus
      taxesIncluded
      subtotalPriceSet { shopMoney { amount currencyCode } }
      totalTaxSet { shopMoney { amount currencyCode } }
      shippingLines(first: 20, includeRemovals: true) {
        nodes { taxLines { priceSet { shopMoney { amount currencyCode } } } }
      }
      totalRefundedSet { shopMoney { amount currencyCode } }
      totalRefundedShippingSet { shopMoney { amount currencyCode } }
      refunds(first: 50) {
        refundShippingLines(first: 10) {
          nodes { taxAmountSet { shopMoney { amount currencyCode } } }
        }
      }
      customerJourneySummary {
        ready
        firstVisit { landingPage occurredAt }
        lastVisit { landingPage occurredAt }
        moments(first: 100, reverse: true) {
          nodes { ... on CustomerVisit { landingPage occurredAt } }
        }
      }
    }
  }`;

export const REF_PARAM = "via";
const CLICK_ID = /^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/;
const COUNTED_STATUSES = new Set(["PAID", "PARTIALLY_REFUNDED", "REFUNDED"]);

export function isCounted(order: ShopifyOrder): boolean {
  return !order.test && COUNTED_STATUSES.has(order.displayFinancialStatus ?? "");
}

export function clickIds(order: ShopifyOrder): string[] {
  const journey = order.customerJourneySummary;
  if (!journey) return [];
  const visits = [...(journey.moments?.nodes ?? []), journey.lastVisit, journey.firstVisit]
    .filter((visit): visit is Required<Visit> => Boolean(visit?.landingPage && visit.occurredAt))
    .sort((a, b) => Date.parse(b.occurredAt) - Date.parse(a.occurredAt));
  const ids = visits.map(({ landingPage }) => clickId(landingPage!)).filter((id) => id !== null);
  return [...new Set(ids)];
}

function clickId(landingPage: string): string | null {
  if (!URL.canParse(landingPage)) return null;
  const value = new URL(landingPage).searchParams.get(REF_PARAM) ?? "";
  return CLICK_ID.test(value) ? value : null;
}

export function goodsAmounts(order: ShopifyOrder) {
  const minor = (money: Money | null) => toMinor(money?.shopMoney.amount ?? "0");
  const sum = (amounts: Money[]) => amounts.reduce((total, amount) => total + minor(amount), 0);
  const shippingTax = sum(order.shippingLines.nodes.flatMap(({ taxLines }) => taxLines.map(({ priceSet }) => priceSet)));
  const goodsTax = Math.max(0, minor(order.totalTaxSet) - shippingTax);
  const subtotal = minor(order.subtotalPriceSet);
  const net = order.taxesIncluded ? subtotal - goodsTax : subtotal;
  const paid = net + goodsTax;
  const refundedShippingTax = sum(
    order.refunds.flatMap(({ refundShippingLines }) => refundShippingLines.nodes.map(({ taxAmountSet }) => taxAmountSet)),
  );
  const refundedShipping = minor(order.totalRefundedShippingSet) + (order.taxesIncluded ? 0 : refundedShippingTax);
  const refunded = Math.min(paid, Math.max(0, minor(order.totalRefundedSet) - refundedShipping));
  return {
    currency: order.totalRefundedSet.shopMoney.currencyCode,
    net,
    refundedNet: paid > 0 ? Math.round((net * refunded) / paid) : 0,
  };
}
