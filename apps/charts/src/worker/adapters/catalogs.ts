import { ChartKinds, inferCategory, StandardCategories } from "../../shared/taxonomy";
import { adapter, image, link, list, num, rows, str, type Row } from "./base";

const categories: Record<string, string> = {
  小说: "100000",
  历史: "200000",
  文学: "300000",
  设计: "400000",
  哲学: "600000",
  技术: "700000",
  社科: "900000",
  科幻: "1500000",
};
const wereadSlugs = {
  popular: "rising",
  recommended: "all",
  newest: "newbook",
  rating: "newrating_publish",
};
export const weread = adapter(
  {
    id: "weread",
    name: "微信读书",
    description: "飙升、总榜、新书及神作榜",
    base: "https://weread.qq.com",
    channels: ["publish", "webnovel"],
    region: "cn",
    weight: 1,
    charts: [...ChartKinds],
    categories: [...StandardCategories],
  },
  async ({ chart, category, base, json }) => {
    const slug = category ? (categories[category] ?? "general_novel_rising") : wereadSlugs[chart];
    const data = await json(`/web/bookListInCategory/${slug}?rank=1&maxIndex=0`, {
      headers: { Referer: base + "/web/category/" + slug },
    });
    return rows(data.books)
      .filter((row) => {
        const b = row.bookInfo ?? row;
        return (
          b.bookId &&
          (!category ||
            categories[category] ||
            [b.category, b.title, b.intro].join(" ").includes(category))
        );
      })
      .map((row) => {
        const b = row.bookInfo ?? row;
        const genre = category || inferCategory(str(b.category));
        const score = num(b.newRating) ?? 0;
        const count = num(row.readingCount);
        return {
          title: b.title,
          book_url: "weread:" + b.bookId,
          platform_url: "https://weread.qq.com/web/search/books?keyword=" + encodeURIComponent(b.title),
          authors: list(b.author),
          isbn: b.isbn,
          description: b.intro,
          cover_url: image(b.cover).replace(/\/s_([^/]+)$/, "/t6_$1"),
          channel: ["玄幻", "仙侠", "都市", "轻小说"].includes(genre) ? "webnovel" : "publish",
          tags: [genre, str(b.category).split("-").at(-1)!].filter(Boolean),
          publish_date: b.publishTime,
          score: score > 100 ? score / 100 : score > 10 ? score / 10 : score || undefined,
          metric_label: count ? `${count} 人在读` : "",
          word_count: str(b.wordCount),
          latest_chapter: b.lastChapter,
        };
      });
  },
);

export const apple = adapter(
  {
    id: "apple-books",
    name: "Apple Books",
    description: "付费榜、免费榜及付费榜按发行日期排序",
    base: "https://rss.marketingtools.apple.com",
    channels: ["publish"],
    region: "global",
    weight: 0.75,
    charts: ["popular", "recommended", "newest"],
  },
  async ({ chart, json, region = "us" }) => {
    if (!["us", "jp", "tw"].includes(region) || (region === "tw" && chart !== "recommended")) return [];
    const feed = chart === "recommended" ? "top-free" : "top-paid";
    const data = await json(`/api/v2/${region}/books/${feed}/25/books.json`);
    const books = rows(data.feed?.results);
    if (chart === "newest") books.sort((a, b) => str(b.releaseDate).localeCompare(str(a.releaseDate)));
    return books.map((b) => ({
      title: b.name,
      authors: [b.artistName],
      book_url: b.url,
      cover_url: image(b.artworkUrl100).replace(/\/\d+x\d+bb\./, "/600x900bb."),
      publish_date: b.releaseDate,
      tags: list(b.genres),
      region: region === "tw" || region === "jp" ? region : "global",
    }));
  },
);

const subjects: Record<string, string> = {
  文学: "literature",
  小说: "fiction",
  科幻: "science_fiction",
  悬疑: "mystery_and_detective_stories",
  历史: "history",
  社科: "social_sciences",
  哲学: "philosophy",
  技术: "computer_science",
  设计: "design",
};
export const openlibrary = adapter(
  {
    id: "openlibrary",
    name: "Open Library",
    description: "每日与每周趋势、新出版作品与高分作品",
    base: "https://openlibrary.org",
    channels: ["publish"],
    region: "global",
    weight: 0.65,
    charts: [...ChartKinds],
    categories: Object.keys(subjects),
  },
  async ({ chart, category, json }) => {
    const search = async (q: string, sort: string, fields: string) => {
      const params = new URLSearchParams({
        q,
        sort,
        limit: "25",
        fields: "key,title,author_name,cover_i,first_publish_year," + fields,
      });
      return rows((await json("/search.json?" + params)).docs);
    };
    let books: Row[];
    if (category && subjects[category]) {
      books = rows((await json(`/subjects/${subjects[category]}.json?limit=25`)).works);
    } else if (chart === "newest") {
      const recent = (year: number) =>
        search(`first_publish_year:${year} AND cover_i:* AND author_name:*`, "new", "edition_count");
      const year = new Date().getUTCFullYear();
      books = await recent(year);
      if (books.length < 10) books = await recent(year - 1);
    } else if (chart === "rating") {
      books = await search(
        "ratings_count:[100 TO *]",
        "rating",
        "ratings_average,ratings_count,ratings_sortable",
      );
    } else {
      books = rows(
        (await json(`/trending/${chart === "popular" ? "daily" : "weekly"}.json?limit=25&page=1`)).works,
      );
    }
    return books
      .filter((b) => b.key)
      .map((b) => {
        const id = b.cover_i ?? b.cover_id;
        return {
          title: b.title,
          authors: list(b.author_name ?? b.authors),
          book_url: link(b.key, "https://openlibrary.org"),
          cover_url: id ? `https://covers.openlibrary.org/b/id/${id}-L.jpg` : "",
          publish_date: str(b.first_publish_year),
          tags: category ? [category] : list(b.subject),
          score: num(b.ratings_average),
          comment_count: num(b.ratings_count),
          metric_label: b.ratings_count
            ? `${b.ratings_count} ratings`
            : b.edition_count
              ? `${b.edition_count} editions`
              : "",
        };
      });
  },
);

const doubanSlugs = { popular: "book_bestseller", newest: "book_latest", rating: "book_top250" };
export const douban = adapter(
  {
    id: "douban",
    name: "豆瓣读书",
    description: "畅销、虚构与非虚构、新书及 Top 250，封面可能受限",
    base: "https://m.douban.com",
    channels: ["publish"],
    region: "cn",
    weight: 0.95,
    charts: [...ChartKinds],
  },
  async ({ chart, json, base }) => {
    async function get(slug: string) {
      const d = await json(`/rexxar/api/v2/subject_collection/${slug}/items?start=0&count=20`, {
        headers: { Referer: base + "/" },
      });
      return rows(d.subject_collection_items ?? d.items);
    }
    let books: Row[];
    if (chart === "recommended") {
      const [a, b] = await Promise.all([get("book_fiction"), get("book_nonfiction")]);
      books = Array.from({ length: Math.max(a.length, b.length) }, (_, i) =>
        [a[i], b[i]].filter(Boolean),
      ).flat();
    } else books = await get(doubanSlugs[chart]);
    return books.map((row) => {
      const b = row.subject ?? row;
      const parts = str(b.card_subtitle ?? b.subtitle).split(/\s+\/\s+/);
      const score = num(b.rating?.value);
      return {
        title: b.title,
        authors: list(b.author ?? parts[0]),
        publisher: list(b.publisher)[0] ?? parts.at(2),
        publish_date: list(b.pubdate)[0] ?? parts.at(1),
        description: b.abstract ?? b.intro,
        rank: chart === "rating" ? num(row.rank) : undefined,
        score,
        metric_label: score ? `豆瓣 ${score}` : "",
        isbn: b.isbn,
        book_url: b.id ? `https://book.douban.com/subject/${b.id}/` : b.url,
        cover_url: image(b.cover?.url ?? b.cover_url ?? b.pic?.normal),
        cover_degraded: true,
        tags: list(b.tags),
      };
    });
  },
);
