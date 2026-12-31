import { Hono, type MiddlewareHandler } from "hono";
import { cors } from "hono/cors";
import { ChartKinds, chartNames, isChart, StandardCategories } from "../shared/taxonomy";
import { failure, result, type Row } from "./adapters/base";
import { register } from "./db/external";
import { saveResult, statuses, success } from "./db/charts";
import { refresh, refreshBatch, schedule } from "./engine/scheduler";
import { loadSources, mapFeed, parseConfig, type Bindings, type Source } from "./external";
import { feed } from "./feeds";
import { authorized, hash, MiB, readBoundedBytes } from "./http";
import { coverProxy, preview } from "./proxy";
import { InvalidRequest, queryChart, queryWall } from "./query";

type AppBindings = { Bindings: Bindings; Variables: { sources: Source[] } };
const app = new Hono<AppBindings>();
async function payload(request: Request, max = MiB, optional = false): Promise<Row> {
  const bytes = await readBoundedBytes(request, max + 1);
  if (optional && !bytes.length) return {};
  if (bytes.length > max) throw new InvalidRequest("请求体过大", 413);
  try {
    const body = JSON.parse(new TextDecoder().decode(bytes));
    if (body && typeof body === "object") return body;
  } catch {
    /* use a generic error, never include input */
  }
  throw new InvalidRequest("需要有效 JSON");
}

app.onError((err, c) => {
  if (err instanceof InvalidRequest) return c.json({ error: err.message }, err.status);
  console.error(JSON.stringify({ event: "request_failed", method: c.req.method, type: err.name }));
  return c.json({ error: "请求处理失败" }, 500);
});
app.notFound((c) => c.json({ error: "未找到资源" }, 404));

app.use("*", async (c, next) => {
  await next();
  if (!c.res.headers.has("Cache-Control")) c.header("Cache-Control", "no-store");
});
app.use(
  "*",
  cors({
    origin: "*",
    allowMethods: ["GET", "HEAD", "POST", "PUT", "DELETE", "OPTIONS"],
    allowHeaders: ["Content-Type", "Authorization"],
    maxAge: 86400,
  }),
);
app.get("/health", (c) => c.json({ ok: true }));

const requireAdmin: MiddlewareHandler<AppBindings> = async (c, next) => {
  const token = c.env.ADMIN_TOKEN;
  if (!token?.trim()) return c.json({ error: "请先配置 ADMIN_TOKEN" }, 503);
  const provided = c.req.header("Authorization")?.match(/^Bearer ([^\s]+)$/i)?.[1] ?? "";
  if (!(await authorized(token, provided))) return c.json({ error: "鉴权失败" }, 401);
  await next();
};
app.use("/api/v1/admin/*", requireAdmin);
app.use("/api/v1/ingest/*", requireAdmin);

app.post("/api/v1/admin/external-sources", async (c) => {
  const body = await payload(c.req.raw, 65536);
  let config;
  try {
    config = parseConfig(body);
  } catch {
    throw new InvalidRequest("外部源配置无效");
  }
  await register(c.env.DB, config);
  return c.json({ id: config.id, kind: config.kind, enabled: config.enabled }, 201);
});
app.get("/api/v1/admin/external-sources", async (c) => {
  const data = await c.env.DB.prepare(
    "SELECT id,kind,name,description,target_source_id,channel,region,weight,enabled,created_at,updated_at FROM external_sources ORDER BY id",
  ).all();
  return c.json({ sources: data.results });
});
app.delete("/api/v1/admin/external-sources/:id", async (c) => {
  await c.env.DB.prepare("DELETE FROM external_sources WHERE id=?").bind(c.req.param("id")).run();
  return c.json({ ok: true });
});
function findSource(sources: Source[], id: string, chart: string) {
  const source = sources.find((s) => s.platform.id === id);
  if (!source || !isChart(chart) || !source.platform.charts.includes(chart))
    throw new InvalidRequest("未注册该平台或榜型", 404);
  return { source, chart };
}
app.post("/api/v1/admin/refresh", async (c) => {
  const body = await payload(c.req.raw, 4096, true);
  const { source_id, force } = body;
  if (
    Array.isArray(body) ||
    Object.keys(body).some((k) => k !== "source_id" && k !== "force") ||
    (source_id !== undefined && (typeof source_id !== "string" || !source_id.trim())) ||
    (force !== undefined && typeof force !== "boolean")
  )
    throw new InvalidRequest("无效的刷新参数");
  const sources = await loadSources(c.env);
  const source = sources.find((s) => s.platform.id === source_id);
  if (source_id && !source) throw new InvalidRequest("未注册该平台", 404);
  if (source?.platform.ingest_mode === "push") throw new InvalidRequest("推流源不执行抓取");
  return c.json(await refreshBatch(c.env, sources, { force, source }));
});
app.post("/api/v1/admin/refresh/:sourceId/:chartId", async (c) => {
  const { sourceId, chartId } = c.req.param();
  const { source, chart } = findSource(await loadSources(c.env), sourceId, chartId);
  if (source.platform.ingest_mode === "push") throw new InvalidRequest("推流源不执行抓取");
  const category = c.req.query("category") ?? "";
  const region = c.req.query("region");
  if (sourceId === "apple-books" && region) {
    if (!["us", "jp", "tw"].includes(region) || (region === "tw" && chart !== "recommended"))
      throw new InvalidRequest("该地区不支持此榜型");
    return c.json(await refresh(c.env, source, chart, region === "us" ? "" : "@" + region));
  }
  const subject =
    source.platform.categories.includes(category) && ["weread", "openlibrary"].includes(sourceId);
  const sales = sourceId === "qidian" && category === "hotsales";
  if (category && (chart !== "popular" || !(subject || sales)))
    throw new InvalidRequest("不支持该分类榜");
  return c.json(await refresh(c.env, source, chart, category));
});
app.post("/api/v1/ingest/:sourceId/:chartId", async (c) => {
  const started = Date.now();
  const { sourceId, chartId } = c.req.param();
  const { source, chart } = findSource(await loadSources(c.env), sourceId, chartId);
  const body = await payload(c.req.raw);
  const category = String(body.category ?? c.req.query("category") ?? "").trim();
  if (category.length > 64 || category.startsWith("@")) throw new InvalidRequest("无效分类");
  let outcome;
  try {
    outcome = result(mapFeed(body, source.platform, source.config?.field_map));
  } catch (e) {
    outcome = failure(e);
  }
  const saved = await saveResult(
    c.env.DB,
    { source_id: sourceId, chart_id: chart, category },
    "push",
    outcome,
    started,
    1,
  );
  return c.json(saved, success(saved.status) ? 200 : 422);
});
app.post("/api/v1/proxy/external-preview", async (c) => preview(await payload(c.req.raw, 32768)));

// Public endpoints only. The run sequence changes atomically with chart_current,
// invalidating every query/format variant, including cached empty responses.
app.use("*", async (c, next) => {
  if (!["GET", "HEAD"].includes(c.req.method)) return next();
  const cover = c.req.path === "/api/v1/cover";
  const key = new URL(c.req.url);
  if (!cover) {
    const [sources, revision] = await Promise.all([
      loadSources(c.env),
      c.env.DB.prepare("SELECT coalesce(max(id),0) AS rev FROM scrape_runs").first<number>("rev"),
    ]);
    c.set("sources", sources);
    key.searchParams.append(
      "__rev",
      revision + "-" + (await hash(JSON.stringify(sources.map((s) => s.platform)))),
    );
  }
  const request = new Request(key.href);
  const cache = caches.default;
  const cached = await cache.match(request);
  if (cached) return new Response(cached.body, cached);
  await next();
  if (c.res.status !== 200 || c.req.method === "HEAD") return;
  if (!cover) {
    const ttl = c.req.path === "/api/v1/status" ? 30 : Number(c.env.DEFAULT_CACHE_TTL) || 1800;
    c.header("Cache-Control", `public, max-age=0, must-revalidate, s-maxage=${ttl}`);
  }
  c.executionCtx.waitUntil(
    cache.put(request, c.res.clone()).catch(() => {
      console.error(JSON.stringify({ event: "cache_write_failed" }));
    }),
  );
});
app.get("/api/v1/cover", (c) => coverProxy(c.req.query("url") ?? ""));
app.get("/api/v1/platforms", (c) =>
  c.json({
    platforms: c.get("sources").map((s) => s.platform),
    charts: ChartKinds,
    categories: StandardCategories,
  }),
);
app.get("/api/v1/status", async (c) => c.json(await statuses(c.env.DB)));
app.get("/api/v1/charts/:sourceId/:chartId", async (c) => {
  const { sourceId, chartId } = c.req.param();
  if (!isChart(chartId)) throw new InvalidRequest("未知榜型", 404);
  return c.json(await queryChart(c.env.DB, c.get("sources"), sourceId, chartId, c.req.query()));
});
app.get("/api/v1/wall", async (c) =>
  c.json(await queryWall(c.env.DB, c.get("sources"), c.req.query())),
);
app.get("/api/v1/unified", async (c) => {
  const chart = c.req.query("chart") ?? "popular";
  if (!isChart(chart)) throw new InvalidRequest("未知榜型");
  return c.json(await queryChart(c.env.DB, c.get("sources"), "unified", chart, c.req.query()));
});
app.get("/feeds/:sourceId/:file", async (c) => {
  const { sourceId, file } = c.req.param();
  const [, chart, format] = file.match(/^([a-z]+)\.(json|xml)$/) ?? [];
  if (!isChart(chart)) throw new InvalidRequest("未知订阅源", 404);
  const sources = c.get("sources");
  const name = sources.find((s) => s.platform.id === sourceId)?.platform.name ?? "融合榜";
  return feed(
    await queryChart(c.env.DB, sources, sourceId, chart, c.req.query()),
    name,
    c.req.url,
    format,
  );
});
app.get("/api/v1/noctua/catalog", (c) => {
  const root = new URL(c.req.url).origin;
  const sources = c.get("sources").map(({ platform: p }) => ({
    ...p,
    chart_weight: p.weight,
    enabled: true,
    can_search: false,
    can_download: false,
    chart_only: true,
    charts: p.charts.map((id) => ({
      id,
      name: chartNames[id],
      url: `${root}/api/v1/charts/${p.id}/${id}`,
      json_feed: `${root}/feeds/${p.id}/${id}.json`,
      atom: `${root}/feeds/${p.id}/${id}.xml`,
    })),
  }));
  return c.json({
    version: 1,
    sources,
    categories: StandardCategories,
    unified: ChartKinds.map((id) => ({
      id,
      name: chartNames[id],
      url: `${root}/api/v1/unified?chart=${id}`,
      json_feed: `${root}/feeds/unified/${id}.json`,
      atom: `${root}/feeds/unified/${id}.xml`,
    })),
    configuration: {
      base_url: root + "/api/v1",
      chart: "popular",
      items_path: "items",
      primary_path: "primary",
      weights: { weread: 1, douban: 0.95 },
    },
  });
});

export default {
  fetch(request: Request, env: Env, ctx: ExecutionContext) {
    return app.fetch(request, env, ctx);
  },
  async scheduled(controller, env, ctx) {
    ctx.waitUntil(schedule(env, controller.cron));
  },
} satisfies ExportedHandler<Env>;
