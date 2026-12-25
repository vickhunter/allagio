import pg from "pg";
import { config } from "./config.server.ts";

export const db = new pg.Pool({ connectionString: config.databaseUrl, connectionTimeoutMillis: 10_000 });
db.on("error", (error) => console.error("idle database connection failed", error));

export async function transaction<T>(run: (client: pg.PoolClient) => Promise<T>): Promise<T> {
  const client = await db.connect();
  try {
    await client.query("BEGIN");
    const result = await run(client);
    await client.query("COMMIT");
    return result;
  } catch (error) {
    await client.query("ROLLBACK");
    throw error;
  } finally {
    client.release();
  }
}
