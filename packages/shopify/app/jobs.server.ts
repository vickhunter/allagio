import { AllagioError } from "./allagio.server.ts";
import { renewIdleConnections, SignInNeeded, withAllagio } from "./connection.server.ts";
import { db } from "./db.server.ts";
import type { ShopifyOrder } from "./order.ts";
import { orderCode } from "./secrets.server.ts";
import { closeUninstalledShops } from "./shop-data.server.ts";
import { syncOrder } from "./sync.server.ts";

const BATCH = 20;
const POLL_MS = 15_000;
const RETRYABLE_CLIENT_ERRORS = new Set([404, 408, 429]);

type Job = { shop: string; order_id: string; revision: number; attempts: number };
type FetchOrder = (shop: string, orderId: string) => Promise<ShopifyOrder | null>;

export async function queueOrder(shop: string, orderId: number | string): Promise<void> {
  await db.query(
    `INSERT INTO allagio_order_jobs (shop, order_id)
     SELECT $1, $2 WHERE EXISTS (SELECT 1 FROM allagio_listings WHERE shop=$1)
     ON CONFLICT (shop, order_id) DO UPDATE
     SET revision=allagio_order_jobs.revision+1, attempts=0, created_at=NOW(), next_attempt_at=NOW(), problem=NULL`,
    [shop, orderId],
  );
}

export async function orderQueue(shop: string) {
  const { rows } = await db.query<{ order_id: string; problem: string | null }>(
    "SELECT order_id, problem FROM allagio_order_jobs WHERE shop=$1 ORDER BY created_at",
    [shop],
  );
  return {
    waiting: rows.filter(({ problem }) => !problem).length,
    problems: rows.flatMap(({ order_id, problem }) => (problem ? [{ orderId: order_id, problem }] : [])),
  };
}

export async function processDueOrders(fetchOrder: FetchOrder): Promise<number> {
  await db.query(
    `UPDATE allagio_order_jobs SET problem='Not sent within 30 days'
     WHERE problem IS NULL AND created_at < NOW() - INTERVAL '30 days'`,
  );
  await db.query("DELETE FROM allagio_order_jobs WHERE created_at < NOW() - INTERVAL '90 days'");
  const { rows } = await db.query<Job>(
    `UPDATE allagio_order_jobs SET attempts=attempts+1, next_attempt_at=NOW() + INTERVAL '5 minutes'
     WHERE (shop, order_id) IN (
       SELECT j.shop, j.order_id FROM allagio_order_jobs j
       JOIN allagio_connections c ON c.shop=j.shop AND NOT c.needs_sign_in
       WHERE j.problem IS NULL AND j.next_attempt_at <= NOW()
       ORDER BY j.next_attempt_at LIMIT $1 FOR UPDATE OF j SKIP LOCKED)
     RETURNING shop, order_id, revision, attempts`,
    [BATCH],
  );
  await Promise.all(rows.map((job) => processOrder(job, fetchOrder)));
  return rows.length;
}

async function processOrder(job: Job, fetchOrder: FetchOrder): Promise<void> {
  try {
    const order = await fetchOrder(job.shop, job.order_id);
    const result = await withAllagio(job.shop, (allagio) => syncOrder(orderCode(job.shop, job.order_id), order, allagio));
    await (result === "not_ready" ? retryLater(job) : finish(job));
  } catch (error) {
    if (error instanceof SignInNeeded) return;
    if (error instanceof AllagioError && isPermanent(error)) return reportProblem(job, error.message);
    console.error(`order sync failed shop=${job.shop} attempt=${job.attempts}`, error);
    await retryLater(job);
  }
}

function isPermanent({ status }: AllagioError): boolean {
  return status >= 400 && status < 500 && !RETRYABLE_CLIENT_ERRORS.has(status);
}

async function finish({ shop, order_id, revision }: Job): Promise<void> {
  const { rowCount } = await db.query(
    "DELETE FROM allagio_order_jobs WHERE shop=$1 AND order_id=$2 AND revision=$3",
    [shop, order_id, revision],
  );
  if (!rowCount) {
    await db.query("UPDATE allagio_order_jobs SET next_attempt_at=NOW() WHERE shop=$1 AND order_id=$2", [shop, order_id]);
  }
}

async function retryLater({ shop, order_id, revision, attempts }: Job): Promise<void> {
  await db.query(
    `UPDATE allagio_order_jobs SET next_attempt_at=NOW() + LEAST(POWER(2, $4::int), 360) * INTERVAL '1 minute'
     WHERE shop=$1 AND order_id=$2 AND revision=$3`,
    [shop, order_id, revision, Math.min(attempts, 10)],
  );
}

async function reportProblem({ shop, order_id, revision }: Job, problem: string): Promise<void> {
  await db.query("UPDATE allagio_order_jobs SET problem=$4 WHERE shop=$1 AND order_id=$2 AND revision=$3", [
    shop,
    order_id,
    revision,
    problem,
  ]);
}

export function startOrderWorker(fetchOrder: FetchOrder): void {
  const poll = async () => {
    try {
      await closeUninstalledShops();
      await renewIdleConnections();
      await processDueOrders(fetchOrder);
    } catch (error) {
      console.error("order worker failed", error);
    }
    setTimeout(poll, POLL_MS).unref();
  };
  setTimeout(poll, POLL_MS).unref();
}
