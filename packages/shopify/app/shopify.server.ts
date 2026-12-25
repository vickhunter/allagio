import "@shopify/shopify-app-react-router/adapters/node";
import { ApiVersion, AppDistribution, shopifyApp } from "@shopify/shopify-app-react-router/server";
import { PostgreSQLSessionStorage } from "@shopify/shopify-app-session-storage-postgresql";
import { config } from "./config.server.ts";
import { ORDER_QUERY, type ShopifyOrder } from "./order.ts";

const shopify = shopifyApp({
  apiKey: config.apiKey,
  apiSecretKey: config.apiSecret,
  apiVersion: ApiVersion.October26,
  scopes: config.scopes,
  appUrl: config.appUrl,
  authPathPrefix: "/auth",
  sessionStorage: new PostgreSQLSessionStorage(config.databaseUrl),
  distribution: AppDistribution.AppStore,
  future: { expiringOfflineAccessTokens: true },
});

export const { addDocumentResponseHeaders, authenticate, login, sessionStorage, unauthenticated } = shopify;

export async function fetchOrder(shop: string, orderId: string): Promise<ShopifyOrder | null> {
  const { admin } = await unauthenticated.admin(shop);
  const response = await admin.graphql(ORDER_QUERY, { variables: { id: `gid://shopify/Order/${orderId}` } });
  const { data } = (await response.json()) as { data: { order: ShopifyOrder | null } };
  return data.order;
}
