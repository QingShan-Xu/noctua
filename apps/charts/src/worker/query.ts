import { Channels, isChart, Regions } from "../shared/taxonomy";
import type {
  ChartKind,
  ChartResponse,
  UnifiedResponse,
  WallBoard,
  WallResponse,
} from "../shared/types";
import { readCharts, success, unpack } from "./db/charts";
import { clampWeight, fuseCharts, type Lane } from "./engine/fusion";
import type { Source } from "./external";

export class InvalidRequest extends Error {
  constructor(
    message: string,
    public status: 400 | 403 | 404 | 413 | 422 = 400,
  ) {
    super(message);
  }
}
function weightsFrom(raw?: string) {
  const weights = new Map<string, number>();
  if (!raw) return weights;
  try {
    const entries = raw.startsWith("{")
      ? Object.entries(JSON.parse(raw))
      : raw.split(",").map((pair) => pair.split(/[:=]/));
    for (const [id, value] of entries) {
      if (!id || !Number.isFinite(Number(value)) || Number(value) <= 0) throw new Error();
      weights.set(id, clampWeight(Number(value)));
    }
    return weights;
  } catch {
    throw new InvalidRequest("weights 需要 JSON 对象或 source:weight 列表");
  }
}
export async function queryChart(
  db: D1Database,
  sources: Source[],
  id: string,
  chart: ChartKind,
  q: Record<string, string>,
): Promise<ChartResponse | UnifiedResponse> {
  const unified = id === "unified";
  const limit = Number(q.limit ?? (unified ? 50 : 100));
  if (!isChart(chart) || !Number.isInteger(limit) || limit < 1 || limit > 100)
    throw new InvalidRequest("无效榜型或 limit，范围为 1–100");
  if (q.channel && !Channels.some((c) => c === q.channel)) throw new InvalidRequest("无效频道");
  if (q.region && ![...Regions, "us"].includes(q.region)) throw new InvalidRequest("无效地区");
  const category = q.category?.trim() ?? "";
  if (category.length > 64 || category.startsWith("@")) throw new InvalidRequest("无效分类");
  const ids = q.sources
    ?.split(",")
    .map((s) => s.trim())
    .filter(Boolean);
  const weights = weightsFrom(q.weights);
  // The wall's expanded Top 50 must use the same regional and sales fallbacks
  // as its preview. Legacy unified callers keep their original selection rules.
  if (unified && q.wall === "1" && !category && !q.sources && !q.weights) {
    const { boards, fetched_at, fused } = await wallRankings(db, sources, chart, q, 0);
    return {
      chart_id: chart,
      fetched_at,
      item_count: fused.length,
      items: fused.slice(0, limit),
      sources: boards.map((b) => b.platform.id),
    };
  }
  const selected = sources
    .map((s) => s.platform)
    .filter(
      (p) =>
        (unified ? !ids?.length || ids.includes(p.id) : p.id === id) &&
        p.charts.includes(chart) &&
        (!unified || q.international !== "1" || p.region !== "cn"),
    );
  if (!unified && !selected.length) throw new InvalidRequest("未知平台或平台不支持该榜型", 404);

  const appleVariant = q.region === "tw" || q.region === "jp" ? "@" + q.region : "";
  const records = await readCharts(
    db,
    chart,
    category,
    selected.map((p) => p.id),
  );
  if (appleVariant && selected.some((p) => p.id === "apple-books")) {
    records.unshift(
      ...(await readCharts(db, chart, appleVariant, ["apple-books"])).filter(
        (r) => r.category === appleVariant,
      ),
    );
  }
  const lanes: Lane[] = [];
  let fetched_at: string | null = null;
  for (const platform of selected) {
    const isApple = platform.id === "apple-books";
    const regionMatches =
      !q.region || q.region === platform.region || (isApple && (q.region === "us" || appleVariant));
    const variant = isApple ? appleVariant : category;
    const row =
      records.find((r) => r.source_id === platform.id && r.category === variant) ??
      (isApple && appleVariant
        ? undefined
        : records.find((r) => r.source_id === platform.id && !r.category));
    const items =
      row && regionMatches
        ? unpack(row).filter(
            (b) =>
              (!q.channel || b.channel === q.channel) &&
              (!category || row.category === category || b.tags.some((t) => t.includes(category))),
          )
        : [];
    if (!unified) {
      return {
        source_id: id,
        chart_id: chart,
        category,
        items: items.slice(0, limit),
        item_count: items.length,
        status: row?.status ?? "never_run",
        ingest_mode: row?.ingest_mode ?? platform.ingest_mode,
        stale: !!row?.item_count && !success(row.status),
        http_status: row?.http_status ?? undefined,
        error_message: row?.error_message ?? undefined,
        fetched_at: row?.fetched_at ?? null,
        last_success_at: row?.last_success_at ?? null,
        last_attempt_at: row?.last_attempt_at ?? null,
      };
    }
    if (!items.length) continue;
    if (row?.fetched_at && (!fetched_at || row.fetched_at > fetched_at))
      fetched_at = row.fetched_at;
    lanes.push({
      platform: { ...platform, weight: weights.get(platform.id) ?? platform.weight },
      items,
    });
  }
  const items = fuseCharts(lanes, chart);
  return {
    chart_id: chart,
    fetched_at,
    item_count: items.length,
    items: items.slice(0, limit),
    sources: lanes.map((l) => l.platform.id),
  };
}

// One chart read, including regional and sales fallbacks. Never count two
// variants of a platform as independent contributors to the same ranking.
export async function queryWall(
  db: D1Database,
  sources: Source[],
  q: Record<string, string>,
): Promise<WallResponse> {
  const chart = q.chart ?? "popular";
  const limit = Number(q.limit ?? 10);
  if (!isChart(chart)) throw new InvalidRequest("未知榜型");
  if (!Number.isInteger(limit) || limit < 1 || limit > 30)
    throw new InvalidRequest("无效 limit，范围为 1–30");
  const { boards, fetched_at, fused } = await wallRankings(db, sources, chart, q, limit);
  return {
    chart_id: chart,
    fetched_at,
    unified: fused.slice(0, 8),
    unified_total: fused.length,
    boards: boards.sort((a, b) => b.platform.weight - a.platform.weight),
  };
}

async function wallRankings(
  db: D1Database,
  sources: Source[],
  chart: ChartKind,
  q: Record<string, string>,
  limit: number,
) {
  if (q.channel !== undefined && !Channels.some((c) => c === q.channel))
    throw new InvalidRequest("无效频道");
  if (q.region !== undefined && !Regions.some((r) => r === q.region))
    throw new InvalidRequest("无效地区");

  const targets = sources.flatMap(({ platform: p }) => {
    if (!p.charts.includes(chart) || (q.international === "1" && p.region === "cn")) return [];
    if (q.channel && !p.channels.some((c) => c === q.channel)) return [];
    if (p.id === "apple-books" && (q.region === "jp" || q.region === "tw"))
      return [{ id: p.id, category: "@" + q.region }];
    if (q.region && q.region !== p.region) return [];
    const categories = [""];
    if (p.id === "apple-books" && !q.region) {
      categories.push("@jp");
      if (chart === "recommended") categories.push("@tw");
    }
    if (p.id === "qidian" && chart === "popular") categories.push("hotsales");
    return categories.map((category) => ({ id: p.id, category }));
  });
  const { results } = await db
    .prepare(
      `SELECT c.source_id,c.category,c.fetched_at,c.items_json
     FROM json_each(?) AS target JOIN chart_current AS c
       ON c.source_id=target.value->>'id' AND c.category=target.value->>'category'
     WHERE c.chart_id=? AND c.item_count>0
     ORDER BY target.key`,
    )
    .bind(JSON.stringify(targets), chart)
    .all<{
      source_id: string;
      category: string;
      fetched_at: string | null;
      items_json: string;
    }>();
  const platforms = new Map(sources.map(({ platform: p }) => [p.id, p]));
  const lanes: Lane[] = [];
  const boards: WallBoard[] = [];
  let fetched_at: string | null = null;
  for (const row of results) {
    const platform = platforms.get(row.source_id);
    if (!platform) continue;
    const items = unpack(row).filter((b) => !q.channel || b.channel === q.channel);
    if (!items.length) continue;
    platforms.delete(row.source_id);
    if (row.fetched_at && (!fetched_at || row.fetched_at > fetched_at)) fetched_at = row.fetched_at;
    lanes.push({ platform, items });
    boards.push({
      platform,
      chart_id: chart,
      variant:
        platform.id === "apple-books" ? row.category.slice(1) || "us" : row.category || undefined,
      fetched_at: row.fetched_at,
      item_count: items.length,
      items: items.slice(0, limit),
    });
  }
  return { boards, fetched_at, fused: fuseCharts(lanes, chart) };
}
