import { SignInNeeded } from "./connection.server.ts";
import { db, transaction } from "./db.server.ts";
import { pauseAll } from "./listings.server.ts";

const SHOP_TABLES = ["allagio_connections", "allagio_connect_requests", "allagio_order_jobs"];

export async function markUninstalled(shop: string): Promise<void> {
  await deleteRows(shop, ["allagio_connect_requests", "allagio_order_jobs"]);
  await db.query("UPDATE allagio_connections SET uninstalled=TRUE WHERE shop=$1", [shop]);
}

export async function closeUninstalledShops(): Promise<void> {
  const { rows } = await db.query<{ shop: string }>("SELECT shop FROM allagio_connections WHERE uninstalled");
  for (const { shop } of rows) {
    try {
      await pauseAll(shop);
    } catch (error) {
      console.error(`listings not paused after uninstall shop=${shop}`, error);
      if (!(error instanceof SignInNeeded)) continue;
    }
    await db.query("DELETE FROM allagio_connections WHERE shop=$1 AND uninstalled", [shop]);
  }
}

export async function eraseShop(shop: string): Promise<void> {
  await deleteRows(shop, [...SHOP_TABLES, "allagio_listings"]);
}

export async function forgetOrders(shop: string, orderIds: (number | string)[]): Promise<void> {
  await db.query("DELETE FROM allagio_order_jobs WHERE shop=$1 AND order_id = ANY($2::bigint[])", [shop, orderIds]);
}

async function deleteRows(shop: string, tables: string[]): Promise<void> {
  await transaction(async (client) => {
    for (const table of tables) await client.query(`DELETE FROM ${table} WHERE shop=$1`, [shop]);
  });
}
