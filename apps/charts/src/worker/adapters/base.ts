import type { ChartItem, ChartKind, ChartResult, Platform } from "../../shared/types";
import { fetchText, type ReadOptions, UpstreamError } from "../http";
import { isbn13 } from "../engine/fusion";

export interface FetchOptions {
  relayBaseUrl?: string;
  customHeaders?: Record<string, string>;
  category?: string;
  region?: string;
  slug?: string;
  nytKey?: string;
}
export interface ChartAdapter extends Platform {
  fetch(chart: ChartKind, options?: FetchOptions): Promise<ChartResult>;
}

// External wire formats are untrusted. Project their fields through makeItems before use.
export type Row = Record<string, any>;
export type Book = Partial<Omit<ChartItem, "source_id" | "source_name">>;
export const str = (v: unknown, limit = 512) =>
  typeof v === "string" || typeof v === "number"
    ? String(v).replace(/\s+/g, " ").trim().slice(0, limit)
    : "";
export const num = (v: unknown) => (str(v) && Number.isFinite(Number(v)) ? Number(v) : undefined);
export const rows = (v: unknown): Row[] =>
  Array.isArray(v) ? v.filter((r) => r && typeof r === "object") : [];
export const list = (v: unknown) =>
  (Array.isArray(v) ? v : str(v).split(/[/、,;，；]+/))
    .map((a) => str(a?.name ?? a, 120))
    .filter(Boolean)
    .slice(0, 12);
export const label = (...parts: unknown[]) => parts.filter(Boolean).join(" · ");
export function link(raw: unknown, base?: string) {
  if (!str(raw)) return "";
  try {
    const url = new URL(str(raw, 2048), base);
    if (/^https?:$/.test(url.protocol) && !url.username && !url.password) return url.href;
  } catch {
    /* invalid upstream link */
  }
  return "";
}
export const image = (src: unknown, base?: string) =>
  link(str(src).startsWith("//") ? "https:" + src : src, base).replace(/^http:/i, "https:");

export function makeItems(source: Platform, books: Book[]): ChartItem[] {
  const items: ChartItem[] = [];
  const seen = new Set<string>();
  for (const b of books) {
    const title = str(b.title);
    const platform_url = link(b.platform_url) || link(b.book_url);
    const book_url =
      link(b.book_url) || (/^weread:[\w-]+$/.test(b.book_url ?? "") ? b.book_url! : platform_url);
    const key = book_url || title + "|" + list(b.authors).join(",");
    if (!title || seen.has(key)) continue;
    seen.add(key);
    const rank = num(b.rank);
    items.push({
      source_id: source.id,
      source_name: source.name,
      title,
      book_url,
      platform_url,
      channel: b.channel && source.channels.includes(b.channel) ? b.channel : source.channels[0],
      region: b.region ?? source.region,
      rank: rank && Number.isSafeInteger(rank) && rank > 0 ? rank : items.length + 1,
      authors: list(b.authors),
      tags: [...new Set(list(b.tags))],
      isbn: isbn13(b.isbn),
      description: str(b.description, 1500),
      cover_url: link(b.cover_url),
      cover_degraded: !!b.cover_degraded,
      rank_delta: num(b.rank_delta),
      score: num(b.score),
      metric_label: str(b.metric_label),
      publisher: str(b.publisher),
      publish_date: str(b.publish_date, 64),
      group_name: str(b.group_name),
      latest_chapter: str(b.latest_chapter),
      word_count: str(b.word_count, 64),
      price: str(b.price, 64),
      comment_count: num(b.comment_count),
      toc_url: link(b.toc_url),
      download_url: link(b.download_url),
      format: str(b.format, 32),
    });
    if (items.length >= 100) break;
  }
  return items.sort((a, b) => a.rank - b.rank);
}
export function failure(err: unknown, http_status?: number): ChartResult {
  if (err instanceof UpstreamError)
    return {
      status: err.status,
      error_message: err.message,
      items: [],
      http_status: err.httpStatus ?? http_status,
    };
  let error_message = "上游请求或解析失败";
  if (err instanceof SyntaxError) error_message = "上游 JSON 解析失败";
  else if (err instanceof Error) {
    if (/timeout|abort/i.test(err.name)) error_message = "上游请求超时";
    else if (/TLS handshake|certificate/i.test(err.message))
      error_message = "上游 TLS 握手失败，请检查证书链或配置 Relay";
    else if (/Network connection failed/i.test(err.message)) error_message = "无法连接上游";
  }
  return { status: "error", items: [], http_status, error_message };
}
export function result(items: ChartItem[], http_status?: number): ChartResult {
  if (!items.length)
    return { status: "no_items", items, http_status, error_message: "未解析到有效书目" };
  return { status: items.some((b) => b.cover_degraded) ? "cover_degraded" : "ok", items, http_status };
}
interface Context extends FetchOptions {
  chart: ChartKind;
  base: string;
  text(path: string, opts?: ReadOptions): Promise<string>;
  json(path: string, opts?: ReadOptions): Promise<Row>;
}
export function adapter(
  def: Omit<Platform, "ingest_mode" | "categories"> & { base: string; categories?: string[] },
  load: (ctx: Context) => Promise<Book[]>,
): ChartAdapter {
  const { base: origin, ...meta } = def;
  const source: ChartAdapter = {
    categories: [],
    ...meta,
    ingest_mode: "direct",
    async fetch(chart, opts = {}) {
      if (!def.charts.includes(chart))
        return { status: "no_items", items: [], error_message: "平台无此榜型" };
      const base = (opts.relayBaseUrl || origin).replace(/\/+$/, "");
      let httpStatus: number | undefined;
      async function text(path: string, options: ReadOptions = {}) {
        const r = await fetchText(base + path, {
          ...options,
          headers: { "User-Agent": "Noctua-Charts/1.0", ...options.headers, ...opts.customHeaders },
        });
        httpStatus = r.status;
        if (!r.text.trim()) throw new UpstreamError("empty", "上游响应为空", r.status);
        return r.text;
      }
      try {
        const books = await load({
          ...opts,
          chart,
          base,
          text,
          json: async (path, options) => JSON.parse(await text(path, options)),
        });
        const items = makeItems(source, books);
        return result(items, httpStatus);
      } catch (err) {
        return failure(err, httpStatus);
      }
    },
  };
  return source;
}
