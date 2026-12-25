import type { ActionFunctionArgs } from "react-router";
import { queueOrder } from "../jobs.server.ts";
import { authenticate } from "../shopify.server.ts";

export async function action({ request }: ActionFunctionArgs) {
  const { shop, topic, payload } = await authenticate.webhook(request);
  await queueOrder(shop, topic === "REFUNDS_CREATE" ? payload.order_id : payload.id);
  return new Response();
}
