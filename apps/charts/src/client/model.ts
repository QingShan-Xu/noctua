import { Channels, isChart, Regions, StandardCategories } from "../shared/taxonomy";
import type {
  Channel,
  ChartItem,
  ChartKind,
  ChartResponse,
  FusedBook,
  Platform,
  Region,
  UnifiedResponse,
  WallBoard,
} from "../shared/types";

export const regions = { cn: "中国大陆", global: "全球", jp: "日本", tw: "港台", us: "美国" };
export const channels = { publish: "出版图书", webnovel: "网络小说" };
export const api = "/api/v1";
export const filters = { "": "全部", publish: "出版", webnovel: "网文", international: "国际" };
export type Market = "us" | "jp" | "tw";
export interface Route {
  source: string;
  chart: ChartKind;
  channel: Channel | "international" | "";
  region: Region | "us" | "";
  category: string;
  q: string;
  book: string;
  sales: boolean;
  store: Market | "";
}
export type Navigate = (patch: Partial<Route>, replace?: boolean) => void;

export function parseRoute(search: string, platform?: Platform): Route {
  const params = new URLSearchParams(search);
  const pick = <T extends string>(key: string, choices: readonly T[], fallback: T) =>
    choices.find((v) => v === params.get(key)) ?? fallback;
  const source = params.get("source") ?? "";
  const requested = params.get("chart");
  const preferred = isChart(requested) ? requested : "popular";
  const region =
    source === "apple-books"
      ? pick("region", ["us", "tw", "jp"] as const, "us")
      : source && source !== "unified"
        ? ""
        : pick("region", Regions, "");
  const chart =
    source === "apple-books" && region === "tw"
      ? "recommended"
      : platform && !platform.charts.includes(preferred)
        ? platform.charts[0]
        : preferred;
  const category =
    source === "qidian" && chart === "popular" && params.get("category") === "hotsales"
      ? "hotsales"
      : source
        ? pick("category", platform?.categories ?? StandardCategories, "")
        : "";
  const store = pick("store", ["us", "jp", "tw"] as const, "");
  return {
    source,
    chart,
    region,
    category,
    channel: pick("channel", [...Channels, "international"] as const, ""),
    q: params.get("q") ?? "",
    book: params.get("book") ?? "",
    sales: !source && chart === "popular" && params.get("sales") === "1",
    store: !source && (store !== "tw" || chart === "recommended") ? store : "",
  };
}

export function routeURL(route: Route) {
  const params = new URLSearchParams();
  for (const key of [
    "source",
    "chart",
    "channel",
    "region",
    "category",
    "q",
    "book",
    "store",
  ] as const) {
    if (route[key]) params.set(key, route[key]);
  }
  if (route.sales) params.set("sales", "1");
  return "/?" + params;
}

export function rankingPath(r: Route, limit?: number) {
  const params = new URLSearchParams();
  const platform = r.source && r.source !== "unified";
  if (!platform) params.set("chart", r.chart);
  if (r.source === "unified" && !r.category) params.set("wall", "1");
  if (r.channel === "international") {
    if (!platform) params.set("international", "1");
  } else if (r.channel) params.set("channel", r.channel);
  if (r.region) params.set("region", r.region);
  if (r.category) params.set("category", r.category);
  if (limit || r.source) params.set("limit", String(limit ?? (platform ? 100 : 50)));
  const path = platform
    ? "/charts/" + encodeURIComponent(r.source) + "/" + r.chart
    : r.source
      ? "/unified"
      : "/wall";
  return api + path + "?" + params;
}

export function expandBoard(board: WallBoard): Partial<Route> {
  const apple = board.platform.id === "apple-books";
  return {
    source: board.platform.id,
    category: apple ? "" : (board.variant ?? ""),
    region: apple ? (board.variant === "jp" || board.variant === "tw" ? board.variant : "us") : "",
    sales: false,
    store: "",
  };
}

export function boardLabel({ platform, items, variant }: WallBoard) {
  if (platform.id === "apple-books")
    return variant === "tw" ? "台湾" : variant === "jp" ? "日本" : "美国";
  if (platform.region !== "cn") return regions[platform.region];
  return [...new Set(items.map((b) => filters[b.channel]))].join(" / ");
}

export type Book = Pick<FusedBook, "key" | "rank" | "primary" | "sources"> & {
  chart_sources: Pick<ChartItem, "source_id" | "source_name" | "rank" | "region">[];
};
export function nativeBook(item: ChartItem): Book {
  return {
    key: JSON.stringify([item.source_id, item.region, item.book_url || [item.title, item.authors]]),
    rank: item.rank,
    primary: item,
    sources: [item],
    chart_sources: [item],
  };
}
export function rankingFrom(data?: ChartResponse | UnifiedResponse) {
  const books: Book[] =
    data && "sources" in data ? data.items : (data?.items.map(nativeBook) ?? []);
  return { books, total: data?.item_count ?? 0 };
}

// A hit on the same title alone is insufficient to attribute another platform's rank.
export function withRecords(book: Book, results: FusedBook[]): Book {
  const b = book.primary;
  const match = results.find((f) =>
    f.sources.some(
      (s) =>
        s.source_id === b.source_id &&
        s.book_url === b.book_url &&
        s.title === b.title &&
        s.rank === b.rank &&
        s.region === b.region,
    ),
  );
  return match ? { ...book, sources: match.sources, chart_sources: match.chart_sources } : book;
}
export const author = (b: ChartItem) => b.authors.join("、");
export function matches(b: ChartItem, query: string) {
  const q = query.trim().toLowerCase();
  return !q || b.title.toLowerCase().includes(q) || author(b).toLowerCase().includes(q);
}
export function filterBoards(boards: WallBoard[], query: string) {
  if (!query.trim()) return boards;
  return boards.flatMap((board) => {
    const items = board.items.filter((item) => matches(item, query));
    return items.length ? [{ ...board, items }] : [];
  });
}
const compactCount = new Intl.NumberFormat("zh-CN", {
  notation: "compact",
  maximumFractionDigits: 2,
});
export function metric(b: ChartItem, compact = false) {
  if (b.source_id === "goodreads" && b.score != null) return b.score + "★";
  const label = b.metric_label?.split(" · ").find((part) => /\d/.test(part));
  if (compact && label && /^[\d,]+ 积分$/.test(label)) {
    const points = Number(label.split(" ")[0].replaceAll(",", ""));
    if (points >= 10000) return compactCount.format(points) + "积分";
  }
  if (label) {
    return label
      .replace(/^\d{4,}(?= 人在读$)/, (n) => Number(n).toLocaleString("zh-CN"))
      .replace("人在读", compact ? "在读" : "人在读");
  }
  if (b.score != null) return "评分 " + Number(b.score.toFixed(2));
  return b.word_count && /字/.test(b.word_count) ? b.word_count : "";
}

export function hashLabel(s: string) {
  let n = 0;
  for (const ch of s) n = (Math.imul(31, n) + ch.codePointAt(0)!) >>> 0;
  return n;
}
export const bookId = (book: Pick<Book, "key">) => hashLabel(book.key).toString(36);
export function relativeTime(time: string) {
  const minutes = Math.floor((Date.now() - Date.parse(time)) / 60000);
  return minutes < 1
    ? "刚刚"
    : minutes < 60
      ? minutes + " 分钟前"
      : minutes < 1440
        ? Math.floor(minutes / 60) + " 小时前"
        : Math.floor(minutes / 1440) + " 天前";
}
