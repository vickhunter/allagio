import sponsoredComponents from "../../../affilio-wp/includes/sponsored-components.json";
import ownerComponents from "./owner-components.json";

export const SPONSORED = "a2ui://allagio/sponsored-placement/v1";
export const OWNER = "a2ui://allagio/owner-approval/v1";
export const MEDIA_TYPE = "application/a2ui+json";

export interface SponsoredData {
  disclosure_label: "Sponsored";
  headline: string;
  summary: string;
  cta_label: string;
  tracked_url: string;
  offer_id: string;
  placement_id: string;
  verified_badge?: number;
}

export interface OwnerData {
  disclosure_label: "Sponsored";
  offer_title: string;
  maker_name: string;
  placement_copy: string;
  max_liability: { amount_minor: number; currency: "USD" };
  verified_placements_90d: number;
  owner_approval_url: string;
}

type Surface =
  | { catalogId: typeof SPONSORED; data: SponsoredData }
  | { catalogId: typeof OWNER; data: OwnerData };

function record(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

// Match the closed catalog, including all bindings, child references and actions.
// Traversal is bounded by the trusted template even for cyclic input.
function matches(value: unknown, expected: unknown): boolean {
  if (Array.isArray(expected)) {
    return Array.isArray(value) && value.length === expected.length &&
      expected.every((item, index) => matches(value[index], item));
  }
  if (record(expected)) {
    return record(value) && Object.keys(value).length === Object.keys(expected).length &&
      Object.entries(expected).every(([key, item]) => Object.hasOwn(value, key) && matches(value[key], item));
  }
  return value === expected;
}

function text(value: unknown): value is string {
  return typeof value === "string" && value.trim() !== "" && new TextEncoder().encode(value).length <= 4000;
}

function id(value: unknown) {
  return typeof value === "string" && /^[a-zA-Z0-9_-]{1,128}$/.test(value);
}

function count(value: unknown) {
  return typeof value === "number" && Number.isSafeInteger(value) && value >= 0;
}

function trackedUrl(value: unknown) {
  if (typeof value !== "string" || !/^https?:\/\//i.test(value) || /[\s\\]/.test(value)) return false;
  try {
    const url = new URL(value);
    return !url.username && !url.password;
  } catch {
    return false;
  }
}

function sponsored(value: unknown): value is SponsoredData {
  if (!record(value)) return false;
  const verified = Object.hasOwn(value, "verified_badge");
  return Object.keys(value).length === (verified ? 8 : 7) && value.disclosure_label === "Sponsored" &&
    text(value.headline) && text(value.summary) && text(value.cta_label) &&
    id(value.offer_id) && id(value.placement_id) && trackedUrl(value.tracked_url) &&
    (!verified || count(value.verified_badge));
}

function owner(value: unknown): value is OwnerData {
  if (!record(value) || Object.keys(value).length !== 7) return false;
  const money = value.max_liability;
  return value.disclosure_label === "Sponsored" && text(value.offer_title) && text(value.maker_name) &&
    text(value.placement_copy) && count(value.verified_placements_90d) &&
    record(money) && Object.keys(money).length === 2 && money.currency === "USD" && count(money.amount_minor) &&
    typeof value.owner_approval_url === "string" &&
    /^https:\/\/allagio\.dev\/owner\/placements\/[a-f0-9-]{36}$/i.test(value.owner_approval_url);
}

export function parseSurface(message: unknown, mediaType = MEDIA_TYPE): Surface | null {
  if (mediaType !== MEDIA_TYPE) return null;
  if (typeof message === "string") {
    try {
      message = JSON.parse(message);
    } catch {
      return null;
    }
  }
  if (!record(message) || Object.keys(message).length !== 2 || message.version !== "1.0") return null;
  const surface = message.createSurface;
  if (!record(surface) || Object.keys(surface).length !== 4 || !id(surface.surfaceId)) return null;
  const { catalogId, components, dataModel } = surface;
  if (catalogId === SPONSORED && matches(components, sponsoredComponents) && sponsored(dataModel)) {
    return { catalogId, data: dataModel };
  }
  if (catalogId === OWNER && matches(components, ownerComponents) && owner(dataModel)) {
    return { catalogId, data: dataModel };
  }
  return null;
}
