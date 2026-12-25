import { randomBytes } from "node:crypto";

export const ALLAGIO_PORT = 18_099;

Object.assign(process.env, {
  SHOPIFY_API_KEY: "test-key",
  SHOPIFY_API_SECRET: "test-secret",
  SHOPIFY_APP_URL: "https://app.example.com",
  ALLAGIO_URL: `http://127.0.0.1:${ALLAGIO_PORT}`,
  DATABASE_URL: process.env.TEST_DATABASE_URL ?? "postgresql://affilio:password@localhost:5433/shopify_test",
  TOKEN_ENCRYPTION_KEY: randomBytes(32).toString("base64"),
});
