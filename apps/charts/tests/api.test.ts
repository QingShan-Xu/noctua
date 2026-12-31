import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { env, exports } from "cloudflare:workers";
import {
  applyD1Migrations,
  createExecutionContext,
  createScheduledController,
  reset,
  waitOnExecutionContext,
  type D1Migration,
} from "cloudflare:test";
import worker from "../src/worker";
import { saveResult } from "../src/worker/db/charts";
import type { Row } from "../src/worker/adapters/base";

const origin = "https://example.com";
const api = "/api/v1/";
const admin = api + "admin/external-sources";
const token = "FAKE-KEY";
async function request(path: string, options?: RequestInit) {
  const ctx = createExecutionContext();
  const response = await worker.fetch(new Request(origin + path, options), env, ctx);
  await waitOnExecutionContext(ctx);
  return response;
}
const post = (path: string, body: unknown, secret = token) =>
  request(path, {
    method: "POST",
    headers: { "Content-Type": "application/json", Authorization: "Bearer " + secret },
    body: JSON.stringify(body),
  });
const read = async (path: string) => {
  const res = await request(path);
  expect(res.status).toBe(200);
  return res.json<Row>();
};
const push = {
  id: "sample",
  name: "测试源",
  kind: "push",
  channel: "webnovel",
  region: "cn",
  weight: 1.5,
  charts: ["popular", "newest"],
};
const one = {
  title: "甲 & <乙>",
  authors: ["丙"],
  book_url: "https://example.com/1",
  tags: ["科幻"],
};
const path = api + "ingest/sample/popular";
const chart = api + "charts/sample/popular";
const fakeFeed = {
  id: "remote",
  kind: "external_feed",
  name: "映射源",
  weight: 0.8,
  channel: "publish",
  region: "tw",
  base_url: "https://example.com",
  charts: { popular: { path: "/books" } },
  field_map: {
    items_path: "data.items",
    title: "book.name",
    authors: "book.by",
    score: "value",
    isbn: "book.id",
    rank: "position",
  },
  headers: { "X-Auth": "FAKE-PRIVATE" },
};
const books = [1, 2, 3].map((i) => ({ title: "书" + i, bookId: String(i) }));

beforeEach(async () => {
  await reset();
  await applyD1Migrations(env.DB, (env as Env & { MIGRATIONS: D1Migration[] }).MIGRATIONS);
});
afterEach(() => vi.unstubAllGlobals());

it("publishes a chart-only catalog and returns CORS, limits and explicit never_run", async () => {
  const platforms = await request(api + "platforms");
  expect(platforms.headers.get("Access-Control-Allow-Origin")).toBe("*");
  expect(platforms.headers.get("Cache-Control")).toContain("s-maxage=1800");
  expect((await platforms.json<Row>()).platforms).toHaveLength(14);
  expect((await read(api + "noctua/catalog")).sources[0]).toMatchObject({
    chart_only: true,
    can_download: false,
  });
  expect(await read(api + "charts/jjwxc/newest")).toMatchObject({ status: "never_run", items: [] });
  expect((await request(api + "charts/apple-books/rating")).status).toBe(404);
  expect((await request(api + "unified?limit=0")).status).toBe(400);
  expect((await request(api + "unified?weights=bad")).status).toBe(400);
  expect((await read("/health")).ok).toBe(true);
  expect(
    (await (await exports.default.fetch(origin + api + "platforms")).json<Row>()).platforms,
  ).toHaveLength(14);
});

it("denies missing and incorrect credentials and closes the admin surface if unconfigured", async () => {
  expect((await request(admin)).status).toBe(401);
  expect((await post(admin, push, "fixture")).status).toBe(401);
  expect((await post(path, { items: [one] }, "fixture")).status).toBe(401);
  for (const p of [admin, path]) {
    const ctx = createExecutionContext();
    const response = await worker.fetch(
      new Request(origin + p, { method: "POST" }),
      { ...env, ...{ ADMIN_TOKEN: undefined } },
      ctx,
    );
    expect(response.status).toBe(503);
    await waitOnExecutionContext(ctx);
  }
  expect((await post(admin, push)).status).toBe(201);
  expect((await post(admin, { ...push, weight: 5 })).status).toBe(400);
  expect((await post(admin, { ...push, id: "weread" })).status).toBe(400);
});
it("push immediately invalidates previously cached JSON, Atom, catalog and fusion variants", async () => {
  await read(api + "platforms");
  expect((await post(admin, push)).status).toBe(201);
  expect((await read(api + "platforms")).platforms.at(-1)).toMatchObject({
    id: "sample",
    weight: 1.5,
  });
  for (const p of [
    chart,
    api + "unified",
    "/feeds/unified/popular.json",
    "/feeds/sample/popular.json",
  ])
    expect((await read(p)).items).toHaveLength(0);
  expect((await post(path, { items: [one] })).status).toBe(200);
  expect(await read(chart)).toMatchObject({ ingest_mode: "push", status: "ok", item_count: 1 });
  expect((await read(api + "unified")).items[0].primary.title).toBe(one.title);
  const query =
    api +
    "unified?chart=popular&channel=webnovel&region=cn&category=科幻&sources=sample&weights=sample:2&limit=1";
  expect((await read(query)).items[0].chart_sources[0].weight).toBe(2);
  expect((await read(api + "unified?channel=publish")).items).toHaveLength(0);
  for (const id of ["sample", "unified"]) {
    const json = await read(`/feeds/${id}/popular.json`);
    expect(json.version).toContain("version/1.1");
    expect(json.items[0].title).toBe(one.title);
    const xml = await request(`/feeds/${id}/popular.xml`);
    expect(xml.headers.get("Content-Type")).toContain("application/atom+xml");
    expect(await xml.text()).toContain("甲 &amp; &lt;乙&gt;");
  }
  expect((await post(path, { items: [{ ...one, title: "新榜" }] })).status).toBe(200);
  expect((await read("/feeds/unified/popular.json")).items[0].title).toBe("新榜");
});

it("retains the LKG after invalid pushes, updates backoff and stores changes only", async () => {
  await post(admin, push);
  for (let i = 0; i < 2; i++) await post(path, { items: [one] });
  const before = await read(chart);
  for (const b of [[], [{ title: "\ue001" }]])
    expect((await post(path, { items: b })).status).toBe(422);
  const failed = await read(chart);
  expect(failed).toMatchObject({
    status: "obfuscated",
    stale: true,
    last_success_at: before.last_success_at,
    items: before.items,
  });
  const info = await read(api + "status");
  expect(info.charts[0]).toMatchObject({
    consecutive_failures: 2,
    backoff_until: expect.any(String),
  });
  expect(info.recent_runs).toHaveLength(4);
  const count = () => env.DB.prepare("SELECT count(*) AS n FROM chart_snapshots").first("n");
  expect(await count()).toBe(1);
  await post(path, { items: [{ ...one, title: "新榜" }] });
  expect(await count()).toBe(2);
  expect((await read(api + "status")).charts[0]).toMatchObject({
    consecutive_failures: 0,
    backoff_until: null,
  });
  await saveResult(
    env.DB,
    { source_id: "sample", chart_id: "popular", category: "" },
    "direct",
    { status: "error", items: [] },
    Date.now() - 5000,
    3,
  );
  expect((await read(chart)).status).toBe("ok");
});

it("registers and refreshes a mapped source, fuses by ISBN, and never exports headers or configuration URLs", async () => {
  const send = vi.fn(async () =>
    Response.json({
      data: {
        items: [
          { book: { name: "书", by: ["乙"], id: "9780306406157" }, value: "8.7", position: 3 },
        ],
      },
    }),
  );
  vi.stubGlobal("fetch", send);
  expect((await post(admin, fakeFeed)).status).toBe(201);
  expect((await post(api + "admin/refresh/remote/popular", {})).status).toBe(200);
  expect(send).toHaveBeenCalledWith(
    "https://example.com/books",
    expect.objectContaining({ headers: { "X-Auth": "FAKE-PRIVATE" } }),
  );
  const remote = await read(api + "charts/remote/popular");
  expect(remote.items[0]).toMatchObject({
    source_id: "remote",
    rank: 3,
    title: "书",
    authors: ["乙"],
    score: 8.7,
  });
  await post(api + "ingest/weread/popular", { items: [{ ...one, isbn: "0306406152" }] });
  expect((await read(api + "unified")).items[0].chart_sources).toHaveLength(2);
  expect((await read("/feeds/remote/popular.json")).items[0].title).toBe("书");
  for (const p of ["platforms", "status", "noctua/catalog", "unified", "charts/remote/popular"]) {
    const raw = await (await request(api + p)).text();
    expect(raw).not.toMatch(/FAKE-PRIVATE|X-Auth|example\.com\/books|headers_json/);
  }
});

it("D1 overrides static config, including disabled records", async () => {
  const local = async () => {
    const ctx = createExecutionContext();
    const vars = Object.assign({}, env, {
      EXTERNAL_SOURCES_JSON: JSON.stringify([{ ...push, name: "静态" }]),
    });
    const r = await worker.fetch(new Request(origin + api + "platforms"), vars, ctx);
    await waitOnExecutionContext(ctx);
    return (await r.json<Row>()).platforms;
  };
  expect((await local()).at(-1).name).toBe("静态");
  await post(admin, push);
  expect((await local()).at(-1).name).toBe(push.name);
  await post(admin, { ...push, enabled: false });
  expect(await local()).toHaveLength(14);
});
it("a relay transparently overrides WeRead, rejects partial updates, preserves LKG on challenge", async () => {
  const send = vi.fn(async (_url: string, _init: RequestInit) => Response.json({ books }));
  vi.stubGlobal("fetch", send);
  const config = {
    id: "mirror",
    kind: "relay",
    target_source_id: "weread",
    base_url: "https://example.com/api",
    headers: { "X-Test": "fixture" },
  };
  expect((await post(admin, config)).status).toBe(201);
  const refresh = () => post(api + "admin/refresh/weread/popular", {});
  await refresh();
  expect(send.mock.calls[0][0]).toContain("https://example.com/api/web/bookListInCategory/rising");
  expect(send.mock.calls[0][1].headers).toMatchObject({ "X-Test": "fixture" });
  const snapshot = () => read(api + "charts/weread/popular");
  expect(await snapshot()).toMatchObject({ item_count: 3, ingest_mode: "relay", status: "ok" });
  send.mockImplementationOnce(async () => Response.json({ books: books.slice(0, 1) }));
  await refresh();
  expect(await snapshot()).toMatchObject({ item_count: 3, status: "no_items", stale: true });
  send.mockImplementationOnce(async () => new Response("", { status: 403 }));
  await refresh();
  expect(await snapshot()).toMatchObject({ status: "challenge", item_count: 3, http_status: 403 });
  expect((await read(api + "unified")).items).toHaveLength(3);
});

it("validates URLs, forbids unsafe redirects, streams and caches only successful allowed covers", async () => {
  const send = vi.fn(
    async () => new Response("image-bytes", { headers: { "Content-Type": "image/jpeg" } }),
  );
  vi.stubGlobal("fetch", send);
  const cover = (url: string) => request(api + "cover?url=" + encodeURIComponent(url));
  for (const url of [
    "http://127.0.0.1",
    "http://[::1]",
    "http://localhost",
    "file:fixture",
    "https://example.com",
    "https://covers.openlibrary.org.example.com",
    "https://covers.openlibrary.org@example.com",
  ]) {
    const r = await cover(url);
    expect(r.status).toBe(403);
    expect(r.headers.get("Cache-Control")).toBe("no-store");
  }
  expect(send).not.toHaveBeenCalled();
  const url = "https://covers.openlibrary.org/b/id/1-L.jpg";
  send.mockImplementationOnce(
    async () => new Response(null, { status: 302, headers: { Location: "http://127.0.0.1/" } }),
  );
  expect((await cover(url)).status).toBe(502);
  const r = await cover(url);
  expect(r.headers.get("Cache-Control")).toBe("public, max-age=86400, s-maxage=604800");
  expect(new TextDecoder().decode(await r.arrayBuffer())).toBe("image-bytes");
  expect(new TextDecoder().decode(await (await cover(url)).arrayBuffer())).toBe("image-bytes");
  expect(send).toHaveBeenCalledTimes(2);
});

it("allows only the exact WeRead COS cover host, not other tenants or nested hosts", async () => {
  const host = "wfqqreader-1252317822.image.myqcloud.com";
  const send = vi.fn(
    async () => new Response("fixture", { headers: { "Content-Type": "image/jpeg" } }),
  );
  vi.stubGlobal("fetch", send);
  const cover = (name: string) =>
    request(api + "cover?url=" + encodeURIComponent(`https://${name}/fixture.jpg`));
  for (const other of ["test.myqcloud.com", "test.image.myqcloud.com", "test." + host]) {
    expect((await cover(other)).status).toBe(403);
  }
  expect(send).not.toHaveBeenCalled();
  expect((await cover(host)).status).toBe(200);
  expect(send).toHaveBeenCalledTimes(1);
});

it("bounds external preview, blocks IP literals and redirects, and omits caller credentials", async () => {
  const send = vi.fn(async (_url: string, _init: RequestInit) =>
    Response.json({ data: { items: [{ book: { name: "预览" } }] } }),
  );
  vi.stubGlobal("fetch", send);
  const preview = (url: string) =>
    post(api + "proxy/external-preview", {
      url,
      field_map: fakeFeed.field_map,
      headers: fakeFeed.headers,
    });
  for (const url of [
    "http://localhost",
    "http://127.1",
    "http://[::ffff:127.0.0.1]",
    "http://metadata.example.internal",
    "http://2130706433",
    "file:fixture",
    "ftp://example.com",
    "http://127.0.0.1.example.local",
  ]) {
    expect((await preview(url)).status).toBe(403);
  }
  expect(send).not.toHaveBeenCalled();
  expect((await (await preview(origin)).json<Row>()).items[0].title).toBe("预览");
  expect(send.mock.calls[0][1].headers).toBeUndefined();
  expect(send.mock.calls[0][1].redirect).toBe("manual");
  send.mockImplementationOnce(async () => new Response(" ".repeat(1024 * 1024 + 1)));
  expect((await preview(origin)).status).toBe(502);
  send.mockImplementationOnce(
    async () => new Response("", { status: 301, headers: { Location: "http://127.0.0.1/" } }),
  );
  expect((await preview(origin)).status).toBe(502);
});
it("scheduled handler waits for D1 audit, respects backoff, skips push and uses independent Apple stores", async () => {
  const send = vi.fn(async (url: string) => {
    if (url.includes("/api/v2/jp/"))
      return Response.json({ feed: { results: books.map((b) => ({ name: b.title })) } });
    if (url === origin + "/feed") return Response.json({ items: [one] });
    return new Response("", { status: 403 });
  });
  vi.stubGlobal("fetch", send);
  await post(admin, push);
  await post(admin, { id: "pull", kind: "external_feed", feed_url: origin + "/feed" });
  async function tick() {
    const ctx = createExecutionContext();
    await worker.scheduled(createScheduledController({ cron: "0 */3 * * *" }), env, ctx);
    await waitOnExecutionContext(ctx);
  }
  await tick();
  expect((await read(api + "charts/pull/popular")).items[0].title).toBe(one.title);
  expect((await read(api + "charts/apple-books/popular?region=jp")).item_count).toBe(3);
  expect((await read(api + "charts/apple-books/popular")).status).toBe("challenge");
  expect((await read(chart)).status).toBe("never_run");
  send.mockClear();
  await tick();
  expect(
    send.mock.calls.every(([url]) => url.includes("/api/v2/jp/") || url === origin + "/feed"),
  ).toBe(true);
  expect(send).toHaveBeenCalledTimes(4);
});
it("keeps subject lanes independent and never reuses them for unsupported chart variants", async () => {
  const send = vi.fn(async () =>
    Response.json({ works: [{ key: "/works/1", title: "A", authors: [{ name: "B" }] }] }),
  );
  vi.stubGlobal("fetch", send);
  const specific = "?category=" + encodeURIComponent("技术");
  const refresh = api + "admin/refresh/openlibrary/";
  expect((await post(refresh + "popular" + specific, {})).status).toBe(200);
  expect((await post(refresh + "rating" + specific, {})).status).toBe(400);
  expect((await read(api + "charts/openlibrary/popular" + specific)).item_count).toBe(1);
  expect((await read(api + "unified" + specific)).items[0].primary.title).toBe("A");
  expect((await read(api + "unified" + specific + "&chart=rating")).items).toHaveLength(0);
  expect((await read(api + "unified")).items).toHaveLength(0);
  expect(send).toHaveBeenCalledTimes(1);
});

it("round trips Noctua JSON Feed via an independently configured external pull", async () => {
  await post(admin, push);
  await post(path, { items: [one] });
  const feed = await read("/feeds/sample/popular.json");
  const send = vi.fn(async () => Response.json(feed));
  vi.stubGlobal("fetch", send);
  expect(
    (
      await post(admin, {
        kind: "external_feed",
        id: "follow",
        feed_url: "https://example.com/feed.json",
      })
    ).status,
  ).toBe(201);
  const response = await post(api + "admin/refresh/follow/popular", {});
  expect(await response.json()).toMatchObject({ status: "ok", item_count: 1 });
  const followed = await read(api + "charts/follow/popular");
  expect(followed.items[0]).toMatchObject({ ...one, source_id: "follow" });
  expect((await read(api + "unified")).items[0].chart_sources).toHaveLength(2);
  expect((await post(api + "ingest/sample/rating", { items: [one] })).status).toBe(404);
});

it("checks each cover redirect, permits archive destinations only after a hop and stops after three", async () => {
  const start = "https://covers.openlibrary.org/b/id/2-L.jpg";
  const archive = "https://ia1.us.archive.org/cover.jpg";
  const cover = (url: string) => request(api + "cover?url=" + encodeURIComponent(url));
  const redirect = (location: string) => new Response(null, { status: 302, headers: { location } });
  const send = vi.fn(async (_url: string, _init: RequestInit) => redirect("/next"));
  vi.stubGlobal("fetch", send);
  expect((await cover(archive)).status).toBe(403);
  expect(send).not.toHaveBeenCalled();
  for (const target of [
    origin,
    archive.replace(".org/", ".org.example.com/"),
    "https://user@ia1.us.archive.org/",
  ]) {
    send
      .mockImplementationOnce(async () => redirect(archive))
      .mockImplementationOnce(async () => redirect(target));
    expect((await cover(start)).status).toBe(502);
    expect(send).toHaveBeenCalledTimes(2);
    send.mockClear();
  }
  expect((await cover(start)).status).toBe(502);
  expect(send).toHaveBeenCalledTimes(4);
  send.mockClear();
  send
    .mockImplementationOnce(async () => redirect(archive))
    .mockImplementationOnce(async () => redirect("/b"))
    .mockImplementationOnce(async () => redirect("c"))
    .mockImplementationOnce(
      async () => new Response("fixture", { headers: { "Content-Type": "image/jpeg" } }),
    );
  const res = await cover(start);
  expect(res.status).toBe(200);
  expect(new TextDecoder().decode(await res.arrayBuffer())).toBe("fixture");
  expect(send.mock.calls.map(([url]) => url)).toEqual([
    start,
    archive,
    new URL("/b", archive).href,
    new URL("/c", archive).href,
  ]);
  expect(send.mock.calls.every(([, init]) => init.redirect === "manual")).toBe(true);
});

it("allows cross-origin management methods", async () => {
  const res = await request(admin, {
    method: "OPTIONS",
    headers: { Origin: origin, "Access-Control-Request-Method": "DELETE" },
  });
  expect(res.headers.get("Access-Control-Allow-Methods")?.split(",")).toEqual(
    expect.arrayContaining(["DELETE", "PUT"]),
  );
});

it("authenticates and validates batch refresh, honors backoff and can force all supported charts", async () => {
  const batch = api + "admin/refresh";
  const send = vi.fn(async () => new Response("", { status: 403 }));
  vi.stubGlobal("fetch", send);
  expect((await post(batch, {}, "fixture")).status).toBe(401);
  for (const body of [[], { source_id: "" }, { source_id: 2 }, { force: "true" }])
    expect((await post(batch, body)).status).toBe(400);
  expect((await post(batch, { source_id: "unknown" })).status).toBe(404);
  await post(admin, push);
  expect((await post(batch, { source_id: "sample" })).status).toBe(400);
  expect(send).not.toHaveBeenCalled();
  const target = { source_id: "weread" };
  const first = await (await post(batch, target)).json<Row[]>();
  expect(first.map((r) => r.chart_id)).toEqual(["popular", "recommended", "newest", "rating"]);
  expect(first.every((r) => r.source_id === "weread" && r.status === "challenge")).toBe(true);
  const second = await (await post(batch, target)).json<Row[]>();
  expect(second.filter((r) => r.status === "skipped")).toHaveLength(4);
  expect(send).toHaveBeenCalledTimes(4);
  send.mockImplementation(async () => Response.json({ books }));
  const retry = await (await post(batch, { ...target, force: true })).json<Row[]>();
  expect(retry.every((r) => r.status === "ok" && r.item_count === 3)).toBe(true);
  expect((await read(api + "status")).recent_runs).toHaveLength(8);
});

it("refreshes the first scheduled group including feeds and Apple variants on empty POST", async () => {
  vi.stubGlobal("fetch", async () => new Response("", { status: 403 }));
  await post(admin, push);
  await post(admin, fakeFeed);
  const res = await post(api + "admin/refresh", undefined);
  expect(res.status).toBe(200);
  const rows = await res.json<Row[]>();
  expect([...new Set(rows.map((r) => r.source_id))]).toEqual([
    "weread",
    "apple-books",
    "openlibrary",
    "douban",
    "remote",
  ]);
  expect(rows.some((r) => r.category === "@tw" && r.chart_id === "recommended")).toBe(true);
  expect((await read(api + "status")).recent_runs).toHaveLength(rows.length);
});

it("serves a stable, nonempty wall and fuses full charts before truncating each panel", async () => {
  const wall = api + "wall";
  expect(await read(wall)).toEqual({
    chart_id: "popular",
    boards: [],
    unified: [],
    unified_total: 0,
    fetched_at: null,
  });
  await post(admin, push);
  const items = Array.from({ length: 32 }, (_, i) => ({
    title: "书" + i,
    authors: ["甲"],
    book_url: "https://example.com/" + i,
  }));
  await post(path, { items });
  await post(api + "ingest/douban/popular", { items: [items[12]] });
  await post(api + "ingest/qidian/popular", { items: [one] });
  await post(api + "ingest/weread/newest", { items: [one] });
  await post(api + "ingest/fanqie/popular", { items: [] });
  await post(api + "ingest/qidian/popular", { items: [], category: "hotsales" });
  const data = await read(wall);
  expect(data.boards.map((b: Row) => b.platform.id)).toEqual(["sample", "douban", "qidian"]);
  expect(data.boards[0]).toMatchObject({
    platform: { name: push.name, weight: push.weight },
    chart_id: "popular",
    item_count: items.length,
    fetched_at: expect.any(String),
  });
  expect(data.boards[0].items).toHaveLength(10);
  expect(data.fetched_at).toBe(
    data.boards
      .map((b: Row) => b.fetched_at)
      .sort()
      .at(-1),
  );
  expect(data.unified_total).toBe(33);
  expect(data.unified).toHaveLength(8);
  expect(data.unified).toEqual((await read(api + "unified?limit=8")).items);
  expect(data.unified[0].chart_sources).toHaveLength(2);
  const short = await read(wall + "?limit=1");
  expect(short.boards[0].items).toHaveLength(1);
  expect(short.boards[0].item_count).toBe(32);
  expect(short.unified).toEqual(data.unified);
  expect((await read(wall + "?limit=30")).boards[0].items).toHaveLength(30);
  expect((await read(wall + "?chart=newest")).boards).toMatchObject([
    { platform: { id: "weread" } },
  ]);
  await post(admin, { ...push, enabled: false });
  expect((await read(wall)).boards).toHaveLength(2);
});

it("filters the wall and its fusion by channel and region, with one lane per platform", async () => {
  const wall = api + "wall";
  await post(api + "ingest/weread/popular", {
    items: [one, { title: "网文", channel: "webnovel" }],
  });
  await post(api + "ingest/qidian/popular", { items: [one], category: "hotsales" });
  await post(api + "ingest/apple-books/popular", { items: [{ title: "美国" }] });
  vi.stubGlobal("fetch", async () =>
    Response.json({
      feed: { results: books.map((b) => ({ name: b.title })) },
    }),
  );
  await post(api + "admin/refresh/apple-books/popular?region=jp", {});
  const data = await read(wall);
  expect(data.boards).toHaveLength(3);
  const top = await read(api + "unified?wall=1&limit=50");
  expect(top.items).toEqual(data.unified);
  expect(top.item_count).toBe(data.unified_total);
  expect((await read(api + "unified")).sources).not.toContain("qidian");
  expect(data.boards[1]).toMatchObject({ platform: { id: "qidian" }, variant: "hotsales" });
  const web = await read(wall + "?channel=webnovel");
  expect(web.boards).toHaveLength(2);
  expect(web.boards[0]).toMatchObject({ item_count: 1, items: [{ title: "网文", rank: 2 }] });
  expect(web.unified_total).toBe(2);
  const cn = await read(wall + "?region=cn&channel=publish");
  expect(cn.boards).toMatchObject([{ platform: { id: "weread" }, item_count: 1 }]);
  expect(cn.unified_total).toBe(1);
  const jp = await read(wall + "?region=jp");
  expect(jp.boards).toMatchObject([
    { platform: { id: "apple-books" }, variant: "jp", item_count: 3 },
  ]);
  expect(jp.unified_total).toBe(3);
  expect((await read(wall + "?region=tw")).boards).toEqual([]);
  expect((await read(wall + "?region=global")).unified[0].primary.title).toBe("美国");
  expect((await read(wall + "?international=1")).boards).toHaveLength(1);
  for (const q of [
    "limit=0",
    "limit=31",
    "limit=1.5",
    "limit=x",
    "chart=bad",
    "channel=bad",
    "region=us",
  ]) {
    const res = await request(wall + "?" + q);
    expect(res.status).toBe(400);
    expect(res.headers.get("Cache-Control")).toBe("no-store");
  }
});

it("hits the edge cache for a wall and invalidates every variant on push", async () => {
  await post(admin, push);
  const urls = [api + "wall", api + "wall?channel=webnovel&limit=1"];
  for (const url of urls) expect((await read(url)).boards).toEqual([]);
  await post(path, { items: [one] });
  for (const url of urls) {
    const res = await request(url);
    expect(res.headers.get("Cache-Control")).toContain("s-maxage=1800");
    expect((await res.json<Row>()).boards[0].items[0].title).toBe(one.title);
  }
  // A direct database edit leaves the revision unchanged. Only an actual cache hit retains the book.
  await env.DB.prepare("UPDATE chart_current SET item_count=0,items_json='[]'").run();
  for (const url of urls) expect((await read(url)).boards[0].items[0].title).toBe(one.title);
  await post(path, { items: [{ ...one, title: "新榜" }] });
  for (const url of urls) expect((await read(url)).unified[0].primary.title).toBe("新榜");
});
