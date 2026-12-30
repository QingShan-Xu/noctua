import { readFile, writeFile, unlink } from "node:fs/promises";

const DEFAULT_BASE = "https://weread.qq.com";
const CONFIG_PATH = "/data/config.json";
const CACHE_PATH = "/data/cache.json";
const FRESH_TTL_MS = 6 * 60 * 60 * 1000;
const STALE_TTL_MS = 24 * 60 * 60 * 1000;
const BACKOFF_TTL_MS = 5 * 60 * 1000;
const MAX_CACHE_KEYS = 48;
const USER_AGENT =
  "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36";

const CHART_SLUGS = {
  popular: "rising",
  trending: "rising",
  recommended: "all",
  newest: "newbook",
  rating: "newrating_publish",
  hot_search: "hot_search",
  novel: "general_novel_rising",
};

const CATEGORY_MAP = {
  小说: { slug: "100000", channel: "publish", standard: "小说" },
  历史: { slug: "200000", channel: "publish", standard: "历史" },
  文学: { slug: "300000", channel: "publish", standard: "文学" },
  设计: { slug: "400000", channel: "publish", standard: "设计" },
  哲学: { slug: "600000", channel: "publish", standard: "哲学" },
  技术: { slug: "700000", channel: "publish", standard: "技术" },
  社科: { slug: "900000", channel: "publish", standard: "社科" },
  科幻: { slug: "1500000", channel: "publish", standard: "科幻" },
  悬疑: { slug: "general_novel_rising", channel: "publish", standard: "悬疑", keyword: "悬疑" },
  玄幻: { slug: "general_novel_rising", channel: "webnovel", standard: "玄幻", keyword: "玄幻" },
  仙侠: { slug: "general_novel_rising", channel: "webnovel", standard: "仙侠", keyword: "仙侠" },
  都市: { slug: "general_novel_rising", channel: "webnovel", standard: "都市", keyword: "都市" },
  轻小说: { slug: "general_novel_rising", channel: "webnovel", standard: "轻小说", keyword: "轻小说" },
};

function normalizeBase(raw) {
  const trimmed = String(raw || "").trim().replace(/\/+$/, "");
  if (!trimmed) return DEFAULT_BASE;
  const parsed = new URL(trimmed);
  if ((parsed.protocol !== "https:" && parsed.protocol !== "http:") || !parsed.hostname || parsed.username || parsed.password) {
    throw new Error("无效的接口地址");
  }
  return parsed.origin;
}

async function loadBase() {
  try {
    const raw = await readFile(CONFIG_PATH, "utf8");
    const cfg = JSON.parse(raw);
    if (cfg && cfg.baseURL) return normalizeBase(cfg.baseURL);
  } catch {
    // Use default base URL.
  }
  return DEFAULT_BASE;
}

export async function setBaseURL(url) {
  const clean = normalizeBase(url);
  await writeFile(CONFIG_PATH, JSON.stringify({ baseURL: clean }), "utf8");
  return { baseURL: clean };
}

export async function clearCache() {
  try {
    await unlink(CACHE_PATH);
  } catch {
    // Ignore missing cache file.
  }
  return { cleared: true };
}

async function loadCache() {
  try {
    const raw = await readFile(CACHE_PATH, "utf8");
    const parsed = JSON.parse(raw);
    if (parsed && typeof parsed === "object") return parsed;
  } catch {
    // Empty cache.
  }
  return {};
}

async function saveCache(cache) {
  const keys = Object.keys(cache);
  if (keys.length > MAX_CACHE_KEYS) {
    keys.sort((a, b) => Number((cache[a] && cache[a].ts) || 0) - Number((cache[b] && cache[b].ts) || 0));
    for (let i = 0; i < keys.length - MAX_CACHE_KEYS; i++) {
      delete cache[keys[i]];
    }
  }
  try {
    await writeFile(CACHE_PATH, JSON.stringify(cache), "utf8");
  } catch {
    // Caching is best-effort.
  }
}

function upgradeCover(raw) {
  const s = String(raw || "").trim();
  if (!s) return "";
  const httpsURL = s.replace(/^http:\/\//i, "https://");
  return httpsURL.replace(/\/s_([^/]+)$/, "/t6_$1");
}

function inferStandardCategory(rawCat, fallback) {
  const text = String(rawCat || "").trim();
  if (text.includes("科幻")) return "科幻";
  if (text.includes("悬疑") || text.includes("推理")) return "悬疑";
  if (text.includes("历史")) return "历史";
  if (text.includes("文学") || text.includes("散文") || text.includes("诗歌")) return "文学";
  if (text.includes("哲学") || text.includes("宗教")) return "哲学";
  if (text.includes("计算机") || text.includes("科技") || text.includes("科学") || text.includes("编程")) return "技术";
  if (text.includes("艺术") || text.includes("设计") || text.includes("建筑")) return "设计";
  if (text.includes("社会") || text.includes("社科") || text.includes("心理") || text.includes("经济") || text.includes("理财") || text.includes("政治") || text.includes("成长")) return "社科";
  if (text.includes("玄幻") || text.includes("奇幻")) return "玄幻";
  if (text.includes("仙侠") || text.includes("武侠")) return "仙侠";
  if (text.includes("都市")) return "都市";
  if (text.includes("轻小说") || text.includes("二次元")) return "轻小说";
  if (text.includes("小说")) return "小说";
  return fallback || "社科";
}

function extractYear(publishTime) {
  const m = String(publishTime || "").match(/\b(19|20)\d{2}\b/);
  return m ? m[0] : "";
}

function formatScore(info, readingCount) {
  const rating = Number((info && info.newRating) || 0);
  if (rating > 0) {
    const score10 = rating > 100 ? rating / 100 : rating > 10 ? rating / 10 : rating;
    return `${score10.toFixed(1)}★`;
  }
  const rc = Number(readingCount || 0);
  if (rc >= 10000) {
    return `${(rc / 10000).toFixed(1)}万人在读`;
  }
  if (rc > 0) {
    return `${rc}人在读`;
  }
  return "微信读书榜";
}

function splitAuthors(raw) {
  const text = String(raw || "").trim();
  if (!text) return [];
  return text
    .split(/[/、,;，；]+/)
    .map((s) => s.trim())
    .filter(Boolean);
}

function mapEntry(entry, forcedCategory, forcedChannel) {
  const info = (entry && entry.bookInfo) || entry || {};
  const bookId = String(info.bookId || "").trim();
  const title = String(info.title || "").trim();
  if (!bookId || !title) return null;

  const stdCat = forcedCategory || inferStandardCategory(info.category, "");
  const channel =
    forcedChannel ||
    (stdCat === "玄幻" || stdCat === "仙侠" || stdCat === "都市" || stdCat === "轻小说" ? "webnovel" : "publish");
  const year = extractYear(info.publishTime);
  const tags = [];
  if (stdCat) tags.push(stdCat);
  if (year) tags.push(year);
  if (info.category && !tags.includes(info.category)) {
    const leaf = String(info.category).split("-").pop().trim();
    if (leaf && !tags.includes(leaf)) tags.push(leaf);
  }

  const rc = Number((entry && entry.readingCount) || 0);
  let heat = "";
  if (rc >= 10000) heat = `${(rc / 10000).toFixed(1)}万在读`;
  else if (rc > 0) heat = `${rc}在读`;

  return {
    book_url: `weread:${bookId}`,
    title,
    authors: splitAuthors(info.author),
    isbn: String(info.isbn || "").trim(),
    channel,
    cover_url: upgradeCover(info.cover),
    description: String(info.intro || "").replace(/\s+/g, " ").trim(),
    tags,
    latest_chapter: formatScore(info, rc),
    word_count: heat,
  };
}

async function fetchCategoryList(slug, page, isRank) {
  const base = await loadBase();
  const p = Math.max(1, Number(page) || 1);
  const maxIndex = (p - 1) * 20;
  const qs = isRank ? `rank=1&maxIndex=${maxIndex}` : `maxIndex=${maxIndex}`;
  const url = `${base}/web/bookListInCategory/${encodeURIComponent(slug)}?${qs}`;
  const cacheKey = `${base}|${slug}|${p}|${isRank ? 1 : 0}`;

  const cache = await loadCache();
  const cached = cache[cacheKey];
  const now = Date.now();
  if (cached && cached.ok && Array.isArray(cached.items) && now - cached.ts < FRESH_TTL_MS) {
    return cached.items;
  }
  if (cached && cached.backoffUntil && now < cached.backoffUntil) {
    if (Array.isArray(cached.items) && cached.items.length > 0 && now - cached.ts < STALE_TTL_MS) {
      return cached.items;
    }
    return { error: cached.lastError || "微信读书榜单限流冷却中，请稍后重试" };
  }

  let res;
  try {
    res = await fetch(url, {
      method: "GET",
      headers: {
        "User-Agent": USER_AGENT,
        Accept: "application/json, text/plain, */*",
        Referer: `${base}/web/category/${encodeURIComponent(slug)}`,
      },
    });
  } catch (err) {
    if (cached && Array.isArray(cached.items) && cached.items.length > 0 && now - cached.ts < STALE_TTL_MS) {
      return cached.items;
    }
    return { error: `无法连接微信读书榜单：${err && err.message ? err.message : err}` };
  }

  if (res.status === 429 || res.status === 403 || res.status >= 500) {
    const errMsg = `微信读书榜单暂时不可用 (HTTP ${res.status})`;
    cache[cacheKey] = {
      ok: false,
      ts: (cached && cached.ts) || now,
      items: (cached && cached.items) || [],
      backoffUntil: now + BACKOFF_TTL_MS,
      lastError: errMsg,
    };
    await saveCache(cache);
    if (cached && Array.isArray(cached.items) && cached.items.length > 0 && now - cached.ts < STALE_TTL_MS) {
      return cached.items;
    }
    return { error: errMsg };
  }

  if (!res.ok) {
    return { error: `微信读书榜单请求失败 (HTTP ${res.status})` };
  }

  let data;
  try {
    data = await res.json();
  } catch {
    return { error: "微信读书榜单返回了无法解析的数据" };
  }

  const rawBooks = Array.isArray(data && data.books) ? data.books : [];
  if (rawBooks.length > 0) {
    cache[cacheKey] = { ok: true, ts: now, items: rawBooks };
    await saveCache(cache);
  }
  return rawBooks;
}

export async function charts() {
  return [
    { id: "popular", name: "热门", description: "微信读书飙升榜" },
    { id: "recommended", name: "推荐", description: "微信读书总榜" },
    { id: "newest", name: "新书", description: "微信读书新书榜" },
    { id: "rating", name: "口碑", description: "微信读书神作榜" },
  ];
}

export async function categories() {
  return [
    { name: "飙升榜", url: "popular", kind: "chart" },
    { name: "总榜", url: "recommended", kind: "chart" },
    { name: "新书榜", url: "newest", kind: "chart" },
    { name: "神作榜", url: "rating", kind: "chart" },
    { name: "文学", url: "文学", channel: "publish", standard: "文学", kind: "category" },
    { name: "小说", url: "小说", channel: "publish", standard: "小说", kind: "category" },
    { name: "科幻", url: "科幻", channel: "publish", standard: "科幻", kind: "category" },
    { name: "悬疑", url: "悬疑", channel: "publish", standard: "悬疑", kind: "category" },
    { name: "历史", url: "历史", channel: "publish", standard: "历史", kind: "category" },
    { name: "社科", url: "社科", channel: "publish", standard: "社科", kind: "category" },
    { name: "哲学", url: "哲学", channel: "publish", standard: "哲学", kind: "category" },
    { name: "技术", url: "技术", channel: "publish", standard: "技术", kind: "category" },
    { name: "设计", url: "设计", channel: "publish", standard: "设计", kind: "category" },
    { name: "玄幻", url: "玄幻", channel: "webnovel", standard: "玄幻", kind: "category" },
    { name: "仙侠", url: "仙侠", channel: "webnovel", standard: "仙侠", kind: "category" },
    { name: "都市", url: "都市", channel: "webnovel", standard: "都市", kind: "category" },
    { name: "轻小说", url: "轻小说", channel: "webnovel", standard: "轻小说", kind: "category" },
  ];
}

export async function chart(chartId = "popular", category = "", page = 1) {
  const rawCat = String(category || "").trim().replace(/^q:/, "");
  if (rawCat && rawCat !== "all" && rawCat !== "全部") {
    const def = CATEGORY_MAP[rawCat];
    if (def) {
      const isRank = !/^\d+$/.test(def.slug);
      const raw = await fetchCategoryList(def.slug, page, isRank);
      if (raw && raw.error) return raw;
      let books = raw.map((item) => mapEntry(item, def.standard, def.channel)).filter(Boolean);
      if (def.keyword) {
        const matched = books.filter((b) => {
          const hay = `${b.title} ${b.description} ${(b.tags || []).join(" ")}`;
          return hay.includes(def.keyword);
        });
        if (matched.length >= 3) books = matched;
      }
      return books;
    }
  }

  const key = String(chartId || "popular").trim().toLowerCase();
  const slug = CHART_SLUGS[key] || CHART_SLUGS.popular;
  const raw = await fetchCategoryList(slug, page, true);
  if (raw && raw.error) return raw;
  return raw.map((item) => mapEntry(item, "", "")).filter(Boolean);
}

export async function discover(category = "popular", page = 1) {
  const key = String(category || "popular").trim();
  if (!key || key === "all" || key === "全部") {
    return chart("popular", "", page);
  }
  if (CHART_SLUGS[key.toLowerCase()]) {
    return chart(key.toLowerCase(), "", page);
  }
  return chart("popular", key, page);
}

export async function getDetail(ref) {
  const needle = String(ref || "").trim();
  if (!needle) return { error: "缺少书籍标识" };
  const cache = await loadCache();
  for (const key of Object.keys(cache)) {
    const items = cache[key] && cache[key].items;
    if (!Array.isArray(items)) continue;
    for (const entry of items) {
      const mapped = mapEntry(entry, "", "");
      if (mapped && mapped.book_url === needle) {
        return mapped;
      }
    }
  }
  return { error: "未在本地缓存中找到该榜单条目" };
}
