import sponsoredComponents from "../../../affilio-wp/includes/sponsored-components.json";
import sponsoredData from "../../../affilio-wp/tests/fixtures/sponsored-data.json";
import ownerComponents from "./owner-components.json";
import { OWNER, SPONSORED } from "./surface";

export const sponsored = {
  version: "1.0",
  createSurface: {
    surfaceId: "letterfold-placement",
    catalogId: SPONSORED,
    components: sponsoredComponents,
    dataModel: sponsoredData,
  },
};

export const owner = {
  version: "1.0",
  createSurface: {
    surfaceId: "letterfold-approval",
    catalogId: OWNER,
    components: ownerComponents,
    dataModel: {
      offer_title: "Friday newsletter feature",
      maker_name: "Letterfold",
      disclosure_label: "Sponsored",
      placement_copy: sponsoredData.summary,
      max_liability: { amount_minor: 50000, currency: "USD" },
      verified_placements_90d: sponsoredData.verified_badge,
      owner_approval_url: "https://allagio.dev/owner/placements/" + sponsoredData.placement_id,
    },
  },
};
