import { type HeadersFunction, type LoaderFunctionArgs, useLoaderData } from "react-router";
import { boundary } from "@shopify/shopify-app-react-router/server";
import { AllagioError } from "../allagio.server.ts";
import { connectionState, SignInNeeded, withAllagio } from "../connection.server.ts";
import { orderQueue } from "../jobs.server.ts";
import { listings } from "../listings.server.ts";
import { formatMoney } from "../money.ts";
import { OutageBanner } from "../outage-banner.tsx";
import { authenticate } from "../shopify.server.ts";

export async function loader({ request }: LoaderFunctionArgs) {
  const { session, redirect } = await authenticate.admin(request);
  const { shop } = session;
  if ((await connectionState(shop)) === "none") throw redirect("/app");
  return { ...(await loadSales(shop)), queue: await orderQueue(shop) };
}

async function loadSales(shop: string) {
  const titles = new Map((await listings(shop)).map(({ productId, title }) => [productId, title]));
  try {
    const [offers, earnings] = await withAllagio(shop, (allagio) =>
      Promise.all([allagio.offers(), allagio.earnings()]),
    );
    const products = new Map(offers.map(({ id, product_id }) => [id, product_id]));
    const rows = earnings.flatMap((row) => {
      const title = titles.get(products.get(row.offer_id) ?? "");
      return title ? [{ ...row, title }] : [];
    });
    return { state: "ready" as const, rows };
  } catch (error) {
    if (error instanceof SignInNeeded) return { state: "signed_out" as const, rows: [] };
    if (error instanceof AllagioError && error.isOutage) return { state: "outage" as const, rows: [] };
    throw error;
  }
}

export default function Sales() {
  const { queue, rows, state } = useLoaderData<typeof loader>();
  return (
    <s-page heading="Sales">
      {state === "outage" && <OutageBanner />}
      {state === "signed_out" && (
        <s-banner tone="warning" heading="Sign in to Allagio to see your sales">
          <s-button slot="secondary-actions" href="/app">
            Go to sign in
          </s-button>
        </s-banner>
      )}
      {queue.problems.length > 0 && (
        <s-banner tone="critical" heading="Some orders could not be sent to Allagio">
          <s-unordered-list>
            {queue.problems.map(({ orderId, problem }) => (
              <s-list-item key={orderId}>
                <s-link href={`shopify://admin/orders/${orderId}`}>Order {orderId}</s-link>: {problem}
              </s-list-item>
            ))}
          </s-unordered-list>
        </s-banner>
      )}
      <s-section heading="From creators' links" padding={rows.length > 0 ? "none" : "base"}>
        {rows.length > 0 ? (
          <s-table>
            <s-table-header-row>
              <s-table-header listSlot="primary">Product</s-table-header>
              <s-table-header format="numeric">Visits</s-table-header>
              <s-table-header format="numeric">Sales</s-table-header>
              <s-table-header format="numeric">Refunds</s-table-header>
              <s-table-header format="currency">Revenue</s-table-header>
              <s-table-header format="currency">Commission</s-table-header>
            </s-table-header-row>
            <s-table-body>
              {rows.map((row) => (
                <s-table-row key={`${row.offer_id}:${row.currency}:${row.mode}`}>
                  <s-table-cell>{row.title}</s-table-cell>
                  <s-table-cell>{row.clicks}</s-table-cell>
                  <s-table-cell>{row.sales}</s-table-cell>
                  <s-table-cell>{row.refunds}</s-table-cell>
                  <s-table-cell>{formatMoney(row.revenue, row.currency)}</s-table-cell>
                  <s-table-cell>{formatMoney(row.commission, row.currency)}</s-table-cell>
                </s-table-row>
              ))}
            </s-table-body>
          </s-table>
        ) : (
          <s-paragraph>
            {state === "ready"
              ? "No sales yet. They appear here after a creator's link brings a buyer."
              : "Your sales can't be shown right now."}
          </s-paragraph>
        )}
      </s-section>
      <s-section heading="How sales are counted">
        <s-paragraph>
          A paid order counts when Shopify saw the buyer arrive through a creator's link in the 30 days before. Test
          orders and orders without such a visit are ignored. You pay creators directly, after the refund window.
        </s-paragraph>
        {queue.waiting > 0 && (
          <s-paragraph>
            Orders being checked now: {queue.waiting}. Shopify needs about 15 minutes to show where a buyer came from.
          </s-paragraph>
        )}
      </s-section>
    </s-page>
  );
}

export const headers: HeadersFunction = (args) => boundary.headers(args);
