import { index, route, type RouteConfig } from "@react-router/dev/routes";

export default [
  index("routes/landing.tsx"),
  route("auth/*", "routes/auth.ts"),
  route("allagio/callback", "routes/allagio-callback.ts"),
  route("webhooks/app", "routes/webhooks-app.ts"),
  route("webhooks/orders", "routes/webhooks-orders.ts"),
  route("webhooks/privacy", "routes/webhooks-privacy.ts"),
  route("app", "routes/app.tsx", [
    index("routes/products.tsx"),
    route("list", "routes/list-product.tsx"),
    route("sales", "routes/sales.tsx"),
    route("connected", "routes/connected.ts"),
  ]),
] satisfies RouteConfig;
