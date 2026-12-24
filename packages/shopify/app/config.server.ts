function required(name: string): string {
  const value = process.env[name];
  if (!value) throw new Error(`${name} is not set`);
  return value;
}

export const config = {
  allagioUrl: (process.env.ALLAGIO_URL || "https://allagio.dev").replace(/\/+$/, ""),
  apiKey: required("SHOPIFY_API_KEY"),
  apiSecret: required("SHOPIFY_API_SECRET"),
  appUrl: required("SHOPIFY_APP_URL").replace(/\/+$/, ""),
  databaseUrl: required("DATABASE_URL"),
  scopes: (process.env.SCOPES || "read_products,read_orders").split(","),
  tokenKey: required("TOKEN_ENCRYPTION_KEY"),
};
