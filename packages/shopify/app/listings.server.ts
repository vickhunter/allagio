import { AllagioError, type AllagioClient, type FixHint, type Offer, type ProductDetails, type ShopFacts } from "./allagio.server.ts";
import { withAllagio } from "./connection.server.ts";
import { db } from "./db.server.ts";
import { SUPPORTED_CURRENCIES, toMinor } from "./money.ts";

const VISIT_DAYS = 30;
const TAGLINE_BYTES = 500;
const REF_PARAM = "ref";
export const MAX_REFUND_WINDOW_DAYS = 45;

export type Fix = Pick<FixHint, "check" | "evidence" | "fix">;
export type Terms = { commissionPercent: number; refundWindowDays: number };
export type Listing = {
  shopifyProductId: string;
  title: string;
  productId: string;
  offerId: string | null;
  commissionPercent: number;
  refundWindowDays: number;
  fixes: Fix[];
};
export type ShopifyProduct = {
  shop: {
    currencyCode: string;
    primaryDomain: { url: string };
    shopPolicies: { type: string; url: string }[];
  };
  product: {
    title: string;
    description: string;
    onlineStoreUrl: string | null;
    priceRangeV2: { minVariantPrice: { amount: string }; maxVariantPrice: { amount: string } };
  } | null;
};

export class ListingError extends Error {}

export const PRODUCT_QUERY = `#graphql
  query AllagioProduct($id: ID!) {
    shop { currencyCode primaryDomain { url } shopPolicies { type url } }
    product(id: $id) {
      title
      description(truncateAt: 1000)
      onlineStoreUrl
      priceRangeV2 { minVariantPrice { amount } maxVariantPrice { amount } }
    }
  }`;

export function parseTerms(form: FormData): Terms {
  const commissionPercent = Number(form.get("commission"));
  const refundWindowDays = Number(form.get("refundWindow"));
  if (!(commissionPercent >= 1 && commissionPercent <= 90)) {
    throw new ListingError("Choose a commission between 1% and 90%.");
  }
  if (!Number.isInteger(refundWindowDays) || refundWindowDays < 0 || refundWindowDays > MAX_REFUND_WINDOW_DAYS) {
    throw new ListingError(`Choose a refund window between 0 and ${MAX_REFUND_WINDOW_DAYS} days.`);
  }
  return { commissionPercent: Math.round(commissionPercent * 100) / 100, refundWindowDays };
}

export async function listings(shop: string): Promise<Listing[]> {
  const { rows } = await db.query("SELECT * FROM allagio_listings WHERE shop=$1 ORDER BY title", [shop]);
  return rows.map(toListing);
}

export async function findListing(shop: string, shopifyProductId: string): Promise<Listing | undefined> {
  const { rows } = await db.query("SELECT * FROM allagio_listings WHERE shop=$1 AND shopify_product_id=$2", [
    shop,
    shopifyProductId,
  ]);
  return rows[0] && toListing(rows[0]);
}

export async function listProduct(
  shop: string,
  shopifyProductId: string,
  source: ShopifyProduct,
  terms: Terms,
): Promise<Listing> {
  const details = productDetails(source);
  return withAllagio(shop, async (allagio) => {
    const existing = await findListing(shop, shopifyProductId);
    const offer = existing?.offerId ? await currentOffer(allagio, existing.offerId) : undefined;
    if (offer && offer.status !== "draft") throw new ListingError("This product is already listed.");

    const saved = await saveProduct(allagio, existing?.productId, details);
    const listing: Listing = {
      shopifyProductId,
      title: details.name,
      productId: saved.id,
      offerId: offer?.id ?? null,
      ...terms,
      fixes: [],
    };
    await save(shop, listing);

    const checkoutUrl = new URL("/cart", source.shop.primaryDomain.url).href;
    const { readiness_status, fix_hints } = await allagio.assess(saved.id, checkoutUrl, REF_PARAM, shopFacts(source, details));
    if (readiness_status !== "ready") {
      listing.fixes = fix_hints.filter(({ status }) => status === "fail");
      await save(shop, listing);
      return listing;
    }

    const offerTerms = {
      commission_value: terms.commissionPercent,
      commission_currency: source.shop.currencyCode,
      cookie_duration_days: VISIT_DAYS,
      refund_window_days: terms.refundWindowDays,
      landing_url: visitAddress(details.website_url),
      ref_param: REF_PARAM,
    };
    const draft = offer
      ? await allagio.updateOffer(offer.id, offerTerms)
      : await allagio.createOffer(saved.id, offerTerms);
    listing.offerId = draft.id;
    await save(shop, listing);
    await allagio.submitOffer(draft.id);
    return listing;
  });
}

export async function changeStatus(shop: string, shopifyProductId: string, status: "listed" | "paused" | "retired") {
  const listing = await findListing(shop, shopifyProductId);
  if (!listing?.offerId) throw new ListingError("This product is not listed.");
  await withAllagio(shop, (allagio) => allagio.updateOffer(listing.offerId!, { status }));
}

export async function pauseAll(shop: string): Promise<void> {
  const offerIds = new Set((await listings(shop)).map(({ offerId }) => offerId));
  await withAllagio(shop, async (allagio) => {
    const listed = (await allagio.offers()).filter(({ id, status }) => offerIds.has(id) && status === "listed");
    await Promise.all(listed.map(({ id }) => allagio.updateOffer(id, { status: "paused" })));
  });
}

export async function tieListingsToConnection(shop: string): Promise<void> {
  const offerIds = new Set((await listings(shop)).map(({ offerId }) => offerId));
  if (offerIds.size === 0) return;
  await withAllagio(shop, async (allagio) => {
    const known = (await allagio.offers()).filter(({ id }) => offerIds.has(id));
    await Promise.all(known.map(({ id }) => allagio.updateOffer(id, { pause_on_disconnect: true })));
  });
}

async function saveProduct(allagio: AllagioClient, id: string | undefined, details: ProductDetails) {
  if (!id) return allagio.createProduct(details);
  try {
    return await allagio.updateProduct(id, details);
  } catch (error) {
    if (error instanceof AllagioError && error.status === 404) return allagio.createProduct(details);
    throw error;
  }
}

async function currentOffer(allagio: AllagioClient, offerId: string): Promise<Offer | undefined> {
  const offer = (await allagio.offers()).find(({ id }) => id === offerId);
  return offer?.status === "retired" ? undefined : offer;
}

function productDetails({ shop, product }: ShopifyProduct): ProductDetails {
  if (!product) throw new ListingError("This product no longer exists in your shop.");
  if (!product.onlineStoreUrl) throw new ListingError("Publish this product to your Online Store first, and remove the password page of your store if it has one.");
  if (!SUPPORTED_CURRENCIES.includes(shop.currencyCode)) {
    throw new ListingError("Allagio can count sales in dollars, euros and pounds only for now.");
  }
  const { minVariantPrice, maxVariantPrice } = product.priceRangeV2;
  const url = product.onlineStoreUrl;
  return {
    name: product.title,
    tagline: firstBytes(product.description, TAGLINE_BYTES),
    website_url: url,
    docs_url: url,
    pricing_url: url,
    product_type: "other",
    pricing: {
      kind: minVariantPrice.amount === maxVariantPrice.amount ? "fixed" : "from",
      amount_minor: toMinor(minVariantPrice.amount),
      currency: shop.currencyCode,
      source_url: url,
      checked_at: new Date().toISOString(),
    },
  };
}

function visitAddress(productUrl: string): string {
  const url = new URL(productUrl);
  url.searchParams.set("utm_source", "allagio");
  url.searchParams.set("utm_medium", "affiliate");
  return url.href;
}

function shopFacts({ shop }: ShopifyProduct, { tagline, pricing }: ProductDetails): ShopFacts {
  const policy = (type: string) => shop.shopPolicies.find((candidate) => candidate.type === type)?.url;
  return {
    price: `${pricing.amount_minor / 100} ${pricing.currency}`,
    description: tagline,
    privacy_policy_url: policy("PRIVACY_POLICY"),
    terms_url: policy("TERMS_OF_SERVICE"),
  };
}

function firstBytes(text: string, bytes: number): string {
  return new TextDecoder().decode(Buffer.from(text).subarray(0, bytes), { stream: true });
}

async function save(shop: string, listing: Listing): Promise<void> {
  await db.query(
    `INSERT INTO allagio_listings
       (shop, shopify_product_id, title, product_id, offer_id, commission_percent, refund_window_days, fixes)
     VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
     ON CONFLICT (shop, shopify_product_id) DO UPDATE SET title=EXCLUDED.title, product_id=EXCLUDED.product_id,
       offer_id=EXCLUDED.offer_id, commission_percent=EXCLUDED.commission_percent,
       refund_window_days=EXCLUDED.refund_window_days, fixes=EXCLUDED.fixes`,
    [
      shop,
      listing.shopifyProductId,
      listing.title,
      listing.productId,
      listing.offerId,
      listing.commissionPercent,
      listing.refundWindowDays,
      JSON.stringify(listing.fixes),
    ],
  );
}

function toListing(row: Record<string, any>): Listing {
  return {
    shopifyProductId: row.shopify_product_id,
    title: row.title,
    productId: row.product_id,
    offerId: row.offer_id,
    commissionPercent: Number(row.commission_percent),
    refundWindowDays: row.refund_window_days,
    fixes: row.fixes,
  };
}

export function listingMessage(error: unknown): string {
  if (error instanceof ListingError) return error.message;
  if (error instanceof AllagioError) return String(error.body.message ?? error.message);
  throw error;
}
