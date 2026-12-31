import { parse, type HTMLElement } from "node-html-parser";
import { ChartKinds, inferCategory } from "../../shared/taxonomy";
import { adapter, image, label, link, list, num, str, type Book } from "./base";

export const textOf = (el: HTMLElement | null | undefined, selector?: string) =>
  str((selector ? el?.querySelector(selector) : el)?.text, 1800);
export const attr = (el: HTMLElement | null | undefined, name: string) => el?.getAttribute(name) ?? "";
export const intOf = (value: string) => num(value.replaceAll(",", "").match(/\d+/)?.[0]);
export const cover = (el: HTMLElement, origin: string) => {
  const img = el.querySelector("img[data-src]") ?? el.querySelector("img");
  return image(attr(img, "data-src") || attr(img, "data-original") || attr(img, "src"), origin);
};
const qidianRanks = { popular: "yuepiao", recommended: "rec", newest: "newbook" };
const qidianBase = "https://m.qidian.com";
export const qidian = adapter(
  {
    id: "qidian",
    name: "起点中文网",
    description: "月票、推荐及新书榜",
    base: qidianBase,
    channels: ["webnovel"],
    region: "cn",
    weight: 0.95,
    charts: ["popular", "recommended", "newest"],
  },
  async ({ chart, text, slug }) => {
    if (chart === "rating") return [];
    const rank = slug === "hotsales" ? slug : qidianRanks[chart];
    const dom = parse(await text(`/rank/${rank}/`));
    const books: Book[] = [];
    for (const a of dom.querySelectorAll('a[href*="/book/"]')) {
      const row = a.querySelector("h2") ? a : (a.closest("li,article") ?? a.parentNode ?? a);
      const title = textOf(row, "h2");
      if (!title) continue;
      const ps = row
        .querySelectorAll("p")
        .map((p) => textOf(p))
        .filter(Boolean);
      const meta = ps.find((p) => /[\d.万亿千]+字/.test(p)) ?? "";
      const parts = meta.split(/\s*(?:[·|｜/•]| {1,})\s*/).filter(Boolean);
      const words = textOf(row).match(/[\d.,]+[万亿千]?字/)?.[0];
      const author =
        textOf(row, '[itemprop="author"], [class*="author" i], a[href*="/author/"]') || parts[0];
      const genre = textOf(row, '[class*="category" i],[class*="tag" i]') || parts[1] || "";
      const metric =
        textOf(row).match(/[\d,.]+[万亿]?\s*(?:张?月票|推荐票|票|热度)/)?.[0] ||
        textOf(row, '[class*="ticket" i],[class*="vote" i],strong');
      books.push({
        title,
        book_url: link(attr(a, "href"), qidianBase),
        cover_url: cover(row, qidianBase),
        authors: list(author),
        description:
          textOf(row, '[class*="intro" i],[class*="desc" i],[itemprop="description"]') ||
          ps.filter((p) => p !== meta && p !== metric).sort((a, b) => b.length - a.length)[0],
        tags: [genre, inferCategory(genre)].filter(Boolean),
        word_count: words,
        metric_label: metric,
      });
    }
    return books;
  },
);

const jjOrders = { popular: 5, recommended: 4, newest: 3, rating: 20 };
const jjBase = "https://www.jjwxc.net";
export const jjwxc = adapter(
  {
    id: "jjwxc",
    name: "晋江文学城",
    description: "月榜、季榜、新晋作者与完结高分榜",
    base: jjBase,
    channels: ["webnovel"],
    region: "cn",
    weight: 0.85,
    charts: [...ChartKinds],
  },
  async ({ chart, text }) => {
    const html = await text(`/topten.php?orderstr=${jjOrders[chart]}&t=0`, {
      charset: "gb18030",
      maxBytes: 600 * 1024,
      truncate: true,
    });
    const books: Book[] = [];
    for (const [row] of html.matchAll(/<tr\b[^>]*>[\s\S]*?<\/tr>/gi)) {
      if (!/onebook\.php\?novelid=/i.test(row)) continue;
      const cells = parse(row).querySelectorAll("td");
      const a = cells[2]?.querySelector("a");
      const id = attr(a, "href").match(/novelid=(\d+)/i)?.[1];
      if (!id || !textOf(a)) continue;
      const fields = cells.map((t) => textOf(t));
      const genre = fields[3];
      const score = chart === "rating" ? num(fields[7]) : undefined;
      books.push({
        title: textOf(a),
        authors: list(fields[1]),
        rank: intOf(fields[0]),
        book_url: `${jjBase}/onebook.php?novelid=${id}`,
        tags: [genre, inferCategory(genre)].filter(Boolean),
        latest_chapter: fields[4],
        word_count: fields[5],
        score,
        metric_label: label(score && `评分 ${score}`, fields[6] && `${fields[6]} 积分`),
        publish_date: chart !== "rating" ? fields[7] : undefined,
      });
      if (books.length === 40) break;
    }
    return books;
  },
);

const dangRanks = { popular: "bestsellers", newest: "newhotsales", rating: "fivestars" };
export const dangdang = adapter(
  {
    id: "dangdang",
    name: "当当网图书",
    description: "近七日畅销、新书热卖和五星图书",
    base: "http://bang.dangdang.com",
    channels: ["publish"],
    region: "cn",
    weight: 0.8,
    charts: ["popular", "newest", "rating"],
  },
  async ({ chart, text, relayBaseUrl }) => {
    if (chart === "recommended") return [];
    const html = await text(`/books/${dangRanks[chart]}/01.00.00.00.00.00-recent7-0-0-1-1`, {
      charset: "gb18030",
      dangdangRedirect: !relayBaseUrl,
    });
    return parse(html)
      .querySelectorAll("ul.bang_list > li")
      .map((row) => {
        const a = row.querySelector(".name a");
        const [by, pub] = row.querySelectorAll(".publisher_info");
        const comments = textOf(row, ".star a");
        const ratio = textOf(row, ".tuijian");
        const photo = cover(row, "https://bang.dangdang.com");
        return {
          title: attr(a, "title") || textOf(a),
          book_url: link(attr(a, "href"), "https://product.dangdang.com"),
          rank: intOf(textOf(row, ".list_num")),
          authors: list(
            by?.querySelector("a") ? by.querySelectorAll("a").map((n) => textOf(n)) : textOf(by),
          ),
          publisher: textOf(pub, "a"),
          publish_date: textOf(pub, "span"),
          price: textOf(row, ".price_n"),
          comment_count: intOf(comments),
          metric_label: label(ratio, comments),
          score: num(ratio.match(/[\d.]+/)?.[0]),
          cover_url: photo.replace(/^(https:\/\/[^/]+)\.dangdang\.com\//, "$1.ddimg.cn/"),
        };
      });
  },
);

const pragBase = "https://pragprog.com";
export const pragmatic = adapter(
  {
    id: "pragmatic",
    name: "Pragmatic Bookshelf",
    description: "技术书畅销和新书榜",
    base: pragBase,
    channels: ["publish"],
    region: "global",
    weight: 0.7,
    charts: ["popular", "newest"],
    categories: ["技术"],
  },
  async ({ chart, text }) => {
    const root = parse(await text(chart === "popular" ? "/best_sellers/" : "/titles/"));
    return root.querySelectorAll(".category-title-container").map((row) => ({
      title: textOf(row, ".category-title-title") || textOf(row, "b"),
      description: textOf(row, ".category-title-subtitle"),
      authors: list(
        textOf(row, ".category-title-author")
          .replace(/^by\s+/i, "")
          .split(/, |\s+and\s+/i),
      ),
      tags: ["技术"],
      book_url: link(attr(row.querySelector("a") ?? row.closest("a"), "href"), pragBase),
      cover_url: cover(row, pragBase),
    }));
  },
);

const twBase = "https://www.books.com.tw";
export const booksTW = adapter(
  {
    id: "books-tw",
    name: "博客来",
    description: "繁体中文畅销与新书榜",
    base: twBase,
    channels: ["publish"],
    region: "tw",
    weight: 0.75,
    charts: ["popular", "newest"],
  },
  async ({ chart, text }) => {
    const root = parse(
      await text(chart === "popular" ? "/web/sys_saletopb/books" : "/web/sys_newtopb/books"),
    );
    return root.querySelectorAll('a[href*="/products/"]').flatMap((a) => {
      const row = a.closest(".item") ?? a.closest("li,article,.mod_a") ?? a.parentNode ?? a;
      const title =
        textOf(row, "h4 a,h3 a,.title a") || textOf(a) || attr(row.querySelector("img"), "alt");
      if (!title) return [];
      const authors = row
        .querySelectorAll('.author a,.msg a[href*="author"],a[href*="/key/"],a[rel="author"]')
        .map((n) => textOf(n));
      return [
        {
          title,
          authors: authors.length ? authors : list(textOf(row, ".author").replace(/^作者[：:]/, "")),
          book_url: link(attr(a, "href"), twBase),
          cover_url: cover(row, twBase),
          rank: intOf(textOf(row, ".no,.rank")),
          price: textOf(row, ".price"),
        },
      ];
    });
  },
);
