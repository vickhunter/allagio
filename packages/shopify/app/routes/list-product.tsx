import { useState } from "react";
import {
  type ActionFunctionArgs,
  Form,
  type HeadersFunction,
  type LoaderFunctionArgs,
  useActionData,
  useLoaderData,
  useNavigation,
} from "react-router";
import { useAppBridge } from "@shopify/app-bridge-react";
import { boundary } from "@shopify/shopify-app-react-router/server";
import { connectionState, SignInNeeded } from "../connection.server.ts";
import { explainFix } from "../fixes.ts";
import {
  findListing,
  type Fix,
  listingMessage,
  listProduct,
  MAX_REFUND_WINDOW_DAYS,
  parseTerms,
  PRODUCT_QUERY,
  type ShopifyProduct,
} from "../listings.server.ts";
import { authenticate } from "../shopify.server.ts";

const PRODUCT_ID = /^gid:\/\/shopify\/Product\/\d+$/;

export async function loader({ request }: LoaderFunctionArgs) {
  const { session, redirect } = await authenticate.admin(request);
  if ((await connectionState(session.shop)) !== "connected") throw redirect("/app");
  const product = new URL(request.url).searchParams.get("product");
  return { maxRefundWindow: MAX_REFUND_WINDOW_DAYS, listing: product ? await findListing(session.shop, product) : undefined };
}

export async function action({ request }: ActionFunctionArgs) {
  const { admin, session, redirect } = await authenticate.admin(request);
  const form = await request.formData();
  const productId = String(form.get("product"));
  if (!PRODUCT_ID.test(productId)) return { error: "Choose a product first.", fixes: [] as Fix[] };
  try {
    const terms = parseTerms(form);
    const response = await admin.graphql(PRODUCT_QUERY, { variables: { id: productId } });
    const { data } = (await response.json()) as { data: ShopifyProduct };
    const { fixes } = await listProduct(session.shop, productId, data, terms);
    if (fixes.length > 0) return { error: null, fixes };
  } catch (error) {
    if (error instanceof SignInNeeded) return redirect("/app");
    return { error: listingMessage(error), fixes: [] as Fix[] };
  }
  return redirect("/app");
}

export default function ListProduct() {
  const { listing, maxRefundWindow } = useLoaderData<typeof loader>();
  const result = useActionData<typeof action>();
  const saving = useNavigation().state !== "idle";
  const shopify = useAppBridge();
  const [product, setProduct] = useState(listing && { id: listing.shopifyProductId, title: listing.title });
  const fixes = result ? result.fixes : (listing?.fixes ?? []);

  const chooseProduct = async () => {
    const selection = await shopify.resourcePicker({
      type: "product",
      action: "select",
      multiple: false,
      filter: { variants: false, draft: false, archived: false },
    });
    const picked = selection?.[0];
    if (picked) setProduct({ id: picked.id, title: picked.title });
  };

  return (
    <s-page heading="List a product">
      {result?.error && (
        <s-banner tone="critical" heading="The product was not listed">
          {result.error}
        </s-banner>
      )}
      {fixes.length > 0 && (
        <s-banner tone="warning" heading="Fix this first, then list again">
          <s-unordered-list>
            {fixes.map((fix) => (
              <s-list-item key={fix.check}>{explainFix(fix)}</s-list-item>
            ))}
          </s-unordered-list>
        </s-banner>
      )}
      <Form method="post">
        <s-section heading="Product and terms">
          <s-stack gap="base">
            <s-stack direction="inline" gap="base" alignItems="center">
              <s-text type="strong">{product?.title ?? "No product chosen"}</s-text>
              <s-button onClick={chooseProduct}>{product ? "Change" : "Choose product"}</s-button>
            </s-stack>
            <input type="hidden" name="product" value={product?.id ?? ""} />
            <s-number-field
              label="Commission"
              name="commission"
              suffix="%"
              min={1}
              max={90}
              step={0.5}
              required
              value={listing ? String(listing.commissionPercent) : ""}
              details="Part of each order you pay the creator, after discounts and before tax and shipping. It covers the whole order."
            />
            <s-number-field
              label="Refund window"
              name="refundWindow"
              suffix="days"
              min={0}
              max={maxRefundWindow}
              step={1}
              required
              value={String(listing?.refundWindowDays ?? 30)}
              details="Commission is due after this many days. A refund before then lowers it."
            />
            <s-paragraph>
              The last creator whose link brought the buyer in the 30 days before the order earns the commission.
            </s-paragraph>
            <s-button type="submit" variant="primary" {...(saving && { loading: true })}>
              List product
            </s-button>
          </s-stack>
        </s-section>
      </Form>
    </s-page>
  );
}

export const headers: HeadersFunction = (args) => boundary.headers(args);
