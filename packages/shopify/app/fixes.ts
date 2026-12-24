import type { FixHint } from "./allagio.server.ts";

const EXPLANATIONS: Record<string, string> = {
  site_reachable: "The product page does not open for visitors. Remove the shop password and check that the product is on your Online Store.",
  ref_param_survives: "A redirect removes the creator's click number from the address. Check the redirects of your shop and theme.",
  pricing_page: "The product page does not show a price that can be read without running scripts.",
  docs_present: "Write a longer product description, so that creators know what they recommend.",
  privacy_policy: "Add a link to your privacy policy in the shop footer.",
  terms: "Add a link to your terms of service in the shop footer.",
};

export function explainFix({ check, evidence, fix }: Pick<FixHint, "check" | "evidence" | "fix">): string {
  return EXPLANATIONS[check] ?? fix ?? evidence;
}
