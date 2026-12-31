import { ChartKinds } from "../../shared/taxonomy";
import { isbn13 } from "../engine/fusion";
import { UpstreamError } from "../http";
import { adapter, image, label, list, num, rows, str, type Row } from "./base";

const sorts = { popular: "hot", recommended: "vote", newest: "new" };
export const ituring = adapter(
  {
    id: "ituring",
    name: "图灵社区",
    description: "技术图书热门、推荐与新书",
    base: "https://api.ituring.com.cn",
    channels: ["publish"],
    region: "cn",
    weight: 0.8,
    charts: ["popular", "recommended", "newest"],
    categories: ["技术"],
  },
  async ({ chart, json }) => {
    if (chart === "rating") return [];
    const data = await json(`/api/Book?sort=${sorts[chart]}&page=1&tab=all`);
    return rows(data.bookItems ?? data.items)
      .filter((b) => b.id)
      .map((b) => ({
        title: b.name ?? b.title,
        book_url: `https://www.ituring.com.cn/book/${b.id}`,
        authors: list(b.authors?.length ? b.authors : b.authorNameString),
        description: b.abstract,
        tags: ["技术"],
        isbn: isbn13(b.isbn, false),
        cover_url: b.coverKey ? `https://file.ituring.com.cn/LargeCover/${b.coverKey}` : "",
      }));
  },
);

const lists = {
  popular: "combined-print-and-e-book-fiction",
  recommended: "combined-print-and-e-book-nonfiction",
  newest: "hardcover-fiction",
  rating: "business-books",
};
export const nyt = adapter(
  {
    id: "nyt-books",
    name: "纽约时报畅销书",
    description: "小说、非虚构、精装小说和商业书畅销榜",
    base: "https://api.nytimes.com",
    channels: ["publish"],
    region: "global",
    weight: 0.85,
    charts: [...ChartKinds],
  },
  async ({ chart, nytKey, relayBaseUrl, json }) => {
    if (!nytKey && !relayBaseUrl)
      throw new UpstreamError("auth_required", "请配置 NYT_API_KEY 或为 nyt-books 配置 Relay");
    // Direct credentials must never be sent to a user-supplied relay.
    const query = nytKey && !relayBaseUrl ? "?api-key=" + encodeURIComponent(nytKey) : "";
    const data = await json(`/svc/books/v3/lists/current/${lists[chart]}.json${query}`);
    return rows(data.results?.books).map((b) => ({
      title: b.title,
      authors: list(b.author),
      book_url: b.amazon_product_url ?? b.buy_links?.[0]?.url,
      description: b.description,
      publisher: b.publisher,
      isbn: isbn13(b.primary_isbn13, false),
      rank: num(b.rank),
      rank_delta: b.rank_last_week > 0 ? b.rank_last_week - b.rank : undefined,
      cover_url: image(b.book_image),
      metric_label: b.weeks_on_list ? `上榜 ${b.weeks_on_list} 周` : "",
      group_name: data.results?.display_name,
    }));
  },
);

const orders = { recommended: "favnovelcnt", newest: "generalfirstup", rating: "hyoka" };
const genres: Record<number, string> = {
  1: "小说",
  2: "玄幻",
  3: "文学",
  4: "科幻",
  98: "轻小说",
  99: "轻小说",
  201: "玄幻",
  202: "玄幻",
  303: "历史",
  304: "悬疑",
  401: "科幻",
  402: "科幻",
  403: "科幻",
  404: "科幻",
};
export const syosetu = adapter(
  {
    id: "syosetu",
    name: "成为小说家吧",
    description: "日榜、收藏榜、最新与综合评价榜",
    base: "https://api.syosetu.com",
    channels: ["webnovel"],
    region: "jp",
    weight: 0.7,
    charts: [...ChartKinds],
    categories: ["轻小说", "玄幻", "科幻", "文学", "历史", "悬疑", "小说"],
  },
  async ({ chart, json }) => {
    let books: Row[];
    if (chart === "popular") {
      let ranking: Row[] = [];
      for (let days = 0; days <= 2 && !ranking.length; days++) {
        const date = new Date(Date.now() + 9 * 3600000 - days * 86400000)
          .toISOString()
          .slice(0, 10)
          .replaceAll("-", "");
        try {
          ranking = rows(await json(`/rank/rankget/?out=json&rtype=${date}-d`))
            .filter((b) => b.ncode)
            .slice(0, 25);
        } catch (e) {
          if (days === 2 && e instanceof SyntaxError) throw e;
          if (
            !(e instanceof SyntaxError) &&
            !(e instanceof UpstreamError && (e.httpStatus === 404 || e.status === "empty"))
          )
            throw e;
        }
      }
      if (!ranking.length) return [];
      const codes = ranking.map((b) => encodeURIComponent(b.ncode)).join("-");
      const details = rows(await json("/novelapi/api/?out=json&ncode=" + codes + "&lim=25"));
      const byCode = new Map(details.map((b) => [str(b.ncode).toLowerCase(), b]));
      books = ranking.map((b) => ({ ...byCode.get(str(b.ncode).toLowerCase()), ...b }));
    } else books = rows(await json(`/novelapi/api/?out=json&order=${orders[chart]}&lim=25`));
    return books
      .filter((b) => b.ncode)
      .map((b) => ({
        title: b.title,
        authors: list(b.writer),
        description: b.story,
        book_url: `https://ncode.syosetu.com/${str(b.ncode).toLowerCase()}/`,
        tags: [...new Set(["轻小说", genres[b.genre] ?? genres[b.biggenre]].filter(Boolean))],
        rank: num(b.rank),
        score: num(b.pt ?? b.global_point),
        word_count: str(b.length),
        publish_date: b.general_firstup,
        latest_chapter: b.general_all_no ? `第 ${b.general_all_no} 话` : "",
        metric_label: label(b.pt && `${b.pt} pt`, b.fav_novel_cnt && `${b.fav_novel_cnt} 收藏`),
      }));
  },
);
