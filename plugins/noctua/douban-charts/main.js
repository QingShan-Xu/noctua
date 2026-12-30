import { readFile, writeFile, unlink } from "node:fs/promises";

const DEFAULT_BASE = "https://m.douban.com";
const CONFIG_PATH = "/data/config.json";
const CACHE_PATH = "/data/cache.json";
const FRESH_TTL_MS = 6 * 60 * 60 * 1000;
const STALE_TTL_MS = 24 * 60 * 60 * 1000;
const BACKOFF_TTL_MS = 10 * 60 * 1000;
const MAX_CACHE_KEYS = 40;
const USER_AGENT =
  "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1";

const COLLECTION_SLUGS = {
  popular: ["book_bestseller", "book_hot"],
  trending: ["book_hot", "book_bestseller"],
  recommended: ["book_fiction", "book_nonfiction"],
  newest: ["book_latest"],
  rating: ["book_top250", "book_score"],
};

const FICTION_CATEGORIES = new Set(["文学", "小说", "科幻", "悬疑", "玄幻", "仙侠", "都市", "轻小说"]);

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

function extractYear(item) {
  for (const field of [item.year, item.release_date, item.card_subtitle, item.info]) {
    const m = String(field || "").match(/\b(19|20)\d{2}\b/);
    if (m) return m[0];
  }
  return "";
}

function extractAuthors(item) {
  if (Array.isArray(item.author) && item.author.length > 0) {
    return item.author.map((a) => String(a || "").trim()).filter(Boolean);
  }
  const sub = String(item.card_subtitle || item.info || "").trim();
  if (!sub) return [];
  const first = sub.split("/")[0].trim();
  if (!first || /^\d{4}/.test(first)) return [];
  return [first];
}

function inferCategory(item, fallback) {
  const tagText = (Array.isArray(item.tags) ? item.tags.map((t) => (typeof t === "string" ? t : t && t.name)).join(" ") : "") +
    " " +
    String(item.card_subtitle || "") +
    " " +
    String(item.description || "");
  if (tagText.includes("科幻")) return "科幻";
  if (tagText.includes("悬疑") || tagText.includes("推理") || tagText.includes("侦探")) return "悬疑";
  if (tagText.includes("历史") || tagText.includes("传记")) return "历史";
  if (tagText.includes("哲学")) return "哲学";
  if (tagText.includes("编程") || tagText.includes("计算机") || tagText.includes("算法") || tagText.includes("科技")) return "技术";
  if (tagText.includes("设计") || tagText.includes("建筑") || tagText.includes("艺术")) return "设计";
  if (tagText.includes("社会") || tagText.includes("社科") || tagText.includes("经济") || tagText.includes("心理")) return "社科";
  if (tagText.includes("文学") || tagText.includes("散文") || tagText.includes("随笔")) return "文学";
  if (tagText.includes("小说")) return "小说";
  return fallback || "文学";
}

function mapItem(item, fallbackCategory) {
  if (!item || typeof item !== "object") return null;
  const id = String(item.id || "").trim();
  const title = String(item.title || "").trim();
  if (!id || !title) return null;

  const cover = String((item.cover && item.cover.url) || item.cover_url || "").trim().replace(/^http:\/\//i, "https://");
  const ratingVal = Number((item.rating && item.rating.value) || 0);
  const ratingCount = Number((item.rating && item.rating.count) || 0);
  const score = ratingVal > 0 ? `${ratingVal.toFixed(1)}★` : "豆瓣榜单";
  const countStr = ratingCount >= 10000 ? `${(ratingCount / 10000).toFixed(1)}万人评价` : ratingCount > 0 ? `${ratingCount}人评价` : "";

  const cat = fallbackCategory || inferCategory(item, "文学");
  const year = extractYear(item);
  const tags = [];
  if (cat) tags.push(cat);
  if (year) tags.push(year);
  if (Array.isArray(item.tags)) {
    for (const t of item.tags) {
      const name = typeof t === "string" ? t.trim() : String((t && t.name) || "").trim();
      if (name && !tags.includes(name) && tags.length < 5) tags.push(name);
    }
  }

  const desc = String(item.description || "").replace(/\s+/g, " ").trim() ||
    String(item.card_subtitle || item.info || "").replace(/\s+/g, " ").trim();

  return {
    book_url: `douban:${id}`,
    title,
    authors: extractAuthors(item),
    isbn: String(item.isbn || "").trim(),
    channel: "publish",
    cover_url: cover,
    description: desc,
    tags,
    latest_chapter: score,
    word_count: countStr,
  };
}

async function fetchCollection(slug, start, count) {
  const base = await loadBase();
  const url = `${base}/rexxar/api/v2/subject_collection/${encodeURIComponent(slug)}/items?start=${start}&count=${count}`;
  const cacheKey = `${base}|${slug}|${start}|${count}`;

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
    return { error: cached.lastError || "豆瓣榜单暂时限流冷却中" };
  }

  let res;
  try {
    res = await fetch(url, {
      method: "GET",
      headers: {
        "User-Agent": USER_AGENT,
        Accept: "application/json, text/plain, */*",
        Referer: `${base}/`,
      },
    });
  } catch (err) {
    if (cached && Array.isArray(cached.items) && cached.items.length > 0 && now - cached.ts < STALE_TTL_MS) {
      return cached.items;
    }
    return { error: `无法连接豆瓣读书榜单：${err && err.message ? err.message : err}` };
  }

  if (res.status === 429 || res.status === 403 || res.status === 418 || res.status >= 500) {
    const errMsg = `豆瓣读书榜单暂时不可用 (HTTP ${res.status})`;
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
    return { error: `豆瓣读书榜单请求失败 (HTTP ${res.status})` };
  }

  let data;
  try {
    data = await res.json();
  } catch {
    return { error: "豆瓣读书榜单返回了无法解析的数据" };
  }

  const items = Array.isArray(data && data.subject_collection_items) ? data.subject_collection_items : [];
  if (items.length > 0) {
    cache[cacheKey] = { ok: true, ts: now, items };
    await saveCache(cache);
  }
  return items;
}

function interleave(a, b) {
  const out = [];
  const seen = new Set();
  const maxLen = Math.max(a.length, b.length);
  for (let i = 0; i < maxLen; i++) {
    for (const list of [a, b]) {
      if (i < list.length) {
        const item = list[i];
        if (item && !seen.has(item.book_url)) {
          seen.add(item.book_url);
          out.push(item);
        }
      }
    }
  }
  return out;
}

export async function charts() {
  return [
    { id: "popular", name: "热门", description: "豆瓣畅销与热门图书榜" },
    { id: "recommended", name: "推荐", description: "豆瓣虚构与非虚构精选" },
    { id: "newest", name: "新书", description: "豆瓣新书速递" },
    { id: "rating", name: "口碑", description: "豆瓣读书 Top 250" },
  ];
}

export async function categories() {
  return [
    { name: "热门畅销", url: "popular", kind: "chart" },
    { name: "虚构非虚构", url: "recommended", kind: "chart" },
    { name: "新书速递", url: "newest", kind: "chart" },
    { name: "豆瓣 Top 250", url: "rating", kind: "chart" },
    { name: "文学", url: "文学", channel: "publish", standard: "文学", kind: "category" },
    { name: "小说", url: "小说", channel: "publish", standard: "小说", kind: "category" },
    { name: "科幻", url: "科幻", channel: "publish", standard: "科幻", kind: "category" },
    { name: "悬疑", url: "悬疑", channel: "publish", standard: "悬疑", kind: "category" },
    { name: "历史", url: "历史", channel: "publish", standard: "历史", kind: "category" },
    { name: "社科", url: "社科", channel: "publish", standard: "社科", kind: "category" },
    { name: "哲学", url: "哲学", channel: "publish", standard: "哲学", kind: "category" },
    { name: "技术", url: "技术", channel: "publish", standard: "技术", kind: "category" },
    { name: "设计", url: "设计", channel: "publish", standard: "设计", kind: "category" },
  ];
}

export async function chart(chartId = "popular", category = "", page = 1) {
  const p = Math.max(1, Number(page) || 1);
  const start = (p - 1) * 20;
  const rawCat = String(category || "").trim().replace(/^q:/, "");

  if (rawCat && rawCat !== "all" && rawCat !== "全部") {
    const slug = FICTION_CATEGORIES.has(rawCat) ? "book_fiction" : "book_nonfiction";
    const items = await fetchCollection(slug, start, 20);
    if (items && items.error) return items;
    const mapped = items.map((it) => mapItem(it, "")).filter(Boolean);
    const exact = mapped.filter((b) => {
      const hay = `${b.title} ${b.description} ${(b.tags || []).join(" ")}`;
      return hay.includes(rawCat);
    });
    if (exact.length >= 3) {
      return exact.map((b) => ({ ...b, tags: [rawCat, ...(b.tags || []).filter((t) => t !== rawCat)] }));
    }
    return mapped;
  }

  const key = String(chartId || "popular").trim().toLowerCase();
  if (key === "recommended") {
    const [fic, nonfic] = await Promise.all([
      fetchCollection("book_fiction", (p - 1) * 10, 10),
      fetchCollection("book_nonfiction", (p - 1) * 10, 10),
    ]);
    const listA = Array.isArray(fic) ? fic.map((it) => mapItem(it, "")).filter(Boolean) : [];
    const listB = Array.isArray(nonfic) ? nonfic.map((it) => mapItem(it, "")).filter(Boolean) : [];
    if (listA.length === 0 && listB.length === 0) {
      return (fic && fic.error && fic) || (nonfic && nonfic.error && nonfic) || [];
    }
    return interleave(listA, listB);
  }

  const slugs = COLLECTION_SLUGS[key] || COLLECTION_SLUGS.popular;
  let lastErr = null;
  for (const slug of slugs) {
    const res = await fetchCollection(slug, start, 20);
    if (Array.isArray(res) && res.length > 0) {
      return res.map((it) => mapItem(it, "")).filter(Boolean);
    }
    if (res && res.error) lastErr = res;
  }
  return lastErr || [];
}

export async function discover(category = "popular", page = 1) {
  const key = String(category || "popular").trim();
  if (!key || key === "all" || key === "全部") {
    return chart("popular", "", page);
  }
  if (COLLECTION_SLUGS[key.toLowerCase()]) {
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
    for (const item of items) {
      const mapped = mapItem(item, "");
      if (mapped && mapped.book_url === needle) {
        return mapped;
      }
    }
  }
  return { error: "未在本地缓存中找到该榜单条目" };
}
