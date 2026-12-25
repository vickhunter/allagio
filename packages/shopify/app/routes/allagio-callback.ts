import { type LoaderFunctionArgs, redirect } from "react-router";
import { config } from "../config.server.ts";
import { shopForState } from "../connection.server.ts";

export async function loader({ request }: LoaderFunctionArgs) {
  const query = new URL(request.url).searchParams;
  const shop = await shopForState(query.get("state") ?? "");
  if (!shop) {
    return new Response("This link has expired. Open the Allagio app in Shopify and connect again.", { status: 400 });
  }
  const back = new URLSearchParams({ state: query.get("state") ?? "", code: query.get("code") ?? "" });
  return redirect(`https://${shop}/admin/apps/${config.apiKey}/app/connected?${back}`);
}
