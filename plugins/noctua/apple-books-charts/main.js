import { readFile, writeFile, unlink } from "node:fs/promises";

const DEFAULT_BASE = "https://rss.applemarketingtools.com";
const CONFIG_PATH = "/data/config.json";
const CACHE_PATH = "/data/cache.json";
const FRESH_TTL_MS = 6 * 60 * 60 * 1000;
const STALE_TTL_MS = 24 * 60 * 60 * 1000;
const BACKOFF_TTL_MS = 5 * 60 * 1000;
const MAX_CACHE_KEYS = 24;
const USER_AGENT = "Noctua-AppleBooks-Charts/1.0";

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

function upgradeArtwork(raw) {
  const s = String(raw || "").trim().replace(/^http:\/\//i, "https://");
  if (!s) return "";
  return s.replace(/\/\d+x\d+bb\./, "/600x900bb.");
}

function mapGenreToStandard(genres) {
  const names = (Array.isArray(genres) ? genres : [])
    .map((g) => String((g && g.name) || "").toLowerCase())
    .join(" ");
  if (names.includes("sci-fi") || names.includes("science fiction") || names.includes("fantasy")) return "科幻";
  if (names.includes("myster") || names.includes("thriller") || names.includes("crime")) return "悬疑";
  if (names.includes("history") || names.includes("biograph") || names.includes("memoir")) return "历史";
  if (names.includes("philosoph") || names.includes("religion")) return "哲学";
  if (names.includes("computer") || names.includes("technology") || names.includes("science")) return "技术";
  if (names.includes("art") || names.includes("design") || names.includes("architecture")) return "设计";
  if (names.includes("business") || names.includes("nonfiction") || names.includes("politics") || names.includes("psychology") || names.includes("self-improvement")) return "社科";
  if (names.includes("literature")) return "文学";
  if (names.includes("fiction") || names.includes("romance")) return "小说";
  return "文学";
}

function mapResult(item, feedLabel) {
  if (!item || typeof item !== "object") return null;
  const id = String(item.id || "").trim();
  const title = String(item.name || "").trim();
  if (!id || !title) return null;

  const author = String(item.artistName || "").trim();
  const year = String(item.releaseDate || "").slice(0, 4);
  const stdCat = mapGenreToStandard(item.genres);
  const genreNames = (Array.isArray(item.genres) ? item.genres : [])
    .map((g) => String((g && g.name) || "").trim())
    .filter((n) => n && n.toLowerCase() !== "books");

  const tags = [];
  if (stdCat) tags.push(stdCat);
  if (/^(19|20)\d{2}$/.test(year)) tags.push(year);
  for (const gn of genreNames) {
    if (!tags.includes(gn) && tags.length < 4) tags.push(gn);
  }

  const descParts = [];
  if (genreNames.length > 0) descParts.push(genreNames.slice(0, 2).join(" · "));
  if (item.releaseDate) descParts.push(`出版日期 ${item.releaseDate}`);
  descParts.push(`Apple Books ${feedLabel}`);

  return {
    book_url: `applebooks:${id}`,
    title,
    authors: author ? [author] : [],
    channel: "publish",
    cover_url: upgradeArtwork(item.artworkUrl100),
    description: descParts.join(" · "),
    tags,
    latest_chapter: feedLabel,
    word_count: /^(19|20)\d{2}$/.test(year) ? year : "",
  };
}

async function fetchFeed(region, feed, limit) {
  const base = await loadBase();
  const url = `${base}/api/v2/${encodeURIComponent(region)}/books/${encodeURIComponent(feed)}/${limit}/books.json`;
  const cacheKey = `${base}|${region}|${feed}|${limit}`;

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
    return { error: cached.lastError || "Apple Books 榜单冷却中" };
  }

  let res;
  try {
    res = await fetch(url, {
      method: "GET",
      headers: { "User-Agent": USER_AGENT, Accept: "application/json" },
    });
  } catch (err) {
    if (cached && Array.isArray(cached.items) && cached.items.length > 0 && now - cached.ts < STALE_TTL_MS) {
      return cached.items;
    }
    return { error: `无法连接 Apple Books 榜单：${err && err.message ? err.message : err}` };
  }

  if (res.status === 429 || res.status >= 500) {
    const errMsg = `Apple Books 榜单暂时不可用 (HTTP ${res.status})`;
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
    return { error: `Apple Books 榜单请求失败 (HTTP ${res.status})` };
  }

  let data;
  try {
    data = await res.json();
  } catch {
    return { error: "Apple Books 榜单返回了无法解析的数据" };
  }

  const items = Array.isArray(data && data.feed && data.feed.results) ? data.feed.results : [];
  if (items.length > 0) {
    cache[cacheKey] = { ok: true, ts: now, items };
    await saveCache(cache);
  }
  return items;
}

export async function charts() {
  return [
    { id: "popular", name: "热门", description: "Apple Books 畅销榜 (US)" },
    { id: "recommended", name: "推荐", description: "Apple Books 免费热榜 (US)" },
    { id: "newest", name: "新书", description: "Apple Books 新出版畅销书" },
    { id: "rating", name: "口碑", description: "Apple Books 热门精选" },
  ];
}

export async function categories() {
  return [
    { name: "国际畅销", url: "popular", kind: "chart" },
    { name: "免费热榜", url: "recommended", kind: "chart" },
    { name: "新书排行", url: "newest", kind: "chart" },
    { name: "热门精选", url: "rating", kind: "chart" },
    { name: "文学", url: "文学", channel: "publish", standard: "文学", kind: "category" },
    { name: "小说", url: "小说", channel: "publish", standard: "小说", kind: "category" },
    { name: "科幻", url: "科幻", channel: "publish", standard: "科幻", kind: "category" },
    { name: "悬疑", url: "悬疑", channel: "publish", standard: "悬疑", kind: "category" },
    { name: "历史", url: "历史", channel: "publish", standard: "历史", kind: "category" },
    { name: "社科", url: "社科", channel: "publish", standard: "社科", kind: "category" },
    { name: "技术", url: "技术", channel: "publish", standard: "技术", kind: "category" },
  ];
}

export async function chart(chartId = "popular", category = "", page = 1) {
  const key = String(chartId || "popular").trim().toLowerCase();
  const rawCat = String(category || "").trim().replace(/^q:/, "");
  const p = Math.max(1, Number(page) || 1);

  const feed = key === "recommended" ? "top-free" : "top-paid";
  const label = key === "recommended" ? "Top Free" : key === "newest" ? "New Releases" : "Top Paid";
  const raw = await fetchFeed("us", feed, 25);
  if (raw && raw.error) return raw;

  let list = raw.map((it) => ({ raw: it, book: mapResult(it, label) })).filter((x) => x.book);
  if (key === "newest") {
    list.sort((a, b) => String((b.raw && b.raw.releaseDate) || "").localeCompare(String((a.raw && a.raw.releaseDate) || "")));
  }
  let books = list.map((x) => x.book);

  if (rawCat && rawCat !== "all" && rawCat !== "全部") {
    const matched = books.filter((b) => Array.isArray(b.tags) && b.tags.includes(rawCat));
    if (matched.length > 0) books = matched;
  }

  const start = (p - 1) * 20;
  return books.slice(start, start + 20);
}

export async function discover(category = "popular", page = 1) {
  const key = String(category || "popular").trim();
  if (!key || key === "all" || key === "全部") {
    return chart("popular", "", page);
  }
  if (key === "popular" || key === "recommended" || key === "newest" || key === "rating") {
    return chart(key, "", page);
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
    for (const item of items) {
      const mapped = mapResult(item, "Top Paid");
      if (mapped && mapped.book_url === needle) {
        return mapped;
      }
    }
  }
  return { error: "未在本地缓存中找到该榜单条目" };
}
