import type { ActionFunctionArgs } from "react-router";
import { markUninstalled } from "../shop-data.server.ts";
import { authenticate } from "../shopify.server.ts";

export async function action({ request }: ActionFunctionArgs) {
  const { shop } = await authenticate.webhook(request);
  await markUninstalled(shop);
  return new Response();
}
