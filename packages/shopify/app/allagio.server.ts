import { config } from "./config.server.ts";

const TIMEOUT_MS = 20_000;
const ASSESS_TIMEOUT_MS = 90_000;
const UNREACHABLE = 503;

export class AllagioError extends Error {
  constructor(
    readonly status: number,
    message: string,
    readonly body: Record<string, unknown> = {},
    options?: ErrorOptions,
  ) {
    super(message, options);
    this.name = "AllagioError";
  }

  get isOutage(): boolean {
    return this.status >= 500;
  }
}

export type FixHint = { check: string; status: "fail" | "warn"; evidence: string; fix?: string };
export type Offer = { id: string; product_id: string; status: "draft" | "submitted" | "listed" | "paused" | "retired" };
export type OfferTerms = {
  commission_value: number;
  commission_currency: string;
  cookie_duration_days: number;
  refund_window_days: number;
  landing_url: string;
  ref_param: string;
};
export type OfferEarnings = {
  offer_id: string;
  clicks: number;
  sales: number;
  refunds: number;
  revenue: number;
  commission: number;
  currency: string;
  mode: string;
};
export type ProductDetails = {
  name: string;
  tagline: string;
  website_url: string;
  docs_url: string;
  pricing_url: string;
  product_type: "other";
  pricing: { kind: "fixed" | "from"; amount_minor: number; currency: string; source_url: string; checked_at: string };
};
export type SaleReport = {
  click_id: string;
  event_id: string;
  object_id: string;
  amount_minor: number;
  currency: string;
  occurred_at: string;
};
export type RefundReport = { event_id: string; object_id: string; amount_refunded_minor: number; currency: string };

export type ShopFacts = {
  price: string;
  description: string;
  privacy_policy_url?: string;
  terms_url?: string;
};

export async function requestAllagio<T>(path: string, init: RequestInit = {}, timeout = TIMEOUT_MS): Promise<T> {
  const response = await fetch(config.allagioUrl + path, { ...init, signal: AbortSignal.timeout(timeout) }).catch(
    (cause: unknown) => {
      throw new AllagioError(UNREACHABLE, "Allagio did not answer. Please try again in a few minutes.", {}, { cause });
    },
  );
  const body = (await response.json().catch(() => ({}))) as Record<string, unknown>;
  if (!response.ok) {
    throw new AllagioError(response.status, String(body.error ?? `Allagio answered ${response.status}`), body);
  }
  return body as T;
}

export class AllagioClient {
  constructor(readonly accessToken: string) {}

  createProduct(details: ProductDetails) {
    return this.send<{ id: string }>("POST", "/products", details);
  }

  updateProduct(id: string, details: ProductDetails) {
    return this.send<{ id: string }>("PATCH", `/products/${id}`, details);
  }

  assess(productId: string, checkoutUrl: string, refParam: string, shopFacts: ShopFacts) {
    return this.send<{ readiness_status: string; fix_hints: FixHint[] }>(
      "POST",
      `/products/${productId}/assess`,
      { checkout_url: checkoutUrl, ref_param: refParam, shop_facts: shopFacts },
      ASSESS_TIMEOUT_MS,
    );
  }

  createOffer(productId: string, terms: OfferTerms) {
    return this.send<Offer>("POST", "/offers", {
      product_id: productId,
      commission_type: "percentage",
      pause_on_disconnect: true,
      ...terms,
    });
  }

  updateOffer(id: string, change: Partial<OfferTerms> | { status: Offer["status"] } | { pause_on_disconnect: true }) {
    return this.send<Offer>("PATCH", `/offers/${id}`, change);
  }

  submitOffer(id: string) {
    return this.send<{ status: string }>("POST", `/offers/${id}/submit`);
  }

  async offers() {
    return (await this.send<{ offers: Offer[] }>("GET", "/offers")).offers;
  }

  async earnings() {
    return (await this.send<{ offers: OfferEarnings[] }>("GET", "/earnings")).offers;
  }

  reportSale(sale: SaleReport) {
    return this.send<{ status: string }>("POST", "/sales", sale);
  }

  reportRefund(refund: RefundReport) {
    return this.send<{ status: string }>("POST", "/refunds", refund);
  }

  private send<T>(method: string, path: string, body?: unknown, timeout?: number) {
    return requestAllagio<T>(
      `/v1/maker${path}`,
      {
        method,
        headers: { Authorization: `Bearer ${this.accessToken}`, "Content-Type": "application/json" },
        body: body === undefined ? undefined : JSON.stringify(body),
      },
      timeout,
    );
  }
}
