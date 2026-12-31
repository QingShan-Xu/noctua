import { Channels, ChartKinds, isChart, Regions } from "../shared/taxonomy";
import type { ChartKind, ExternalSource, Platform } from "../shared/types";
import { adapters, builtin } from "./adapters";
import {
  failure,
  image,
  link,
  list,
  makeItems,
  num,
  result,
  rows,
  str,
  type Row,
} from "./adapters/base";
import { configured } from "./db/external";
import { fetchText, MiB, publicUrl, UpstreamError } from "./http";

export type Bindings = Env & { ADMIN_TOKEN?: string; NYT_API_KEY?: string };
export interface Source {
  platform: Platform;
  config?: ExternalSource;
}

function dictionary(value: unknown): Record<string, string> {
  if (value == null) return {};
  if (typeof value !== "object" || Array.isArray(value)) throw new Error("invalid map");
  const entries = Object.entries(value);
  if (
    entries.length > 64 ||
    entries.some(([k, v]) => !/^[a-z0-9_-]+$/i.test(k) || typeof v !== "string" || v.length > 2048)
  )
    throw new Error("invalid entry");
  return Object.fromEntries(entries);
}

function feedUrl(config: ExternalSource, chart: ChartKind) {
  const path = config.charts[chart] || config.feed_url;
  if (!path) return null;
  return publicUrl(link(path, config.base_url || config.feed_url || undefined));
}

// Accept both {popular: "/books"} and ["popular"] with a shared feed_url.
export function parseConfig(raw: Row): ExternalSource {
  const { id, kind, target_source_id, base_url, feed_url } = raw;
  if (
    typeof id !== "string" ||
    !/^[a-z0-9][a-z0-9_-]{0,63}$/.test(id) ||
    id === "unified" ||
    builtin(id)
  )
    throw new Error("invalid id");
  if (!["external_feed", "relay", "push"].includes(kind)) throw new Error("invalid kind");
  const target = builtin(target_source_id);
  if (kind === "relay" && (!target || !base_url)) throw new Error("invalid target");
  if ((base_url && !publicUrl(base_url)) || (feed_url && !publicUrl(feed_url)))
    throw new Error("invalid endpoint");
  const channel = raw.channel ?? target?.channels[0] ?? "publish";
  const region = raw.region ?? target?.region ?? "global";
  const weight = Number(raw.weight ?? target?.weight ?? 1);
  if (!Channels.includes(channel) || !Regions.includes(region) || !(weight >= 0.1 && weight <= 3))
    throw new Error("invalid metadata");
  const charts: ExternalSource["charts"] = {};
  const entries = raw.charts ?? (kind === "relay" ? target?.charts : ["popular"]);
  for (const [key, v] of Array.isArray(entries)
    ? entries.map((v) => [typeof v === "string" ? v : v.id, v])
    : Object.entries(entries)) {
    if (!isChart(key)) throw new Error("invalid chart");
    charts[key] =
      typeof v === "object" ? str(v.url ?? v.path, 2048) : Array.isArray(entries) ? "" : str(v, 2048);
  }
  if (!Object.keys(charts).length && kind !== "relay") throw new Error("missing charts");
  const headers = dictionary(raw.headers);
  for (const [name, value] of Object.entries(headers)) {
    if (
      /^(host|connection|content-length|transfer-encoding|proxy-.*|cf-.*)$/i.test(name) ||
      /[\r\n]/.test(value)
    )
      throw new Error("invalid header");
  }
  const config: ExternalSource = {
    id,
    kind,
    name: str(raw.name, 100) || id,
    description: str(raw.description),
    enabled: raw.enabled !== false && raw.enabled !== 0,
    channel,
    region,
    weight,
    charts,
    base_url,
    feed_url,
    field_map: dictionary(raw.field_map),
    headers,
    target_source_id: kind === "relay" ? target_source_id : undefined,
  };
  if (kind === "external_feed") {
    for (const chart of ChartKinds.filter((c) => c in charts)) {
      if (!feedUrl(config, chart)) throw new Error("missing feed URL");
    }
  }
  return config;
}

export async function loadSources(env: Bindings): Promise<Source[]> {
  const merged = new Map<string, ExternalSource>();
  let fromEnv: Row[] = [];
  try {
    fromEnv = rows(JSON.parse(env.EXTERNAL_SOURCES_JSON));
  } catch {
    console.error(JSON.stringify({ event: "invalid_external_sources_json" }));
  }
  for (const raw of [...fromEnv, ...(await configured(env.DB))]) {
    try {
      const config = parseConfig(raw);
      merged.set(config.id, config);
    } catch {
      console.error(JSON.stringify({ event: "invalid_source_config" }));
    }
  }
  const enabled = [...merged.values()].filter((s) => s.enabled);
  const sources: Source[] = adapters.map(({ fetch: _, ...platform }) => {
    const relay = enabled.find((s) => s.kind === "relay" && s.target_source_id === platform.id);
    return relay ? { platform: { ...platform, ingest_mode: "relay" }, config: relay } : { platform };
  });
  for (const config of enabled) {
    if (config.kind === "relay") continue;
    const { id, name, description, channel, region, weight, kind } = config;
    sources.push({
      config,
      platform: {
        id,
        name,
        description: description ?? "",
        channels: [channel],
        region,
        weight,
        charts: ChartKinds.filter((c) => c in config.charts),
        categories: [],
        ingest_mode: kind,
      },
    });
  }
  return sources;
}

function pathValue(value: unknown, path: string) {
  let curr = value;
  for (const key of path.split(".")) {
    if (!curr || typeof curr !== "object" || !Object.hasOwn(curr, key)) return undefined;
    curr = (curr as Row)[key];
  }
  return curr;
}
export function mapFeed(
  raw: unknown,
  platform: Platform,
  fields: Record<string, string> = {},
  url?: string,
) {
  const data = fields.items_path
    ? pathValue(raw, fields.items_path)
    : Array.isArray(raw)
      ? raw
      : (pathValue(raw, "items") ?? pathValue(raw, "books"));
  const books = rows(data)
    .slice(0, 200)
    .map((row) => {
      const entry = row._noctua ?? row;
      const item = fields.title ? row : (entry.primary ?? entry);
      const get = (key: string) => pathValue(item, fields[key] ?? key);
      return {
        title: str(get("title")),
        channel: get("channel") === "webnovel" ? ("webnovel" as const) : undefined,
        authors: list(get("authors") ?? get("author")),
        tags: list(get("tags")),
        book_url: /^weread:[\w-]+$/.test(str(get("book_url")))
          ? str(get("book_url"))
          : link(get("book_url") ?? get("url"), url),
        platform_url: link(get("platform_url"), url),
        cover_url: image(get("cover_url") ?? get("image"), url),
        description: str(get("description") ?? get("content_text"), 1500),
        isbn: str(get("isbn")),
        score: num(get("score")),
        metric_label: str(get("metric_label")),
        rank: num(!fields.rank && entry.primary ? entry.rank : get("rank")),
        rank_delta: num(get("rank_delta")),
        publisher: str(get("publisher")),
        publish_date: str(get("publish_date")),
        latest_chapter: str(get("latest_chapter")),
        word_count: str(get("word_count")),
        group_name: str(get("group_name")),
        cover_degraded: get("cover_degraded") === true,
        price: str(get("price")),
        comment_count: num(get("comment_count")),
        toc_url: link(get("toc_url"), url),
        download_url: link(get("download_url"), url),
        format: str(get("format")),
      };
    });
  if (/[\ue000-\uf8ff]/u.test(JSON.stringify(books)))
    throw new UpstreamError("obfuscated", "检测到字体混淆，请提供明文书目");
  return makeItems(platform, books);
}

export async function fetchFeed(source: Source, chart: ChartKind) {
  const { platform, config } = source;
  const url = config && feedUrl(config, chart);
  if (!url || !config) return failure(new Error("missing feed"));
  let httpStatus: number | undefined;
  try {
    const { text, status } = await fetchText(url.href, { maxBytes: MiB, headers: config.headers });
    httpStatus = status;
    if (!text.trim()) throw new UpstreamError("empty", "外部源内容为空", status);
    return result(mapFeed(JSON.parse(text), platform, config.field_map, url.href), status);
  } catch (e) {
    return failure(e, httpStatus);
  }
}
