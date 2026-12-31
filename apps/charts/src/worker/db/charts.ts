import type { ChartItem, ChartKind, ChartResult, IngestMode, Status } from "../../shared/types";
import { hash, MiB } from "../http";

export interface Target {
  source_id: string;
  chart_id: ChartKind;
  category: string;
}
interface Current extends Target {
  status: Status;
  ingest_mode: IngestMode;
  items_json: string;
  item_count: number;
  last_success_at: string | null;
  last_attempt_at: string;
  fetched_at: string | null;
  backoff_until: string | null;
  error_message: string | null;
  consecutive_failures: number;
  http_status: number | null;
}

export const success = (status: Status) => status === "ok" || status === "cover_degraded";
export function unpack(row: Pick<Current, "items_json">): ChartItem[] {
  return JSON.parse(row.items_json);
}
export async function saveResult(
  db: D1Database,
  target: Target,
  mode: IngestMode,
  attempt: ChartResult,
  started: number,
  minimum: number,
) {
  const { source_id, chart_id, category } = target;
  let outcome = attempt;
  if (success(outcome.status) && outcome.items.length < minimum) {
    outcome = { ...attempt, status: "no_items", error_message: `有效书目不足 ${minimum} 条` };
  }
  const body = JSON.stringify(outcome.items);
  if (new TextEncoder().encode(body).length > MiB)
    outcome = { ...attempt, status: "error", error_message: "规范化榜单超过大小限制" };
  const valid = success(outcome.status);
  const digest = valid ? await hash(body) : null;
  const finished = new Date();
  const start = new Date(started).toISOString();
  const now = finished.toISOString();
  const duration = finished.valueOf() - started;
  const reason = outcome.error_message ?? null;
  const http = outcome.http_status ?? null;
  const size = outcome.items.length;
  // D1 batch + triggers keep LKG, history and the cache revision in one transaction.
  // An older scheduled request may finish after a newer push. Never roll it back.
  const current = db
    .prepare(
      `INSERT INTO chart_current
    (source_id,chart_id,category,status,ingest_mode,items_json,item_count,content_hash,fetched_at,
     last_attempt_at,last_success_at,consecutive_failures,backoff_until,http_status,duration_ms,error_message,meta_json)
    VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
    ON CONFLICT(source_id,chart_id,category) DO UPDATE SET
      status=excluded.status,ingest_mode=excluded.ingest_mode,
      last_attempt_at=excluded.last_attempt_at,http_status=excluded.http_status,
      duration_ms=excluded.duration_ms,error_message=excluded.error_message,meta_json=excluded.meta_json,
      ${
        valid
          ? `items_json=excluded.items_json,item_count=excluded.item_count,content_hash=excluded.content_hash,
        fetched_at=excluded.fetched_at,last_success_at=excluded.last_success_at,
        consecutive_failures=0,backoff_until=NULL`
          : `consecutive_failures=consecutive_failures+1,
        backoff_until=strftime('%Y-%m-%dT%H:%M:%fZ',excluded.last_attempt_at,
          '+' || min(86400,900 << min(consecutive_failures,7)) || ' seconds')`
      }
    WHERE chart_current.last_attempt_at IS NULL OR excluded.last_attempt_at>=chart_current.last_attempt_at`,
    )
    .bind(
      source_id,
      chart_id,
      category,
      outcome.status,
      mode,
      valid ? body : "[]",
      valid ? size : 0,
      digest,
      valid ? now : null,
      start,
      valid ? now : null,
      valid ? 0 : 1,
      valid ? null : new Date(started + 900000).toISOString(),
      http,
      duration,
      reason,
      JSON.stringify({ minimum }),
    );
  const log = db
    .prepare(
      `INSERT INTO scrape_runs
    (source_id,chart_id,category,ingest_mode,status,item_count,http_status,duration_ms,error_message,started_at,finished_at)
    VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
    )
    .bind(
      source_id,
      chart_id,
      category,
      mode,
      outcome.status,
      size,
      http,
      duration,
      reason,
      start,
      now,
    );
  const [saved] = await db.batch([current, log]);
  return {
    ...target,
    status: outcome.status,
    item_count: size,
    error_message: reason,
    applied: saved.meta.changes > 0,
  };
}

export async function readCharts(
  db: D1Database,
  chart: ChartKind,
  category: string,
  ids: string[],
) {
  if (!ids.length) return [];
  const { results } = await db
    .prepare(
      `SELECT * FROM chart_current WHERE chart_id=? AND category IN ('',?)
      AND source_id IN (SELECT value FROM json_each(?)) ORDER BY category DESC`,
    )
    .bind(chart, category, JSON.stringify(ids))
    .all<Current>();
  return results;
}
export async function statuses(db: D1Database) {
  const [charts, runs] = await db.batch([
    db.prepare(`SELECT source_id,chart_id,category,ingest_mode,status,item_count,last_attempt_at,last_success_at,
      consecutive_failures,backoff_until,http_status,duration_ms,error_message FROM chart_current ORDER BY source_id,chart_id,category`),
    db.prepare("SELECT * FROM scrape_runs ORDER BY id DESC LIMIT 50"),
  ]);
  return { charts: charts.results, recent_runs: runs.results };
}
