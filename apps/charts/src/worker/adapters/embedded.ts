import { parse } from "node-html-parser";
import { ChartKinds } from "../../shared/taxonomy";
import { MiB, UpstreamError } from "../http";
import { adapter, image, label, link, list, num, rows, str, type Row } from "./base";
import { attr, cover, intOf, textOf } from "./html";

const fanqieBase = "https://fanqienovel.com";
export const fanqie = adapter(
  {
    id: "fanqie",
    name: "番茄小说",
    description: "阅读榜与新书榜，混淆内容不入库",
    base: fanqieBase,
    channels: ["webnovel"],
    region: "cn",
    weight: 0.9,
    charts: ["popular", "newest"],
  },
  async ({ chart, text }) => {
    const html = await text(chart === "popular" ? "/rank" : "/rank/1_1_1141");
    const match = html.match(
      /window\.__INITIAL_STATE__\s*=\s*(\{[\s\S]*?\})\s*(?:;\s*\}|;?\s*<\/script>)/i,
    );
    if (!match) return [];
    const state = JSON.parse(match[1]);
    const books = rows(state.rank?.book_list ?? state.rank?.bookList ?? state.book_list);
    if (/[\ue000-\uf8ff]/u.test(JSON.stringify(books)))
      throw new UpstreamError("obfuscated", "检测到字体混淆，请使用 Push Ingest 或外部明文源");
    return books.map((b) => ({
      title: b.bookName ?? b.book_name,
      authors: list(b.author),
      description: b.abstract,
      rank: num(b.currentPos ?? b.rank),
      rank_delta: num(b.rankPosDiff),
      word_count: str(b.wordNumber),
      latest_chapter: b.lastChapterTitle,
      tags: list(b.categoryV2 ?? b.category),
      cover_url: image(b.thumbUrl ?? b.thumbUri),
      book_url: `${fanqieBase}/page/${b.bookId ?? b.book_id}`,
      metric_label: b.readCount ? `${b.readCount} 人在读` : "",
    }));
  },
);

const goodBase = "https://www.goodreads.com";
function upcoming(html: string) {
  const raw = html.match(/<script\b[^>]*id=["']__NEXT_DATA__["'][^>]*>([\s\S]*?)<\/script>/i)?.[1];
  if (!raw) return [];
  const state: Record<string, Row> = JSON.parse(raw).props?.pageProps?.apolloState ?? {};
  const lookup = (node?: Row): Row => (node?.__ref ? (state[node.__ref] ?? {}) : (node ?? {}));
  const top = Object.entries(state.ROOT_QUERY ?? {}).find(([key]) => key.startsWith("getTopList"))?.[1];
  const edges = rows(lookup(top).edges);
  const catalog = Object.entries(state)
    .filter(([k, b]) => k.startsWith("Book:") || b.__typename === "Book")
    .map(([, b]) => b);
  const byWork = new Map(catalog.filter((b) => b.work?.__ref).map((b) => [b.work.__ref, b]));
  const books = edges.length
    ? edges.map((e) => ({ ...(byWork.get(e.node?.__ref) ?? lookup(e.node)), rank: e.rank }))
    : catalog;
  return (books as Row[]).slice(0, 30).map((b) => {
    const work = lookup(b.work);
    const stats = lookup(work.stats);
    const author = lookup(lookup(b.primaryContributorEdge).node);
    return {
      title: b.title ?? b.titleComplete,
      authors: list(author.name),
      rank: num(b.rank),
      score: num(stats.averageRating),
      comment_count: num(stats.ratingsCount),
      description: str(b.description, 2500).replace(/<[^>]*>/g, ""),
      book_url: link(b.webUrl, goodBase) || goodBase + "/book/show/" + b.legacyId,
      cover_url: image(b.imageUrl, goodBase),
      publish_date: str(work.details?.publicationTime),
      metric_label: stats.ratingsCount ? `${stats.ratingsCount} ratings` : "",
    };
  });
}
export const goodreads = adapter(
  {
    id: "goodreads",
    name: "Goodreads",
    description: "最多阅读、年度票选、热门新书及社区高口碑书单",
    base: goodBase,
    channels: ["publish"],
    region: "global",
    weight: 0.8,
    charts: [...ChartKinds],
  },
  async ({ chart, text }) => {
    if (chart === "newest") return upcoming(await text("/book/popular_by_date", { maxBytes: 4 * MiB }));
    if (chart === "recommended") {
      const year = new Date().getUTCFullYear();
      for (const y of [year, year - 1]) {
        try {
          const dom = parse(await text("/choiceawards/readers-favorite-fiction-books-" + y));
          const books = dom
            .querySelectorAll(".pollAnswer")
            .map((row) => {
              const img = row.querySelector("img");
              const [title, author] = (
                attr(img, "title") ||
                attr(img, "alt") ||
                textOf(row, ".bookTitle")
              ).split(/\s+by\s+/i);
              return {
                title,
                authors: list(author || textOf(row, ".authorName")),
                book_url: link(
                  attr(row.querySelector('a[href*="/book/"]') ?? row.querySelector("a"), "href"),
                  goodBase,
                ),
                cover_url: cover(row, goodBase),
                metric_label: textOf(row, ".result,.votes"),
                group_name: `Readers' Favorite Fiction ${y}`,
              };
            })
            .filter((b) => b.title);
          if (books.length) return books;
        } catch (e) {
          if (
            y !== year ||
            !(e instanceof UpstreamError && (e.httpStatus === 404 || e.status === "empty"))
          )
            throw e;
        }
      }
      return [];
    }
    const community = chart === "rating";
    const html = await text(community ? "/list/show/1.Best_Books_Ever" : "/book/most_read", {
      maxBytes: 3 * MiB,
    });
    return parse(html)
      .querySelectorAll("tr")
      .filter((r) => r.querySelector("a.bookTitle"))
      .slice(0, 30)
      .map((row) => {
        const a = row.querySelector(".bookTitle");
        const rating = textOf(row, ".minirating");
        const metric = community
          ? textOf(row).match(/score:\s*[\d,]+/i)?.[0] || textOf(row, ".statistic")
          : textOf(row, ".statistic");
        return {
          title: textOf(a),
          authors: row.querySelectorAll("a.authorName").map((n) => textOf(n)),
          rank: intOf(textOf(row, ".number")),
          book_url: link(attr(a, "href"), goodBase),
          cover_url: cover(row, goodBase),
          score: num(rating.match(/\d+\.\d+/)?.[0]),
          comment_count: intOf(rating.match(/[\d,]+ ratings?/i)?.[0] ?? ""),
          metric_label: label(community ? "社区票选分数" : "", metric, rating),
        };
      });
  },
);
