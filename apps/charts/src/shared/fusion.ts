import { sify } from "chinese-conv";
import type { ChartItem, ChartKind, FusedBook, Platform } from "./types";

function checkDigit(base: string) {
  return (10 - ([...base].reduce((sum, d, i) => sum + Number(d) * (i % 2 ? 3 : 1), 0) % 10)) % 10;
}

export function isbn13(value: unknown, allowTen = true): string {
  const s = String(value ?? "")
    .replace(/^ISBN(?:-1[03])?:?\s*/i, "")
    .replace(/[-\s]/g, "")
    .toUpperCase();
  if (/^97[89]\d{10}$/.test(s) && checkDigit(s.slice(0, 12)) === Number(s[12])) return s;
  if (
    allowTen &&
    /^\d{9}[\dX]$/.test(s) &&
    [...s].reduce((n, d, i) => n + (d === "X" ? 10 : Number(d)) * (10 - i), 0) % 11 === 0
  ) {
    const base = "978" + s.slice(0, 9);
    return base + checkDigit(base);
  }
  return "";
}
const normalize = (s: string) =>
  sify(s.normalize("NFKC"))
    .toLowerCase()
    .replace(/[^\p{L}\p{N}]/gu, "")
    .slice(0, 128);
function keys(item: ChartItem) {
  let s = sify(item.title.trim());
  for (let i = 0; i < 3; i++) {
    s = s
      .replace(/^[《〈](.+)[》〉]$/, "$1")
      .replace(
        /\s*(?:[（(][^（）()]{0,20}(?:版|册|集|精装|平装|珍藏|典藏|纪念|插图|彩绘|修订|增订|全本|完结|畅销|译本)[^（）()]{0,8}[）)]|\[[^\]]{1,20}\])\s*$/,
        "",
      )
      .trim();
  }
  const title = normalize(s);
  const author = item.authors
    .map((a) =>
      normalize(
        a
          .trim()
          .replace(/^(?:[\[【(（][^\]】)）]{1,8}[\]】)）]\s*)+/, "")
          .replace(/(?:编著|原著|主编|编译|翻译|整理|绘著|著|编|译|绘)$/, ""),
      ),
    )
    .find(Boolean);
  const isbn = isbn13(item.isbn);
  const ta = title && author ? title + "|" + author : "";
  const names = [isbn, ta].filter(Boolean);
  return names.length ? names : [title ? "title:" + title : item.source_id + "|" + item.book_url];
}

export function clampWeight(w: number) {
  return !Number.isFinite(w) || w <= 0 ? 1 : Math.round(Math.min(3, Math.max(0.1, w)) * 100) / 100;
}
function richness(b: ChartItem) {
  return (
    (b.cover_url ? 4 : 0) +
    (b.description ? 3 : 0) +
    (b.format?.toLowerCase().includes("epub") ? 2 : 0) +
    Number(!!isbn13(b.isbn)) +
    Number(!!b.download_url) +
    Number(!!b.authors.length)
  );
}
function enrich(a: ChartItem, b: ChartItem) {
  const [dst, src] = richness(b) > richness(a) ? [{ ...b }, a] : [{ ...a }, b];
  if (src.cover_url && (!dst.cover_url || (dst.cover_degraded && !src.cover_degraded))) {
    dst.cover_url = src.cover_url;
    dst.cover_degraded = !!src.cover_degraded;
  }
  if (!isbn13(dst.isbn) && isbn13(src.isbn)) dst.isbn = isbn13(src.isbn);
  if (!dst.authors.length) dst.authors = src.authors;
  for (const field of [
    "description",
    "word_count",
    "publisher",
    "publish_date",
    "latest_chapter",
  ] as const)
    dst[field] ||= src[field];
  if (!dst.latest_chapter?.includes("★") && src.latest_chapter?.includes("★"))
    dst.latest_chapter = src.latest_chapter;
  dst.score ??= src.score;
  dst.tags = [...new Set([...dst.tags, ...src.tags])].slice(0, 6);
  return dst;
}
export interface Lane {
  platform: Platform;
  items: ChartItem[];
}
export function fuseCharts(lanes: Lane[], chart: ChartKind): FusedBook[] {
  // Resolve both aliases before scoring so a later ISBN can join two earlier groups.
  const groups = new Map<string, ChartItem[]>();
  const aliases = new Map<string, string>();
  const weights = new Map<string, number>();
  for (const { platform, items } of lanes) {
    if (!platform.charts.includes(chart)) continue;
    weights.set(platform.id, clampWeight(platform.weight));
    for (const item of items) {
      const names = keys(item);
      const existing = names.map((n) => aliases.get(n)).filter((s): s is string => !!s);
      const id = existing[0] ?? names[0];
      const group = groups.get(id) ?? [];
      for (const other of existing) {
        if (other === id) continue;
        for (const sibling of groups.get(other) ?? []) {
          group.push(sibling);
          for (const n of keys(sibling)) aliases.set(n, id);
        }
        groups.delete(other);
      }
      group.push(item);
      groups.set(id, group);
      for (const name of names) aliases.set(name, id);
    }
  }
  const out: FusedBook[] = [];
  for (const [id, group] of groups) {
    const editions = new Map<string, ChartItem>();
    const votes = new Map<string, FusedBook["chart_sources"][number]>();
    for (const item of group) {
      const { source_id, source_name, rank, region } = item;
      const edition = source_id + "\0" + item.book_url;
      const prev = editions.get(edition);
      if (!prev || richness(item) > richness(prev)) editions.set(edition, item);
      if (rank < (votes.get(source_id)?.rank ?? Infinity))
        votes.set(source_id, { source_id, source_name, rank, weight: weights.get(source_id)!, region });
    }
    const primary = group.reduce(enrich);
    const chart_sources = [...votes.values()].sort(
      (a, b) => b.weight - a.weight || a.rank - b.rank || a.source_id.localeCompare(b.source_id),
    );
    const score =
      chart_sources.reduce((n, v) => n + v.weight / (12 + v.rank), 0) * (1 + 0.25 * (votes.size - 1)) +
      0.0004 * richness(primary);
    out.push({
      key: isbn13(primary.isbn) || id,
      rank: 0,
      primary,
      sources: [...editions.values()],
      chart_sources,
      fusion_score: Math.round(score * 10000) / 10000,
    });
  }
  return out
    .sort(
      (a, b) =>
        b.fusion_score - a.fusion_score ||
        b.chart_sources.length - a.chart_sources.length ||
        richness(b.primary) - richness(a.primary),
    )
    .map((b, i) => ({ ...b, rank: i + 1 }));
}
