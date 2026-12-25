import type { ActionFunctionArgs } from "react-router";
import { markUninstalled } from "../shop-data.server.ts";
import { authenticate, sessionStorage } from "../shopify.server.ts";

export async function action({ request }: ActionFunctionArgs) {
  const { shop } = await authenticate.webhook(request);
  await markUninstalled(shop);
  const sessions = await sessionStorage.findSessionsByShop(shop);
  await sessionStorage.deleteSessions(sessions.map(({ id }) => id));
  return new Response();
}
