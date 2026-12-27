import { createCipheriv, createDecipheriv, createHmac, randomBytes } from "node:crypto";
import { config } from "./config.server.ts";

const KEY_BYTES = 32;
const IV_BYTES = 12;
const TAG_BYTES = 16;

const key = Buffer.from(config.tokenKey, "base64");
if (key.length !== KEY_BYTES) {
  throw new Error("TOKEN_ENCRYPTION_KEY must be 32 bytes in base64. Create one with: openssl rand -base64 32");
}

export function orderCode(shop: string, orderId: string): string {
  return `shopify-${createHmac("sha256", key).update(`order:${shop}:${orderId}`).digest("hex")}`;
}

export function encrypt(plain: string, owner: string): string {
  const iv = randomBytes(IV_BYTES);
  const cipher = createCipheriv("aes-256-gcm", key, iv).setAAD(Buffer.from(owner));
  const body = Buffer.concat([cipher.update(plain, "utf8"), cipher.final()]);
  return Buffer.concat([iv, cipher.getAuthTag(), body]).toString("base64");
}

export function decrypt(sealed: string, owner: string): string {
  const raw = Buffer.from(sealed, "base64");
  const decipher = createDecipheriv("aes-256-gcm", key, raw.subarray(0, IV_BYTES))
    .setAAD(Buffer.from(owner))
    .setAuthTag(raw.subarray(IV_BYTES, IV_BYTES + TAG_BYTES));
  return Buffer.concat([decipher.update(raw.subarray(IV_BYTES + TAG_BYTES)), decipher.final()]).toString("utf8");
}
