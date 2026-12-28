import type { FixHint } from "./allagio.server.ts";

const EXPLANATIONS: Record<string, string> = {
  site_reachable: "The product page does not open for visitors. Remove the shop password and check that the product is on your Online Store.",
  ref_param_survives: "A redirect removes the creator's click number from the address. Check the redirects of your shop and theme.",
  pricing_page: "The product page does not show a price that can be read without running scripts.",
  docs_present: "Write a longer product description, so that creators know what they recommend.",
  privacy_policy: "Add a privacy policy in Shopify, under Settings, Policies.",
  terms: "Add terms of service in Shopify, under Settings, Policies.",
};

export function explainFix({ check, evidence, fix }: Pick<FixHint, "check" | "evidence" | "fix">): string {
  return EXPLANATIONS[check] ?? fix ?? evidence;
}
