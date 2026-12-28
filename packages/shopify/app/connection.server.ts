import { createHash, randomBytes } from "node:crypto";
import type { ClientBase, Pool } from "pg";
import { AllagioClient, AllagioError, requestAllagio } from "./allagio.server.ts";
import { config } from "./config.server.ts";
import { db, transaction } from "./db.server.ts";
import { decrypt, encrypt } from "./secrets.server.ts";

const EXPIRY_MARGIN_MS = 60_000;
const redirectUri = `${config.appUrl}/allagio/callback`;
const resource = `${config.allagioUrl}/mcp`;

type Database = Pool | ClientBase;
type Tokens = { access_token: string; refresh_token: string; expires_in: number };
export type ConnectionState = "none" | "connected" | "signed_out";

export class SignInNeeded extends Error {
  constructor() {
    super("Sign in to Allagio again");
    this.name = "SignInNeeded";
  }
}

export async function connectionState(shop: string): Promise<ConnectionState> {
  const { rows } = await db.query("SELECT needs_sign_in FROM allagio_connections WHERE shop=$1 AND NOT uninstalled", [shop]);
  if (!rows[0]) return "none";
  return rows[0].needs_sign_in ? "signed_out" : "connected";
}

async function clientId(database: Database): Promise<string> {
  const saved = await database.query("SELECT client_id FROM allagio_clients WHERE redirect_uri=$1", [redirectUri]);
  if (saved.rows[0]) return saved.rows[0].client_id;
  const created = await requestAllagio<{ client_id: string }>("/oauth/register", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ client_name: "Allagio for Shopify", redirect_uris: [redirectUri] }),
  });
  const { rows } = await database.query(
    `INSERT INTO allagio_clients (redirect_uri, client_id) VALUES ($1,$2)
     ON CONFLICT (redirect_uri) DO UPDATE SET redirect_uri=EXCLUDED.redirect_uri RETURNING client_id`,
    [redirectUri, created.client_id],
  );
  return rows[0].client_id;
}

export async function startConnection(shop: string): Promise<string> {
  const state = randomBytes(24).toString("base64url");
  const verifier = randomBytes(48).toString("base64url");
  const client = await clientId(db);
  await db.query("DELETE FROM allagio_connect_requests WHERE created_at < NOW() - INTERVAL '1 hour'");
  await db.query("INSERT INTO allagio_connect_requests (state, shop, verifier) VALUES ($1,$2,$3)", [state, shop, verifier]);
  const query = new URLSearchParams({
    response_type: "code",
    client_id: client,
    redirect_uri: redirectUri,
    resource,
    scope: "maker",
    state,
    code_challenge: createHash("sha256").update(verifier).digest("base64url"),
    code_challenge_method: "S256",
  });
  return `${config.allagioUrl}/oauth/authorize?${query}`;
}

export async function shopForState(state: string): Promise<string | undefined> {
  const { rows } = await db.query(
    "SELECT shop FROM allagio_connect_requests WHERE state=$1 AND created_at > NOW() - INTERVAL '1 hour'",
    [state],
  );
  return rows[0]?.shop;
}

export async function finishConnection(shop: string, state: string, code: string): Promise<boolean> {
  const finished = await transaction(async (client) => {
    const { rows } = await client.query(
      `DELETE FROM allagio_connect_requests
       WHERE state=$1 AND shop=$2 AND created_at > NOW() - INTERVAL '1 hour' RETURNING verifier`,
      [state, shop],
    );
    if (!rows[0]) return false;
    const tokens = await requestTokens(client, {
      grant_type: "authorization_code",
      code,
      redirect_uri: redirectUri,
      code_verifier: rows[0].verifier,
    });
    await client.query(
      `INSERT INTO allagio_connections (shop, access_token, refresh_token, expires_at) VALUES ($1,$2,$3,$4)
       ON CONFLICT (shop) DO UPDATE SET access_token=EXCLUDED.access_token, refresh_token=EXCLUDED.refresh_token,
         expires_at=EXCLUDED.expires_at, needs_sign_in=FALSE, uninstalled=FALSE, erase=FALSE`,
      [shop, ...sealed(shop, tokens)],
    );
    await client.query("UPDATE allagio_order_jobs SET next_attempt_at=NOW() WHERE shop=$1 AND problem IS NULL", [shop]);
    return true;
  });
  return finished || (await connectionState(shop)) === "connected";
}

export async function allagioFor(shop: string, refused?: string): Promise<AllagioClient> {
  const token = await transaction(async (client) => {
    const { rows } = await client.query("SELECT * FROM allagio_connections WHERE shop=$1 FOR UPDATE", [shop]);
    const connection = rows[0];
    if (!connection || connection.needs_sign_in) return null;
    const current = decrypt(connection.access_token, shop);
    const expired = connection.expires_at.getTime() - EXPIRY_MARGIN_MS <= Date.now();
    if (!expired && current !== refused) return current;
    try {
      const tokens = await requestTokens(client, {
        grant_type: "refresh_token",
        refresh_token: decrypt(connection.refresh_token, shop),
      });
      await client.query(
        "UPDATE allagio_connections SET access_token=$2, refresh_token=$3, expires_at=$4 WHERE shop=$1",
        [shop, ...sealed(shop, tokens)],
      );
      return tokens.access_token;
    } catch (error) {
      if (!(error instanceof AllagioError && error.message === "invalid_grant")) throw error;
      await client.query("UPDATE allagio_connections SET needs_sign_in=TRUE WHERE shop=$1", [shop]);
      return null;
    }
  });
  if (!token) throw new SignInNeeded();
  return new AllagioClient(token);
}

export async function closeConnection(shop: string): Promise<void> {
  await transaction(async (client) => {
    const { rows } = await client.query(
      "SELECT refresh_token, erase FROM allagio_connections WHERE shop=$1 AND uninstalled FOR UPDATE",
      [shop],
    );
    if (!rows[0]) return;
    await postForm(client, "/oauth/revoke", { token: decrypt(rows[0].refresh_token, shop) });
    await client.query("DELETE FROM allagio_connections WHERE shop=$1", [shop]);
    if (rows[0].erase) await client.query("DELETE FROM allagio_listings WHERE shop=$1", [shop]);
  });
}

export async function renewIdleConnections(): Promise<void> {
  const { rows } = await db.query<{ shop: string }>(
    `SELECT shop FROM allagio_connections
     WHERE NOT needs_sign_in AND NOT uninstalled AND expires_at < NOW() - INTERVAL '7 days' ORDER BY expires_at LIMIT 20`,
  );
  for (const { shop } of rows) {
    await allagioFor(shop).catch((error) => {
      if (!(error instanceof SignInNeeded)) console.error(`sign-in not renewed shop=${shop}`, error);
    });
  }
}

export async function withAllagio<T>(shop: string, run: (allagio: AllagioClient) => Promise<T>): Promise<T> {
  const allagio = await allagioFor(shop);
  try {
    return await run(allagio);
  } catch (error) {
    if (!isRefusedToken(error)) throw error;
  }
  try {
    return await run(await allagioFor(shop, allagio.accessToken));
  } catch (error) {
    if (!isRefusedToken(error)) throw error;
    await db.query("UPDATE allagio_connections SET needs_sign_in=TRUE WHERE shop=$1", [shop]);
    throw new SignInNeeded();
  }
}

function isRefusedToken(error: unknown): boolean {
  return error instanceof AllagioError && error.status === 401;
}

async function requestTokens(database: Database, fields: Record<string, string>): Promise<Tokens> {
  return postForm<Tokens>(database, "/oauth/token", { resource, ...fields });
}

async function postForm<T>(database: Database, path: string, fields: Record<string, string>): Promise<T> {
  return requestAllagio<T>(path, {
    method: "POST",
    headers: { "Content-Type": "application/x-www-form-urlencoded" },
    body: new URLSearchParams({ client_id: await clientId(database), ...fields }).toString(),
  });
}

function sealed(shop: string, tokens: Tokens): [string, string, Date] {
  return [
    encrypt(tokens.access_token, shop),
    encrypt(tokens.refresh_token, shop),
    new Date(Date.now() + tokens.expires_in * 1000),
  ];
}
