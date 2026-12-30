import { readFile, writeFile, unlink } from "node:fs/promises";
import { Buffer } from "node:buffer";

const DEFAULT_DOMAIN = "https://z-lib.gd";
const CONFIG_PATH = "/data/config.json";
const LEGACY_SESSION_PATH = "/data/session.json";
const MAX_DOWNLOAD_BYTES = 128 * 1024 * 1024;
const USER_AGENT = "Noctua-ZLibrary-Plugin/1.2";
const QUOTA_CACHE_TTL_MS = 5 * 60 * 1000;
const DEFAULT_DOWNLOAD_RETRIES = 3;
const RETRY_BASE_MS = 350;

// Built-in mirror candidates ported from internal/zlib/domain_policy.go.
const BUILTIN_MIRRORS = [
  "https://z-lib.gd",
  "https://z-lib.gl",
  "https://z-library.ec",
  "https://zlib.bz",
  "https://z-lib.by",
  "https://z-library.qa",
  "https://z-library.website",
  "https://article.sk",
  "https://articles.sk",
];

function secretGet(key) {
  if (typeof noctua !== "undefined" && noctua.secrets) {
    return String(noctua.secrets.get(key) || "").trim();
  }
  return "";
}

function secretSet(key, val) {
  if (typeof noctua !== "undefined" && noctua.secrets) {
    const clean = String(val || "").trim();
    if (clean) {
      noctua.secrets.set(key, clean);
    } else {
      noctua.secrets.delete(key);
    }
  }
}

function secretClear() {
  if (typeof noctua !== "undefined" && noctua.secrets) {
    noctua.secrets.clear();
  }
}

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

function isLoopbackOrigin(origin) {
  try {
    const h = new URL(origin).hostname.toLowerCase();
    return h === "127.0.0.1" || h === "localhost" || h === "::1" || h === "[::1]";
  } catch {
    return false;
  }
}

async function loadConfig() {
  try {
    const raw = await readFile(CONFIG_PATH, "utf8");
    const parsed = JSON.parse(raw);
    if (parsed && typeof parsed === "object") {
      const cfg = {
        domain: parsed.domain ? normalizeDomain(parsed.domain) : DEFAULT_DOMAIN,
        personalDomains: Array.isArray(parsed.personalDomains) ? parsed.personalDomains.filter(Boolean) : [],
        fallbackMirrors: Array.isArray(parsed.fallbackMirrors) ? parsed.fallbackMirrors.filter(Boolean) : [],
        quota: parsed.quota && typeof parsed.quota === "object" ? parsed.quota : null,
      };
      return cfg;
    }
  } catch {
    // No saved config yet.
  }
  return { domain: DEFAULT_DOMAIN, personalDomains: [], fallbackMirrors: [], quota: null };
}

async function saveConfig(patch) {
  const cur = await loadConfig();
  const next = {
    domain: patch.domain ? normalizeDomain(patch.domain) : cur.domain,
    personalDomains: Array.isArray(patch.personalDomains) ? patch.personalDomains : cur.personalDomains,
    fallbackMirrors: Array.isArray(patch.fallbackMirrors) ? patch.fallbackMirrors : cur.fallbackMirrors,
    quota: patch.quota !== undefined ? patch.quota : cur.quota,
  };
  await writeFile(CONFIG_PATH, JSON.stringify(next), "utf8");
  return next;
}

async function loadSession() {
  const cfg = await loadConfig();
  let domain = cfg.domain;
  let userid = secretGet("userid");
  let userkey = secretGet("userkey");
  let email = secretGet("email");

  // Seamless one-time migration from legacy plaintext /data/session.json to host secrets vault.
  if (!userid || !userkey) {
    try {
      const raw = await readFile(LEGACY_SESSION_PATH, "utf8");
      const parsed = JSON.parse(raw);
      if (parsed && typeof parsed === "object") {
        if (parsed.domain) {
          const savedCfg = await saveConfig({ domain: parsed.domain });
          domain = savedCfg.domain;
        }
        const legId = String(parsed.userid || "").trim();
        const legKey = String(parsed.userkey || "").trim();
        const legEmail = String(parsed.email || "").trim();
        if (legId && legKey) {
          secretSet("userid", legId);
          secretSet("userkey", legKey);
          secretSet("email", legEmail);
          userid = legId;
          userkey = legKey;
          email = legEmail;
        }
        try {
          await unlink(LEGACY_SESSION_PATH);
        } catch {
          // Ignore cleanup errors.
        }
      }
    } catch {
      // No legacy session file.
    }
  }

  return {
    domain,
    userid,
    userkey,
    email,
    personalDomains: cfg.personalDomains,
    fallbackMirrors: cfg.fallbackMirrors,
    quota: cfg.quota,
  };
}

async function saveSession(session) {
  const cfg = await saveConfig({ domain: session.domain || DEFAULT_DOMAIN });
  const userid = String(session.userid || "").trim();
  const userkey = String(session.userkey || "").trim();
  const email = String(session.email || "").trim();
  secretSet("userid", userid);
  secretSet("userkey", userkey);
  secretSet("email", email);
  try {
    await unlink(LEGACY_SESSION_PATH);
  } catch {
    // Already removed.
  }
  return {
    domain: cfg.domain,
    userid,
    userkey,
    email,
    personalDomains: cfg.personalDomains,
    fallbackMirrors: cfg.fallbackMirrors,
    quota: cfg.quota,
  };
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

function isChallengeHTML(text) {
  const lower = String(text || "").slice(0, 8192).toLowerCase();
  return (
    lower.includes("cf-browser-verification") ||
    lower.includes("just a moment...") ||
    lower.includes("attention required! | cloudflare") ||
    lower.includes("checking your browser") ||
    lower.includes("ddos-guard") ||
    lower.includes("__diamwall") ||
    lower.includes("diamwall") ||
    lower.includes("challenge-platform")
  );
}

function isBotProtectionResponse(status, headers, text) {
  if (status === 403 || status === 429 || status === 503) {
    const server = String(headers.get("server") || "").toLowerCase();
    if (server.includes("cloudflare") || server.includes("ddos-guard") || headers.get("cf-mitigated")) {
      return true;
    }
  }
  return isChallengeHTML(text);
}

function isRetryableStatus(status) {
  return status === 502 || status === 503 || status === 504;
}

function sleep(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

function sameOrigin(urlStr, baseOrigin) {
  try {
    const u = new URL(urlStr);
    const b = new URL(baseOrigin);
    return u.protocol === b.protocol && u.host.toLowerCase() === b.host.toLowerCase();
  } catch {
    return false;
  }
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

// Probe one mirror origin via unauthenticated GET /eapi/info/domains (ported from internal/zlib/domain_probe.go).
async function probeSingleMirror(rawOrigin) {
  let origin;
  try {
    origin = normalizeDomain(rawOrigin);
  } catch {
    return { domain: String(rawOrigin || ""), status: "invalid_domain", healthy: false, zlibEapi: false };
  }
  const ctrl = new AbortController();
  const timer = setTimeout(() => ctrl.abort(), 6500);
  try {
    const res = await fetch(origin + "/eapi/info/domains", {
      method: "GET",
      headers: { Accept: "application/json", "User-Agent": USER_AGENT },
      signal: ctrl.signal,
    });
    const text = await res.text();
    if (isBotProtectionResponse(res.status, res.headers, text)) {
      const kind = text.toLowerCase().includes("diamwall") ? "diamwall_blocked" : "challenged";
      return { domain: origin, status: kind, httpStatus: res.status, healthy: false, zlibEapi: false };
    }
    if (!res.ok) {
      return { domain: origin, status: "http_error", httpStatus: res.status, healthy: false, zlibEapi: false };
    }
    let data;
    try {
      data = JSON.parse(text);
    } catch {
      return { domain: origin, status: "http_error", httpStatus: res.status, healthy: false, zlibEapi: false };
    }
    const zlibEapi = Boolean(data && data.success === 1 && Array.isArray(data.domains));
    const discovered = [];
    if (zlibEapi) {
      for (const item of data.domains) {
        const raw = typeof item === "string" ? item : item && (item.domain || item.url);
        if (raw) {
          try {
            discovered.push(normalizeDomain(raw));
          } catch {
            // Skip malformed entry.
          }
        }
      }
    }
    return {
      domain: origin,
      status: zlibEapi ? "healthy" : "unverified",
      httpStatus: res.status,
      healthy: zlibEapi,
      zlibEapi,
      discovered,
    };
  } catch (err) {
    return {
      domain: origin,
      status: "network_error",
      detail: String(err && err.message ? err.message : err),
      healthy: false,
      zlibEapi: false,
    };
  } finally {
    clearTimeout(timer);
  }
}

function buildMirrorCandidates(session, customList) {
  const seen = new Set();
  const out = [];
  const push = (raw) => {
    if (!raw) return;
    try {
      const norm = normalizeDomain(raw);
      if (!seen.has(norm)) {
        seen.add(norm);
        out.push(norm);
      }
    } catch {
      // Ignore invalid origin.
    }
  };
  if (Array.isArray(customList) && customList.length > 0) {
    for (const c of customList) push(c);
    return out;
  }
  if (session) {
    for (const d of session.personalDomains || []) push(d);
    for (const d of session.fallbackMirrors || []) push(d);
  }
  // Never mix public built-in mirrors when explicitly running against local loopback test mirrors
  // unless fallbackMirrors were explicitly supplied.
  if (session && isLoopbackOrigin(session.domain) && (!session.fallbackMirrors || session.fallbackMirrors.length === 0)) {
    return out;
  }
  for (const d of BUILTIN_MIRRORS) push(d);
  return out;
}

async function findHealthyMirror(session, excludeOrigin) {
  const candidates = buildMirrorCandidates(session).filter((d) => d !== excludeOrigin);
  if (candidates.length === 0) {
    return null;
  }
  // Probe concurrently and pick the first healthy Z-Library EAPI host.
  const probes = candidates.map((origin) =>
    probeSingleMirror(origin).then((res) => {
      if (res.healthy && res.zlibEapi) {
        return res;
      }
      throw new Error(res.status || "unhealthy");
    }),
  );
  try {
    return await Promise.any(probes);
  } catch {
    return null;
  }
}

async function eapiRequestOnce(session, method, path, params) {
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
  let res;
  try {
    res = await fetch(url, init);
  } catch (err) {
    return { _transportError: true, error: `无法连接镜像 ${session.domain}: ${err && err.message ? err.message : err}` };
  }
  const text = await res.text();
  if (isBotProtectionResponse(res.status, res.headers, text)) {
    return { _transportError: true, _botBlocked: true, error: `镜像 ${session.domain} 触发反爬验证 (HTTP ${res.status})` };
  }
  if (isRetryableStatus(res.status)) {
    return { _transportError: true, error: `镜像暂时不可用 (HTTP ${res.status})` };
  }
  let data;
  try {
    data = JSON.parse(text);
  } catch {
    if (res.status === 401 || res.status === 403) {
      return { _authError: true, error: `镜像返回 HTTP ${res.status}，请重新登录或更换镜像地址` };
    }
    return { _transportError: true, error: `镜像返回了非 JSON 响应 (HTTP ${res.status})` };
  }
  if (res.status === 401 || (data && data.success === 0 && /not authorized|login|auth/i.test(String(data.error || "")))) {
    return { _authError: true, error: String(data.error || "登录状态已失效，请重新登录") };
  }
  return data;
}

async function eapiRequest(session, method, path, params, allowFailover = true) {
  const first = await eapiRequestOnce(session, method, path, params);
  if (!first._transportError || !allowFailover) {
    return first;
  }
  const healthy = await findHealthyMirror(session, session.domain);
  if (!healthy || !healthy.domain) {
    return first;
  }
  session.domain = healthy.domain;
  try {
    await saveConfig({ domain: healthy.domain });
  } catch {
    // Non-fatal persistence error during failover.
  }
  return eapiRequestOnce(session, method, path, params);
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

function parseIntSafe(raw) {
  if (raw === null || raw === undefined || raw === "") {
    return 0;
  }
  const n = Number.parseInt(String(raw), 10);
  return Number.isFinite(n) && n >= 0 ? n : 0;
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

// Fetch user profile & daily download quota (ported from internal/zlib/eapi_profile.go).
async function refreshUserProfile(session) {
  if (!isLoggedIn(session)) {
    return null;
  }
  const data = await eapiRequest(session, "GET", "/eapi/user/profile", null);
  if (data._authError || data._transportError || data.success !== 1 || !data.user) {
    return null;
  }
  const u = data.user;
  const todayRaw = u.downloads_today !== undefined && u.downloads_today !== null ? u.downloads_today : u.dailyDownloadsCount;
  const limitRaw = u.downloads_limit !== undefined && u.downloads_limit !== null ? u.downloads_limit : u.dailyDownloadLimit;
  const dailyAmount = parseIntSafe(todayRaw);
  const dailyAllowed = parseIntSafe(limitRaw);
  const quotaKnown = limitRaw !== undefined && limitRaw !== null && dailyAllowed > 0;
  const dailyRemaining = quotaKnown ? Math.max(0, dailyAllowed - dailyAmount) : 0;

  const personalDomains = [];
  if (Array.isArray(u.personalDomains)) {
    for (const d of u.personalDomains) {
      try {
        personalDomains.push(normalizeDomain(d));
      } catch {
        // Ignore invalid personal domain.
      }
    }
  }
  const quota = {
    dailyAmount,
    dailyAllowed,
    dailyRemaining,
    quotaKnown,
    isPremium: Boolean(u.isPremium === true || u.isPremium === 1 || u.isPremium === "1"),
    fetchedAt: Date.now(),
  };
  const cfgPatch = { quota };
  if (personalDomains.length > 0) {
    cfgPatch.personalDomains = personalDomains;
  }
  try {
    await saveConfig(cfgPatch);
  } catch {
    // Non-fatal cache write error.
  }
  session.quota = quota;
  if (personalDomains.length > 0) {
    session.personalDomains = personalDomains;
  }
  return {
    id: String(u.id ?? session.userid ?? ""),
    name: String(u.name || ""),
    email: String(u.email || session.email || ""),
    personalDomains,
    ...quota,
  };
}

function buildAuthForm(domain, message = "") {
  const d = domain || DEFAULT_DOMAIN;
  return {
    kind: "form",
    step_id: "zlibrary_auth",
    title: "连接 Z-Library",
    message,
    methods: [
      {
        id: "password",
        label: "邮箱密码登录",
        submit_label: "登录 Z-Library",
        help: "登录后书库与首页将自动刷新实时推荐与热榜；镜像留空将自动探测可用域名",
        fields: [
          { name: "domain", label: "Z-Library 镜像地址", kind: "text", placeholder: "留空自动探测，默认 https://z-lib.gd", value: d },
          { name: "email", label: "Z-Library 邮箱", kind: "text", placeholder: "Z-Library 邮箱", required: true },
          { name: "password", label: "密码", kind: "password", placeholder: "密码（由宿主加密密钥库隔离保存）", required: true },
        ],
      },
      {
        id: "cookie",
        label: "Cookie 会话登录",
        submit_label: "保存会话并连接",
        help: "适用于使用浏览器 Cookie 登录或开启了 SSO 的 Z-Library 账号",
        fields: [
          { name: "domain", label: "Z-Library 镜像地址", kind: "text", placeholder: "留空自动探测，默认 https://z-lib.gd", value: d },
          { name: "userid", label: "remix_userid", kind: "text", placeholder: "remix_userid", required: true },
          { name: "userkey", label: "remix_userkey", kind: "password", placeholder: "remix_userkey", required: true },
        ],
      },
    ],
  };
}

function formatAuthStatus(session) {
  const loggedIn = isLoggedIn(session);
  let account = "";
  if (loggedIn) {
    account = session.email ? `${session.email}  ·  ID ${session.userid}` : `用户 ID: ${session.userid}`;
  }
  const parts = [];
  if (loggedIn && session.quota && session.quota.quotaKnown) {
    parts.push(`今日剩余下载 ${session.quota.dailyRemaining} / ${session.quota.dailyAllowed} 次`);
  }
  parts.push(`镜像：${session.domain || DEFAULT_DOMAIN}`);
  const meta = {
    domain: session.domain || DEFAULT_DOMAIN,
    user_id: session.userid || "",
    email: session.email || "",
  };
  if (loggedIn && session.quota && session.quota.quotaKnown) {
    meta.daily_remaining = String(session.quota.dailyRemaining);
    meta.daily_allowed = String(session.quota.dailyAllowed);
  }
  return {
    logged_in: loggedIn,
    account,
    description: parts.join("  ·  "),
    meta,
  };
}

export async function authStatus() {
  const session = await loadSession();
  if (isLoggedIn(session)) {
    const stale = !session.quota || !session.quota.fetchedAt || Date.now() - session.quota.fetchedAt > QUOTA_CACHE_TTL_MS;
    if (stale) {
      await refreshUserProfile(session);
    }
  }
  return formatAuthStatus(session);
}

export async function authStep(stepId = "", input = {}) {
  const current = await loadSession();
  const method = String(stepId || "").trim();
  const values = input && typeof input === "object" ? input : {};
  let rawDomain = String(values.domain ?? "").trim();

  if (!method || method === "zlibrary_auth") {
    return buildAuthForm(rawDomain || current.domain);
  }

  // Empty mirror field triggers automatic /eapi/info/domains mirror discovery.
  if (!rawDomain) {
    const healthy = await findHealthyMirror(current, "");
    rawDomain = healthy ? healthy.domain : current.domain || DEFAULT_DOMAIN;
  }

  if (method === "password") {
    const res = await login(values.email, values.password, rawDomain);
    if (res.error) {
      return buildAuthForm(rawDomain, res.error);
    }
    return { kind: "done", status: await authStatus() };
  }
  if (method === "cookie") {
    const res = await setSession(values.userid, values.userkey, rawDomain);
    if (res.error) {
      return buildAuthForm(rawDomain, res.error);
    }
    return { kind: "done", status: await authStatus() };
  }
  return buildAuthForm(rawDomain || current.domain, "未知的登录方式");
}

export async function status() {
  const session = await loadSession();
  return {
    loggedIn: isLoggedIn(session),
    domain: session.domain,
    userId: session.userid,
    email: session.email,
    quota: session.quota,
  };
}

export async function profile() {
  const session = await loadSession();
  if (!isLoggedIn(session)) {
    return authRequired();
  }
  const prof = await refreshUserProfile(session);
  if (!prof) {
    return { error: "无法获取账号额度信息，请检查登录状态或镜像地址" };
  }
  return prof;
}

export async function probeMirrors(candidates) {
  const session = await loadSession();
  const list = buildMirrorCandidates(session, Array.isArray(candidates) ? candidates : null);
  const results = await Promise.all(list.map((d) => probeSingleMirror(d)));
  return results;
}

export async function setFallbackMirrors(mirrors) {
  const clean = [];
  if (Array.isArray(mirrors)) {
    for (const m of mirrors) {
      try {
        clean.push(normalizeDomain(m));
      } catch {
        // Skip invalid entry.
      }
    }
  }
  const cfg = await saveConfig({ fallbackMirrors: clean });
  return { ok: true, fallbackMirrors: cfg.fallbackMirrors };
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
  let targetDomain = current.domain;
  if (String(domain || "").trim()) {
    targetDomain = normalizeDomain(domain);
  }
  const probeSession = {
    domain: targetDomain,
    userid: "",
    userkey: "",
    email: "",
    personalDomains: current.personalDomains,
    fallbackMirrors: current.fallbackMirrors,
  };
  const params = new URLSearchParams();
  params.set("email", cleanEmail);
  params.set("password", cleanPass);

  const data = await eapiRequest(probeSession, "POST", "/eapi/user/login", params, true);
  if (data._transportError) {
    return { error: data.error || "镜像连接失败，请检查代理或更换镜像地址" };
  }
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
    domain: probeSession.domain,
    userid,
    userkey,
    email: cleanEmail,
  });
  await refreshUserProfile(saved);
  return {
    ok: true,
    loggedIn: true,
    domain: saved.domain,
    userId: saved.userid,
    email: saved.email,
    quota: saved.quota,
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
  await refreshUserProfile(saved);
  return {
    ok: true,
    loggedIn: true,
    domain: saved.domain,
    userId: saved.userid,
    email: saved.email,
    quota: saved.quota,
  };
}

export async function logout() {
  const current = await loadSession();
  secretClear();
  try {
    await saveConfig({ quota: null });
  } catch {
    // Ignore non-fatal config update.
  }
  try {
    await unlink(LEGACY_SESSION_PATH);
  } catch {
    // Already clean.
  }
  return {
    ok: true,
    logged_in: false,
    loggedIn: false,
    domain: current.domain || DEFAULT_DOMAIN,
    description: `镜像：${current.domain || DEFAULT_DOMAIN}`,
  };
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
    { name: "我的收藏", url: "saved", kind: "category" },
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

export async function savedBooks(page = 1) {
  const session = await loadSession();
  if (!isLoggedIn(session)) {
    return authRequired();
  }
  const params = new URLSearchParams();
  params.set("page", String(Math.max(1, Number(page) || 1)));
  params.set("limit", "50");
  const data = await eapiRequest(session, "GET", "/eapi/user/book/saved", params);
  if (data._authError) {
    return authRequired();
  }
  if (data._transportError || data.success !== 1) {
    return { error: String(data.error || "获取 Z-Library 收藏书单失败") };
  }
  return (Array.isArray(data.books) ? data.books : [])
    .map((item) => mapBook(item, session.domain))
    .filter((b) => b.book_url !== "");
}

export async function downloadHistory(page = 1) {
  const session = await loadSession();
  if (!isLoggedIn(session)) {
    return authRequired();
  }
  const params = new URLSearchParams();
  params.set("page", String(Math.max(1, Number(page) || 1)));
  params.set("limit", "50");
  const data = await eapiRequest(session, "GET", "/eapi/user/book/downloaded", params);
  if (data._authError) {
    return authRequired();
  }
  if (data._transportError || data.success !== 1) {
    return { error: String(data.error || "获取 Z-Library 下载历史失败") };
  }
  return (Array.isArray(data.books) ? data.books : [])
    .map((item) => mapBook(item, session.domain))
    .filter((b) => b.book_url !== "");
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
  if (data._transportError || data.success !== 1) {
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
  if (cat === "saved" || cat === "我的收藏") {
    return savedBooks(page);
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
  if (data._transportError || data.success !== 1) {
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
  if (data._transportError || data.success !== 1 || !data.book) {
    return { error: String(data.error || "无法获取图书详情") };
  }
  const item = { id, hash, ...data.book };
  return mapBook(item, session.domain);
}

function rejectHTMLPayload(contentType, format, buf) {
  const ext = String(format || "").toLowerCase();
  if (ext === "html" || ext === "htm" || ext === "xhtml") {
    return "";
  }
  const ct = String(contentType || "").toLowerCase();
  const head = buf.subarray(0, Math.min(buf.length, 2048)).toString("utf8");
  if (isChallengeHTML(head)) {
    return "下载被反爬验证拦截，请稍后重试或切换镜像地址";
  }
  if (ct.includes("text/html") || ct.includes("application/xhtml+xml")) {
    return "镜像返回了网页而非电子书文件，请检查每日下载额度或更换镜像";
  }
  const trimmed = head.trimStart().toLowerCase();
  if (trimmed.startsWith("<!doctype html") || trimmed.startsWith("<html")) {
    return "下载内容为 HTML 网页而非电子书文件，已阻止保存损坏文件";
  }
  return "";
}

// Fetch file with exponential backoff retries on transient errors / 502-504,
// sending credentials ONLY to the mirror's own origin (never to signed CDN hosts).
async function fetchDownloadWithRetry(session, downloadURL) {
  const headers = sameOrigin(downloadURL, session.domain)
    ? eapiHeaders(session, { Accept: "*/*", Referer: session.domain + "/" })
    : { Accept: "*/*", "User-Agent": USER_AGENT };

  let lastErr = "下载失败";
  let delay = RETRY_BASE_MS;
  for (let attempt = 0; attempt <= DEFAULT_DOWNLOAD_RETRIES; attempt++) {
    if (attempt > 0) {
      await sleep(delay);
      delay *= 2;
    }
    let res;
    try {
      res = await fetch(downloadURL, { method: "GET", headers });
    } catch (err) {
      lastErr = `网络中断：${err && err.message ? err.message : err}`;
      continue;
    }
    if (isRetryableStatus(res.status)) {
      lastErr = `文件服务器暂时不可用 (HTTP ${res.status})`;
      try {
        await res.arrayBuffer();
      } catch {
        // Drain body before retry.
      }
      continue;
    }
    return { res };
  }
  return { error: lastErr };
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
  if (data._transportError || data.success !== 1) {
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
  const dl = await fetchDownloadWithRetry(session, downloadURL);
  if (dl.error) {
    return { error: dl.error };
  }
  const res = dl.res;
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
  const buf = Buffer.from(ab);

  let format = String((data.file && data.file.extension) || "").trim().toLowerCase();
  if (!format) {
    const cd = res.headers.get("content-disposition") || "";
    const m = cd.match(/\.([a-zA-Z0-9]{2,6})["';\s]?/);
    if (m) {
      format = m[1].toLowerCase();
    }
  }
  const htmlErr = rejectHTMLPayload(res.headers.get("content-type"), format, buf);
  if (htmlErr) {
    return { error: htmlErr };
  }

  await writeFile(destPath, buf);
  // Best-effort refresh of daily quota cache after a successful download.
  await refreshUserProfile(session);
  return { path: destPath, format };
}
