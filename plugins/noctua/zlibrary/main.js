import { readFile, writeFile, unlink } from "node:fs/promises";
import { Buffer } from "node:buffer";

const DEFAULT_DOMAIN = "https://z-lib.gd";
const SESSION_PATH = "/data/session.json";
const MAX_DOWNLOAD_BYTES = 128 * 1024 * 1024;
const USER_AGENT = "Noctua-ZLibrary-Plugin/1.0";

function normalizeDomain(raw) {
  const trimmed = String(raw || "").trim().replace(/\/+$/, "");
  if (!trimmed) {
    return DEFAULT_DOMAIN;
  }
  const withScheme = /^https?:\/\//i.test(trimmed) ? trimmed : "https://" + trimmed;
  let parsed;
  try {
    parsed = new URL(withScheme);
  } catch {
    throw new Error("无效的镜像域名");
  }
  if ((parsed.protocol !== "https:" && parsed.protocol !== "http:") || !parsed.hostname || parsed.username || parsed.password) {
    throw new Error("镜像域名必须为有效的 HTTPS 地址");
  }
  return parsed.origin;
}

async function loadSession() {
  try {
    const raw = await readFile(SESSION_PATH, "utf8");
    const parsed = JSON.parse(raw);
    if (parsed && typeof parsed === "object") {
      return {
        domain: normalizeDomain(parsed.domain || DEFAULT_DOMAIN),
        userid: String(parsed.userid || "").trim(),
        userkey: String(parsed.userkey || "").trim(),
        email: String(parsed.email || "").trim(),
      };
    }
  } catch {
    // No saved session yet.
  }
  return { domain: DEFAULT_DOMAIN, userid: "", userkey: "", email: "" };
}

async function saveSession(session) {
  const payload = {
    domain: normalizeDomain(session.domain || DEFAULT_DOMAIN),
    userid: String(session.userid || "").trim(),
    userkey: String(session.userkey || "").trim(),
    email: String(session.email || "").trim(),
  };
  await writeFile(SESSION_PATH, JSON.stringify(payload), "utf8");
  return payload;
}

function isLoggedIn(session) {
  return Boolean(session && session.userid && session.userkey);
}

function authRequired() {
  return {
    needsAuth: true,
    message: "请先在「设置 → 书源与净化」登录 Z-Library 账号",
  };
}

function eapiHeaders(session, extra = {}) {
  const headers = {
    Accept: "application/json",
    source: "android",
    "User-Agent": USER_AGENT,
    ...extra,
  };
  if (session.userid) {
    headers["remix-userid"] = session.userid;
  }
  if (session.userkey) {
    headers["remix-userkey"] = session.userkey;
  }
  if (session.userid && session.userkey) {
    headers.Cookie = `remix_userid=${session.userid}; remix_userkey=${session.userkey}`;
  }
  return headers;
}

async function eapiRequest(session, method, path, params) {
  let url = session.domain + path;
  const init = {
    method,
    headers: eapiHeaders(session),
  };
  if (method === "GET") {
    if (params && params.toString()) {
      url += "?" + params.toString();
    }
  } else if (params) {
    init.headers["Content-Type"] = "application/x-www-form-urlencoded";
    init.body = params.toString();
  }
  const res = await fetch(url, init);
  const text = await res.text();
  let data;
  try {
    data = JSON.parse(text);
  } catch {
    if (res.status === 401 || res.status === 403) {
      return { _authError: true, error: `镜像返回 HTTP ${res.status}，请重新登录或更换镜像地址` };
    }
    throw new Error(`镜像返回了非 JSON 响应 (HTTP ${res.status})`);
  }
  if (res.status === 401 || (data && data.success === 0 && /not authorized|login|auth/i.test(String(data.error || "")))) {
    return { _authError: true, error: String(data.error || "登录状态已失效，请重新登录") };
  }
  return data;
}

function cleanText(raw) {
  return String(raw || "")
    .replace(/<[^>]+>/g, " ")
    .replace(/&nbsp;/gi, " ")
    .replace(/&amp;/gi, "&")
    .replace(/&lt;/gi, "<")
    .replace(/&gt;/gi, ">")
    .replace(/&quot;/gi, "\"")
    .replace(/&#39;/gi, "'")
    .replace(/\s+/g, " ")
    .trim();
}

function parseAuthors(raw) {
  const s = cleanText(raw);
  if (!s) {
    return [];
  }
  return s
    .split(/[;,]/)
    .map((x) => x.trim())
    .filter(Boolean)
    .slice(0, 4);
}

function absolutize(domain, raw) {
  const s = String(raw || "").trim();
  if (!s || s === "/img/cover-not-exists.png") {
    return "";
  }
  if (/^https?:\/\//i.test(s)) {
    return s;
  }
  if (s.startsWith("//")) {
    return "https:" + s;
  }
  if (s.startsWith("/")) {
    return domain + s;
  }
  return domain + "/" + s;
}

function formatSize(bytesVal, strVal) {
  const s = String(strVal || "").trim();
  if (s) {
    return s;
  }
  const n = Number(bytesVal);
  if (!Number.isFinite(n) || n <= 0) {
    return "";
  }
  if (n >= 1024 * 1024) {
    return (n / (1024 * 1024)).toFixed(1) + " MB";
  }
  if (n >= 1024) {
    return Math.round(n / 1024) + " KB";
  }
  return `${Math.round(n)} B`;
}

function formatScore(raw) {
  const n = Number(raw);
  if (!Number.isFinite(n) || n <= 0) {
    return "";
  }
  return n.toFixed(1);
}

function extractISBN(item) {
  const raw = item.isbn13 || item.isbn || item.isbn10 || "";
  if (Array.isArray(raw)) {
    return String(raw.find(Boolean) || "").trim();
  }
  return String(raw).trim();
}

function mapBook(item, domain) {
  const id = String(item.id ?? "").trim();
  const hash = String(item.hash ?? "").trim();
  const year = item.year && String(item.year) !== "0" ? String(item.year).trim() : "";
  const format = String(item.extension || "epub").trim().toLowerCase();
  const size = formatSize(item.filesize, item.filesizeString);
  const lang = String(item.language || "").trim();
  const interest = formatScore(item.interestScore);
  const quality = formatScore(item.qualityScore);
  const isbn = extractISBN(item);
  const tags = [];
  if (lang) tags.push(lang);
  if (year) tags.push(year);
  if (size) tags.push(size);
  if (interest) tags.push(`${interest}★`);
  if (typeof item.category === "string" && item.category.trim()) {
    tags.push(item.category.trim());
  }
  let metaLine = "";
  if (interest && quality) {
    metaLine = `${interest}★ · 品质 ${quality}`;
  } else if (interest) {
    metaLine = `${interest}★`;
  } else if (year) {
    metaLine = year;
  }
  return {
    book_url: id && hash ? `${id}:${hash}` : "",
    title: cleanText(item.title) || "未命名图书",
    authors: parseAuthors(item.author),
    isbn,
    cover_url: absolutize(domain, item.cover),
    description: cleanText(item.description),
    format,
    word_count: size,
    latest_chapter: metaLine,
    tags,
  };
}

function parseRef(ref) {
  const raw = String(ref || "").trim();
  const idx = raw.indexOf(":");
  if (idx <= 0 || idx === raw.length - 1 || raw.indexOf(":", idx + 1) !== -1) {
    throw new Error("无效的图书标识，需要 id:hash 格式");
  }
  return {
    id: raw.slice(0, idx),
    hash: raw.slice(idx + 1),
  };
}

export async function status() {
  const session = await loadSession();
  return {
    loggedIn: isLoggedIn(session),
    domain: session.domain,
    userId: session.userid,
    email: session.email,
  };
}

export async function setDomain(domain) {
  const session = await loadSession();
  session.domain = normalizeDomain(domain);
  const saved = await saveSession(session);
  return {
    ok: true,
    loggedIn: isLoggedIn(saved),
    domain: saved.domain,
    userId: saved.userid,
    email: saved.email,
  };
}

export async function login(email, password, domain) {
  const cleanEmail = String(email || "").trim();
  const cleanPass = String(password || "");
  if (!cleanEmail || !cleanPass) {
    return { error: "请输入邮箱和密码" };
  }
  const current = await loadSession();
  const targetDomain = normalizeDomain(domain || current.domain);
  const params = new URLSearchParams();
  params.set("email", cleanEmail);
  params.set("password", cleanPass);

  const data = await eapiRequest(
    { domain: targetDomain, userid: "", userkey: "", email: "" },
    "POST",
    "/eapi/user/login",
    params,
  );
  if (data._authError) {
    return { error: data.error || "登录失败，请检查账号或改用 Cookie 登录" };
  }
  if (data.success !== 1) {
    return { error: String(data.error || "登录被拒绝，请核对邮箱密码或更换镜像") };
  }
  const user = data.user || {};
  const userid = String(user.id ?? "").trim();
  const userkey = String(user.remix_userkey || user.remix_user_key || "").trim();
  if (!userid || !userkey) {
    return { error: "登录响应缺少会话凭据，请改用 remix_userid 与 remix_userkey 登录" };
  }
  const saved = await saveSession({
    domain: targetDomain,
    userid,
    userkey,
    email: cleanEmail,
  });
  return {
    ok: true,
    loggedIn: true,
    domain: saved.domain,
    userId: saved.userid,
    email: saved.email,
  };
}

export async function setSession(userid, userkey, domain) {
  const id = String(userid || "").trim();
  const key = String(userkey || "").trim();
  if (!id || !key) {
    return { error: "请输入 remix_userid 与 remix_userkey" };
  }
  const current = await loadSession();
  const saved = await saveSession({
    domain: normalizeDomain(domain || current.domain),
    userid: id,
    userkey: key,
    email: current.email,
  });
  return {
    ok: true,
    loggedIn: true,
    domain: saved.domain,
    userId: saved.userid,
    email: saved.email,
  };
}

export async function logout() {
  const current = await loadSession();
  try {
    await unlink(SESSION_PATH);
  } catch {
    // Already clean.
  }
  if (current.domain && current.domain !== DEFAULT_DOMAIN) {
    await saveSession({ domain: current.domain, userid: "", userkey: "", email: "" });
  }
  return { ok: true, loggedIn: false, domain: current.domain || DEFAULT_DOMAIN };
}

const CATEGORY_QUERY_MAP = {
  技术: "编程",
};

export async function charts() {
  return [
    { id: "popular", name: "热门" },
    { id: "recommended", name: "推荐" },
    { id: "newest", name: "新书" },
    { id: "rating", name: "口碑" },
  ];
}

export async function categories() {
  return [
    { name: "热门", url: "popular", kind: "chart" },
    { name: "推荐", url: "recommended", kind: "chart" },
    { name: "新书", url: "newest", kind: "chart" },
    { name: "口碑", url: "rating", kind: "chart" },
    { name: "文学", url: "q:文学", channel: "publish", standard: "文学", kind: "category" },
    { name: "小说", url: "q:小说", channel: "publish", standard: "小说", kind: "category" },
    { name: "科幻", url: "q:科幻", channel: "publish", standard: "科幻", kind: "category" },
    { name: "悬疑", url: "q:悬疑", channel: "publish", standard: "悬疑", kind: "category" },
    { name: "历史", url: "q:历史", channel: "publish", standard: "历史", kind: "category" },
    { name: "社科", url: "q:社科", channel: "publish", standard: "社科", kind: "category" },
    { name: "哲学", url: "q:哲学", channel: "publish", standard: "哲学", kind: "category" },
    { name: "技术", url: "q:编程", channel: "publish", standard: "技术", kind: "category" },
    { name: "设计", url: "q:设计", channel: "publish", standard: "设计", kind: "category" },
    { name: "玄幻", url: "q:玄幻", channel: "webnovel", standard: "玄幻", kind: "category" },
    { name: "仙侠", url: "q:仙侠", channel: "webnovel", standard: "仙侠", kind: "category" },
    { name: "都市", url: "q:都市", channel: "webnovel", standard: "都市", kind: "category" },
    { name: "轻小说", url: "q:轻小说", channel: "webnovel", standard: "轻小说", kind: "category" },
  ];
}

export async function search(query, page = 1, order = "popular") {
  const session = await loadSession();
  if (!isLoggedIn(session)) {
    return authRequired();
  }
  const q = String(query || "").trim();
  if (!q) {
    return [];
  }
  const params = new URLSearchParams();
  params.set("message", q);
  params.set("page", String(Math.max(1, Number(page) || 1)));
  params.set("limit", "20");
  params.set("order", String(order || "popular"));
  const data = await eapiRequest(session, "POST", "/eapi/book/search", params);
  if (data._authError) {
    return authRequired();
  }
  if (data.success !== 1) {
    return { error: String(data.error || "Z-Library 搜索失败") };
  }
  return (Array.isArray(data.books) ? data.books : [])
    .map((item) => mapBook(item, session.domain))
    .filter((b) => b.book_url !== "");
}

export async function discover(category = "recommended", page = 1) {
  const session = await loadSession();
  if (!isLoggedIn(session)) {
    return authRequired();
  }
  const cat = String(category || "recommended").trim();
  if (!cat || cat === "all" || cat === "全部") {
    return discover("recommended", page);
  }
  if (cat.startsWith("q:")) {
    const term = cat.slice(2).trim();
    return search(CATEGORY_QUERY_MAP[term] || term, page, "popular");
  }
  if (cat === "newest") {
    return search("2025", page, "year");
  }
  if (cat !== "popular" && cat !== "trending" && cat !== "rating" && cat !== "recommended") {
    return search(CATEGORY_QUERY_MAP[cat] || cat, page, "popular");
  }
  const path = cat === "popular" || cat === "trending" || cat === "rating"
    ? "/eapi/book/most-popular"
    : "/eapi/user/book/recommended";
  const data = await eapiRequest(session, "GET", path, null);
  if (data._authError) {
    return authRequired();
  }
  if (data.success !== 1) {
    return { error: String(data.error || "获取 Z-Library 书单失败") };
  }
  const books = (Array.isArray(data.books) ? data.books : [])
    .map((item) => mapBook(item, session.domain))
    .filter((b) => b.book_url !== "");
  if (cat === "rating") {
    books.sort((a, b) => parseFloat(b.latest_chapter || "0") - parseFloat(a.latest_chapter || "0"));
  }
  return books;
}

export async function chart(chartId = "popular", category = "", page = 1) {
  const key = String(chartId || "popular").trim().toLowerCase();
  const rawCat = String(category || "").trim();
  if (!rawCat || rawCat === "all" || rawCat === "全部") {
    return discover(key || "popular", page);
  }
  const stripped = rawCat.startsWith("q:") ? rawCat.slice(2).trim() : rawCat;
  const query = CATEGORY_QUERY_MAP[stripped] || stripped;
  let order = "popular";
  if (key === "newest") {
    order = "year";
  } else if (key === "recommended") {
    order = "bestmatch";
  }
  const res = await search(query, page, order);
  if (key === "rating" && Array.isArray(res)) {
    res.sort((a, b) => parseFloat(b.latest_chapter || "0") - parseFloat(a.latest_chapter || "0"));
  }
  return res;
}

export async function getDetail(ref) {
  const session = await loadSession();
  if (!isLoggedIn(session)) {
    return authRequired();
  }
  const { id, hash } = parseRef(ref);
  const path = `/eapi/book/${encodeURIComponent(id)}/${encodeURIComponent(hash)}`;
  const data = await eapiRequest(session, "GET", path, null);
  if (data._authError) {
    return authRequired();
  }
  if (data.success !== 1 || !data.book) {
    return { error: String(data.error || "无法获取图书详情") };
  }
  const item = { id, hash, ...data.book };
  return mapBook(item, session.domain);
}

export async function download(ref, destPath) {
  const session = await loadSession();
  if (!isLoggedIn(session)) {
    return authRequired();
  }
  const { id, hash } = parseRef(ref);
  const fileInfoPath = `/eapi/book/${encodeURIComponent(id)}/${encodeURIComponent(hash)}/file`;
  const data = await eapiRequest(session, "GET", fileInfoPath, null);
  if (data._authError) {
    return authRequired();
  }
  if (data.success !== 1) {
    return { error: String(data.error || "无法获取下载链接（可能达到每日限额）") };
  }
  const rawLink =
    (data.file && data.file.downloadLink) ||
    data.downloadLink ||
    data.url ||
    data.link ||
    "";
  if (!rawLink) {
    return { error: "Z-Library 未返回文件下载地址" };
  }
  const downloadURL = absolutize(session.domain, rawLink);
  const res = await fetch(downloadURL, {
    method: "GET",
    headers: eapiHeaders(session, { Accept: "*/*" }),
  });
  if (!res.ok) {
    return { error: `文件下载失败 (HTTP ${res.status})` };
  }
  const ab = await res.arrayBuffer();
  if (!ab || ab.byteLength === 0) {
    return { error: "下载的文件为空" };
  }
  if (ab.byteLength > MAX_DOWNLOAD_BYTES) {
    return { error: "文件超过 128 MB 大小限制" };
  }
  await writeFile(destPath, Buffer.from(ab));
  let format = String((data.file && data.file.extension) || "").trim().toLowerCase();
  if (!format) {
    const cd = res.headers.get("content-disposition") || "";
    const m = cd.match(/\.([a-zA-Z0-9]{2,6})["';\s]?/);
    if (m) {
      format = m[1].toLowerCase();
    }
  }
  return { path: destPath, format };
}
