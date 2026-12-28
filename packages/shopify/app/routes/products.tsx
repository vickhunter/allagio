import {
  type ActionFunctionArgs,
  type HeadersFunction,
  type LoaderFunctionArgs,
  useFetcher,
  useLoaderData,
} from "react-router";
import { boundary } from "@shopify/shopify-app-react-router/server";
import { AllagioError, type Offer } from "../allagio.server.ts";
import { config } from "../config.server.ts";
import { connectionState, SignInNeeded, startConnection, withAllagio } from "../connection.server.ts";
import { changeStatus, type Listing, listingMessage, listings } from "../listings.server.ts";
import { OutageBanner } from "../outage-banner.tsx";
import { authenticate } from "../shopify.server.ts";

const CHANGES = { pause: "paused", resume: "listed", stop: "retired" } as const;

export async function loader({ request }: LoaderFunctionArgs) {
  const { session } = await authenticate.admin(request);
  const { shop } = session;
  const query = new URL(request.url).searchParams;
  const rows = await listings(shop);
  const { offers, outage } = await loadOffers(shop);
  const connection = await connectionState(shop);
  const connectUrl = connection === "connected" ? null : await connectLink(shop);
  return {
    allagioUrl: config.allagioUrl,
    connection,
    connectUrl,
    outage: outage || (connection !== "connected" && !connectUrl),
    connectionFailed: query.get("connection") === "failed",
    listings: rows.map((listing) => ({ ...listing, status: offers.get(listing.offerId ?? "") ?? null })),
  };
}

async function connectLink(shop: string): Promise<string | null> {
  try {
    return await startConnection(shop);
  } catch (error) {
    if (error instanceof AllagioError && error.isOutage) return null;
    throw error;
  }
}

async function loadOffers(shop: string): Promise<{ offers: Map<string, Offer["status"]>; outage: boolean }> {
  try {
    const offers = await withAllagio(shop, (allagio) => allagio.offers());
    return { offers: new Map(offers.map(({ id, status }) => [id, status])), outage: false };
  } catch (error) {
    if (error instanceof SignInNeeded) return { offers: new Map(), outage: false };
    if (error instanceof AllagioError && error.isOutage) return { offers: new Map(), outage: true };
    throw error;
  }
}

export async function action({ request }: ActionFunctionArgs) {
  const { session } = await authenticate.admin(request);
  const form = await request.formData();
  const change = CHANGES[form.get("change") as keyof typeof CHANGES];
  if (!change) return { error: "Unknown change." };
  try {
    await changeStatus(session.shop, String(form.get("product")), change);
    return { error: null };
  } catch (error) {
    if (error instanceof SignInNeeded) return { error: error.message };
    return { error: listingMessage(error) };
  }
}

export default function Products() {
  const { allagioUrl, connection, connectUrl, connectionFailed, listings, outage } = useLoaderData<typeof loader>();
  return (
    <s-page heading="Allagio">
      {connection === "connected" && !outage && (
        <s-button slot="primary-action" variant="primary" href="/app/list">
          List a product
        </s-button>
      )}
      {outage && <OutageBanner />}
      {connectionFailed && connection !== "connected" && (
        <s-banner tone="critical" heading="Allagio was not connected">
          The link expired or access was refused. Please try again.
        </s-banner>
      )}
      {connection === "none" && connectUrl && <Connect connectUrl={connectUrl} allagioUrl={allagioUrl} />}
      {connection === "signed_out" && (
        <s-banner tone="warning" heading="Sign in to Allagio again">
          {listings.length > 0
            ? "Allagio paused your listings when the sign-in ended. New sales wait here and are sent after you sign in. Then resume the products you want creators to recommend."
            : "Then you can list your products."}
          {connectUrl && (
            <s-button slot="secondary-actions" href={connectUrl} target="_blank">
              Sign in
            </s-button>
          )}
        </s-banner>
      )}
      {listings.length > 0 && (
        <s-section heading="Your products" padding="none">
          <s-table>
            <s-table-header-row>
              <s-table-header listSlot="primary">Product</s-table-header>
              <s-table-header format="numeric">Commission</s-table-header>
              <s-table-header>Status</s-table-header>
              <s-table-header>Actions</s-table-header>
            </s-table-header-row>
            <s-table-body>
              {listings.map((listing) => (
                <ProductRow key={listing.shopifyProductId} listing={listing} canChange={connection === "connected" && !outage} />
              ))}
            </s-table-body>
          </s-table>
        </s-section>
      )}
      {connection === "connected" && !outage && listings.length === 0 && (
        <s-section heading="List your first product">
          <s-paragraph>
            Choose a product and the commission you pay. Creators' agents can then find it and suggest a mention.
          </s-paragraph>
        </s-section>
      )}
      {connection !== "none" && (
        <s-section heading="Proposals">
          <s-paragraph>
            Creators' proposals wait for you in Allagio. You choose there what your agent may accept.
          </s-paragraph>
          <s-button href={`${allagioUrl}/owner`} target="_blank">
            Open Allagio
          </s-button>
        </s-section>
      )}
    </s-page>
  );
}

function Connect({ connectUrl, allagioUrl }: { connectUrl: string; allagioUrl: string }) {
  return (
    <s-section heading="Creators recommend your products. You pay only after a sale.">
      <s-stack gap="base">
        <s-ordered-list>
          <s-list-item>Choose the products and the commission.</s-list-item>
          <s-list-item>Creators' agents find them and suggest a mention.</s-list-item>
          <s-list-item>You approve the deal and pay the creator directly.</s-list-item>
        </s-ordered-list>
        <s-paragraph>
          No sale, no commission. Trading mentions with another site is a separate deal: you make it in Allagio, and it
          involves no commission.
        </s-paragraph>
        <s-paragraph>
          Allagio is free. It receives the products you list, and for sales that came through a creator's link: a
          scrambled code for the order, its amount, currency, date and any refund. It never receives the order number, or
          your customers' names, emails or addresses.
        </s-paragraph>
        <s-button variant="primary" href={connectUrl} target="_blank">
          Connect Allagio
        </s-button>
        <s-paragraph color="subdued">
          By connecting you accept the{" "}
          <s-link href={`${allagioUrl}/terms`} target="_blank">
            terms
          </s-link>{" "}
          and{" "}
          <s-link href={`${allagioUrl}/privacy`} target="_blank">
            privacy notice
          </s-link>
          .
        </s-paragraph>
      </s-stack>
    </s-section>
  );
}

type Row = Listing & { status: Offer["status"] | null };

function ProductRow({ listing, canChange }: { listing: Row; canChange: boolean }) {
  const fetcher = useFetcher<typeof action>();
  const change = (name: keyof typeof CHANGES) =>
    fetcher.submit({ change: name, product: listing.shopifyProductId }, { method: "POST" });
  const editUrl = `/app/list?product=${encodeURIComponent(listing.shopifyProductId)}`;
  const modal = `stop-${listing.productId}`;
  const live = listing.status === "listed" || listing.status === "paused";
  const busy = fetcher.state !== "idle";

  return (
    <s-table-row>
      <s-table-cell>{listing.title}</s-table-cell>
      <s-table-cell>{listing.commissionPercent}%</s-table-cell>
      <s-table-cell>
        <Status listing={listing} known={canChange} />
        {fetcher.data?.error && <s-text tone="critical">{fetcher.data.error}</s-text>}
      </s-table-cell>
      <s-table-cell>
        {canChange && (
          <s-stack direction="inline" gap="small">
            {listing.status === "listed" && (
              <s-button {...(busy && { loading: true })} onClick={() => change("pause")}>
                Pause
              </s-button>
            )}
            {listing.status === "paused" && (
              <s-button {...(busy && { loading: true })} onClick={() => change("resume")}>
                Resume
              </s-button>
            )}
            {live && (
              <s-button tone="critical" commandFor={modal} command="--show">
                Stop
              </s-button>
            )}
            {!live && <s-button href={editUrl}>{listing.status === "retired" ? "List again" : "Finish listing"}</s-button>}
          </s-stack>
        )}
        <s-modal id={modal} heading={`Stop listing ${listing.title}?`}>
          <s-paragraph>
            Creators can no longer find this product, and visits from their links stop counting. You can list it again
            later with new terms.
          </s-paragraph>
          <s-button
            slot="primary-action"
            variant="primary"
            tone="critical"
            commandFor={modal}
            command="--hide"
            onClick={() => change("stop")}
          >
            Stop listing
          </s-button>
          <s-button slot="secondary-actions" commandFor={modal} command="--hide">
            Keep it
          </s-button>
        </s-modal>
      </s-table-cell>
    </s-table-row>
  );
}

function Status({ listing, known }: { listing: Row; known: boolean }) {
  if (listing.fixes.length > 0) return <s-badge tone="warning">Needs changes</s-badge>;
  switch (listing.status) {
    case "listed":
      return <s-badge tone="success">Listed</s-badge>;
    case "paused":
      return <s-badge>Paused</s-badge>;
    case "retired":
      return <s-badge>Stopped</s-badge>;
    case "submitted":
      return <s-badge tone="info">Waiting in Allagio</s-badge>;
    case "draft":
      return <s-badge tone="info">Not finished</s-badge>;
    default:
      return <s-badge>{known || !listing.offerId ? "Not finished" : "Unknown right now"}</s-badge>;
  }
}

export const headers: HeadersFunction = (args) => boundary.headers(args);
