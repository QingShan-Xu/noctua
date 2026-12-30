import { readFile, writeFile, unlink } from "node:fs/promises";

const DEFAULT_BASE = "https://openlibrary.org";
const COVER_BASE = "https://covers.openlibrary.org";
const CONFIG_PATH = "/data/config.json";
const CACHE_PATH = "/data/cache.json";
const FRESH_TTL_MS = 6 * 60 * 60 * 1000;
const STALE_TTL_MS = 24 * 60 * 60 * 1000;
const BACKOFF_TTL_MS = 5 * 60 * 1000;
const MAX_CACHE_KEYS = 36;
const USER_AGENT = "Noctua-OpenLibrary-Charts/1.0";

const TRENDING_PERIODS = {
  popular: "daily",
  trending: "daily",
  recommended: "weekly",
  newest: "monthly",
  rating: "yearly",
};

const SUBJECT_SLUGS = {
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

function pickISBN(work) {
  const candidates = [];
  if (work && work.availability && work.availability.isbn) {
    candidates.push(work.availability.isbn);
  }
  if (Array.isArray(work && work.isbn)) {
    candidates.push(...work.isbn);
  }
  for (const raw of candidates) {
    const digits = String(raw || "").replace(/[^0-9Xx]/g, "");
    if (digits.length === 13) return digits;
  }
  for (const raw of candidates) {
    const digits = String(raw || "").replace(/[^0-9Xx]/g, "");
    if (digits.length === 10) return digits;
  }
  return "";
}

function mapWork(work, forcedCategory) {
  if (!work || typeof work !== "object") return null;
  const key = String(work.key || "").trim();
  const title = String(work.title || "").trim();
  if (!key || !title) return null;

  let authors = [];
  if (Array.isArray(work.author_name)) {
    authors = work.author_name.map((a) => String(a || "").trim()).filter(Boolean);
  } else if (Array.isArray(work.authors)) {
    authors = work.authors
      .map((a) => (typeof a === "string" ? a.trim() : String((a && a.name) || "").trim()))
      .filter(Boolean);
  }

  const coverID = Number(work.cover_i || work.cover_id || 0);
  const isbn = pickISBN(work);
  let coverURL = "";
  if (coverID > 0) {
    coverURL = `${COVER_BASE}/b/id/${coverID}-L.jpg`;
  } else if (isbn) {
    coverURL = `${COVER_BASE}/b/isbn/${encodeURIComponent(isbn)}-L.jpg?default=false`;
  }

  const year = Number(work.first_publish_year || 0);
  const cat = forcedCategory || "文学";
  const tags = [cat];
  if (year >= 1400 && year <= 2100) tags.push(String(year));
  if (Array.isArray(work.subject)) {
    for (const s of work.subject) {
      const name = String(s || "").trim();
      if (name && !tags.includes(name) && tags.length < 4) tags.push(name);
    }
  }

  const editionCount = Number(work.edition_count || 0);
  const descParts = [];
  if (year >= 1400 && year <= 2100) descParts.push(`首版 ${year}`);
  if (editionCount > 0) descParts.push(`${editionCount} 个馆藏版本`);
  descParts.push("Open Library 全球开放书目");

  return {
    book_url: `openlibrary:${key}`,
    title,
    authors,
    isbn,
    channel: "publish",
    cover_url: coverURL,
    description: descParts.join(" · "),
    tags,
    latest_chapter: editionCount > 0 ? `${editionCount} 版` : "Open Library",
    word_count: year >= 1400 && year <= 2100 ? String(year) : "",
  };
}

async function fetchJSON(path, cacheKey) {
  const base = await loadBase();
  const url = `${base}${path}`;
  const fullKey = `${base}|${cacheKey}`;

  const cache = await loadCache();
  const cached = cache[fullKey];
  const now = Date.now();
  if (cached && cached.ok && Array.isArray(cached.items) && now - cached.ts < FRESH_TTL_MS) {
    return cached.items;
  }
  if (cached && cached.backoffUntil && now < cached.backoffUntil) {
    if (Array.isArray(cached.items) && cached.items.length > 0 && now - cached.ts < STALE_TTL_MS) {
      return cached.items;
    }
    return { error: cached.lastError || "Open Library 榜单冷却中" };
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
    return { error: `无法连接 Open Library：${err && err.message ? err.message : err}` };
  }

  if (res.status === 429 || res.status >= 500) {
    const errMsg = `Open Library 暂时不可用 (HTTP ${res.status})`;
    cache[fullKey] = {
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
    return { error: `Open Library 请求失败 (HTTP ${res.status})` };
  }

  let data;
  try {
    data = await res.json();
  } catch {
    return { error: "Open Library 返回了无法解析的数据" };
  }

  const works = Array.isArray(data && data.works) ? data.works : [];
  if (works.length > 0) {
    cache[fullKey] = { ok: true, ts: now, items: works };
    await saveCache(cache);
  }
  return works;
}

export async function charts() {
  return [
    { id: "popular", name: "热门", description: "Open Library 今日趋势榜" },
    { id: "recommended", name: "推荐", description: "Open Library 本周趋势榜" },
    { id: "newest", name: "新书", description: "Open Library 本月趋势榜" },
    { id: "rating", name: "口碑", description: "Open Library 年度经典榜" },
  ];
}

export async function categories() {
  return [
    { name: "今日趋势", url: "popular", kind: "chart" },
    { name: "本周趋势", url: "recommended", kind: "chart" },
    { name: "本月趋势", url: "newest", kind: "chart" },
    { name: "年度经典", url: "rating", kind: "chart" },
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
  const rawCat = String(category || "").trim().replace(/^q:/, "");
  if (rawCat && rawCat !== "all" && rawCat !== "全部") {
    const slug = SUBJECT_SLUGS[rawCat];
    if (slug) {
      const offset = (p - 1) * 20;
      const works = await fetchJSON(`/subjects/${encodeURIComponent(slug)}.json?limit=20&offset=${offset}`, `subject:${slug}:${p}`);
      if (works && works.error) return works;
      return works.map((w) => mapWork(w, rawCat)).filter(Boolean);
    }
  }

  const key = String(chartId || "popular").trim().toLowerCase();
  const period = TRENDING_PERIODS[key] || "daily";
  const works = await fetchJSON(`/trending/${period}.json?limit=20&page=${p}`, `trending:${period}:${p}`);
  if (works && works.error) return works;
  return works.map((w) => mapWork(w, "")).filter(Boolean);
}

export async function discover(category = "popular", page = 1) {
  const key = String(category || "popular").trim();
  if (!key || key === "all" || key === "全部") {
    return chart("popular", "", page);
  }
  if (TRENDING_PERIODS[key.toLowerCase()]) {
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
      const mapped = mapWork(item, "");
      if (mapped && mapped.book_url === needle) {
        return mapped;
      }
    }
  }
  return { error: "未在本地缓存中找到该榜单条目" };
}
