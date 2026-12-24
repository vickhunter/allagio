import type { ActionFunctionArgs } from "react-router";
import { eraseShop, forgetOrders } from "../shop-data.server.ts";
import { authenticate } from "../shopify.server.ts";

export async function action({ request }: ActionFunctionArgs) {
  const { shop, topic, payload } = await authenticate.webhook(request);
  if (topic === "CUSTOMERS_REDACT") await forgetOrders(shop, payload.orders_to_redact ?? []);
  if (topic === "SHOP_REDACT") await eraseShop(shop);
  return new Response();
}
