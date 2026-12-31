import type { ChartKind } from "../../shared/types";
import { builtin } from "../adapters";
import { saveResult, type Target } from "../db/charts";
import { fetchFeed, loadSources, type Bindings, type Source } from "../external";

export async function refresh(env: Bindings, source: Source, chart: ChartKind, category = "") {
  const { config, platform } = source;
  const target: Target = { source_id: platform.id, chart_id: chart, category };
  const started = Date.now();
  const external = platform.ingest_mode === "external_feed";
  const variant = platform.id === "apple-books" && category.startsWith("@");
  const outcome = external
    ? await fetchFeed(source, chart)
    : await builtin(platform.id)!.fetch(chart, {
        nytKey: env.NYT_API_KEY,
        relayBaseUrl: config?.base_url,
        customHeaders: config?.headers,
        category: variant ? "" : category,
        region: variant ? category.slice(1) : undefined,
        slug: category === "hotsales" ? category : undefined,
      });
  const minimum = external || (category && !variant) ? 1 : 3;
  return saveResult(env.DB, target, platform.ingest_mode, outcome, started, minimum);
}

const groups = [
  ["weread", "apple-books", "openlibrary", "douban"],
  ["qidian", "jjwxc", "dangdang", "syosetu", "fanqie"],
  ["goodreads", "ituring", "pragmatic", "nyt-books", "books-tw"],
];
const crons = ["0 */3 * * *", "20 */4 * * *", "40 */4 * * *"];

type Job = { source: Source; chart: ChartKind; category: string };

function scheduledJobs(sources: Source[], index: number) {
  const jobs: Job[] = [];
  for (const source of sources) {
    const { id, charts, ingest_mode, categories } = source.platform;
    if (ingest_mode === "push") continue;
    if (groups[index].includes(id) || (ingest_mode === "external_feed" && index === 0)) {
      for (const chart of charts) jobs.push({ source, chart, category: "" });
    }
    // Category endpoints expose one subject list, never duplicate it across chart kinds.
    if ((index === 1 && id === "weread") || (index === 2 && id === "openlibrary")) {
      for (const category of categories) jobs.push({ source, chart: "popular", category });
    }
    if (index === 0 && id === "apple-books") {
      for (const chart of charts) jobs.push({ source, chart, category: "@jp" });
      jobs.push({ source, chart: "recommended", category: "@tw" });
    }
    if (index === 1 && id === "qidian")
      jobs.push({ source, chart: "popular", category: "hotsales" });
  }
  return jobs;
}

export async function refreshBatch(
  env: Bindings,
  sources: Source[],
  { source, group = 0, force = false }: { source?: Source; group?: number; force?: boolean },
) {
  const jobs = source
    ? source.platform.charts.map((chart) => ({ source, chart, category: "" }))
    : scheduledJobs(sources, group);
  const blocked = force
    ? []
    : (
        await env.DB.prepare(
          "SELECT source_id,chart_id,category,backoff_until FROM chart_current WHERE backoff_until>?",
        )
          .bind(new Date().toISOString())
          .all<Target & { backoff_until: string }>()
      ).results;
  async function run({ source, chart, category }: Job) {
    const source_id = source.platform.id;
    const target = { source_id, chart_id: chart, category };
    const pending = blocked.find(
      (b) => b.source_id === source_id && b.chart_id === chart && b.category === category,
    );
    if (pending) return { ...pending, status: "skipped" as const };
    try {
      return await refresh(env, source, chart, category);
    } catch {
      console.error(JSON.stringify({ event: "scrape_failed", source_id, chart, category }));
      return { ...target, status: "error" as const, error_message: "刷新或保存失败", failed: true };
    }
  }
  const results: Awaited<ReturnType<typeof run>>[] = [];
  let next = 0;
  async function consume() {
    while (next < jobs.length) {
      const i = next++;
      results[i] = await run(jobs[i]);
    }
  }
  await Promise.all([consume(), consume(), consume()]);
  return results;
}

export async function schedule(env: Bindings, cron: string) {
  const index = crons.indexOf(cron);
  if (index === -1) throw new Error("Unknown cron");
  const results = await refreshBatch(env, await loadSources(env), { group: index });
  const skipped = results.filter((r) => r.status === "skipped").length;
  const errors = results.filter((r) => "failed" in r).length;
  const completed = results.length - skipped - errors;
  console.log(JSON.stringify({ event: "scheduled", cron, completed, skipped, errors }));
  if (errors) throw new Error("Failed to persist scheduled charts");
}
