import type { LoaderFunctionArgs } from "react-router";
import { AllagioError } from "../allagio.server.ts";
import { finishConnection } from "../connection.server.ts";
import { tieListingsToConnection } from "../listings.server.ts";
import { authenticate } from "../shopify.server.ts";

export async function loader({ request }: LoaderFunctionArgs) {
  const { session, redirect } = await authenticate.admin(request);
  const query = new URL(request.url).searchParams;
  const connected = await finishConnection(session.shop, query.get("state") ?? "", query.get("code") ?? "").catch(
    (error) => {
      if (error instanceof AllagioError) return false;
      throw error;
    },
  );
  if (connected) {
    await tieListingsToConnection(session.shop).catch((error) =>
      console.error(`listings not tied to the new connection shop=${session.shop}`, error),
    );
  }
  return redirect(connected ? "/app" : "/app?connection=failed");
}
