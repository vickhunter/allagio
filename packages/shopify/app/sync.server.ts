import { AllagioError, type AllagioClient } from "./allagio.server.ts";
import { clickIds, goodsAmounts, isCounted, type ShopifyOrder } from "./order.ts";

const UNKNOWN_CLICK = "sale was not found";

export type SyncResult = "sent" | "not_linked" | "not_ready";

export async function syncOrder(
  orderId: string,
  order: ShopifyOrder | null,
  allagio: Pick<AllagioClient, "reportSale" | "reportRefund">,
): Promise<SyncResult> {
  if (!order || !isCounted(order)) return "not_linked";
  if (order.customerJourneySummary && !order.customerJourneySummary.ready) return "not_ready";

  const { currency, net, refundedNet } = goodsAmounts(order);
  if (net <= 0) return "not_linked";

  const objectId = `shopify-order-${orderId}`;
  for (const clickId of clickIds(order)) {
    try {
      await allagio.reportSale({
        click_id: clickId,
        event_id: objectId,
        object_id: objectId,
        amount_minor: net,
        currency,
        occurred_at: order.createdAt,
      });
    } catch (error) {
      if (error instanceof AllagioError && error.status === 404 && error.message === UNKNOWN_CLICK) continue;
      throw error;
    }
    if (refundedNet > 0) {
      await allagio.reportRefund({
        event_id: `${objectId}-refunded-${refundedNet}`,
        object_id: objectId,
        amount_refunded_minor: refundedNet,
        currency,
      });
    }
    return "sent";
  }
  return "not_linked";
}
