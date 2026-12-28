import type { Config } from "@react-router/dev/config";

const { SHOPIFY_APP_URL } = process.env;

export default {
  allowedActionOrigins: SHOPIFY_APP_URL ? [new URL(SHOPIFY_APP_URL).host] : [],
} satisfies Config;
