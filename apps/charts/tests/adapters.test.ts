import { afterEach, expect, it, vi } from "vitest";
import { adapters, builtin } from "../src/worker/adapters";
import { readBoundedBytes } from "../src/worker/http";

afterEach(() => vi.unstubAllGlobals());

function mock(...bodies: unknown[]) {
  const fetch = vi.fn(async (_url: string, _init: RequestInit) => {
    const next = bodies.shift();
    if (next === undefined) throw new Error("Unexpected request");
    if (next instanceof Response) return next;
    return typeof next === "string" ? new Response(next) : Response.json(next);
  });
  vi.stubGlobal("fetch", fetch);
  return fetch;
}
const relay = { relayBaseUrl: "https://example.com/prefix/", customHeaders: { "X-Test": "fixture" } };
for (const a of adapters) {
  it(a.id + " reports challenges via relay without leaking headers", async () => {
    const send = mock(new Response("", { status: 403 }));
    const r = await a.fetch("popular", relay);
    expect(r.status).toBe("challenge");
    expect(send.mock.calls[0][0]).toMatch(/^https:\/\/example\.com\/prefix\//);
    expect(send.mock.calls[0][1]).toMatchObject({
      headers: { "X-Test": "fixture" },
      redirect: "manual",
    });
    expect(JSON.stringify(r)).not.toContain("fixture");
  });
}
it("WeRead upgrades covers and respects categories", async () => {
  const send = mock({
    books: [
      {
        bookInfo: {
          bookId: "1",
          title: "A",
          author: "B、C",
          newRating: 930,
          cover: "http://example.com/s_a",
        },
        readingCount: 120,
      },
    ],
  });
  const r = await builtin("weread")!.fetch("popular", { category: "科幻" });
  expect(send.mock.calls[0][0]).toContain("/1500000?rank=1");
  expect(r.items[0]).toMatchObject({
    authors: ["B", "C"],
    tags: ["科幻"],
    score: 9.3,
    cover_url: "https://example.com/t6_a",
  });
});
it("Apple sorts by release, only requests supported storefronts and kinds", async () => {
  const data = {
    feed: {
      results: [
        { name: "One", releaseDate: "2023" },
        { name: "Two", releaseDate: "2024", artworkUrl100: "https://example.com/100x100bb.jpg" },
      ],
    },
  };
  const send = mock(data, data);
  const apple = builtin("apple-books")!;
  const r = await apple.fetch("newest", { region: "jp" });
  expect(r.items[0]).toMatchObject({
    title: "Two",
    cover_url: "https://example.com/600x900bb.jpg",
    region: "jp",
  });
  await apple.fetch("recommended", { region: "tw" });
  await apple.fetch("popular", { region: "tw" });
  await apple.fetch("rating");
  expect(send).toHaveBeenCalledTimes(2);
  expect(send.mock.calls[1][0]).toContain("/tw/books/top-free/");
});
it("Open Library falls back one year and deduplicates works", async () => {
  const book = { key: "/works/1", title: "A", cover_i: 10, author_name: ["B"] };
  const send = mock({ docs: [] }, { docs: [book, book] }, { works: [{ ...book, cover_id: 11 }] });
  const a = builtin("openlibrary")!;
  const r = await a.fetch("newest");
  expect(r.items).toHaveLength(1);
  expect(r.items[0].cover_url).toContain("/10-L.jpg");
  expect(send.mock.calls[1][0]).toContain(String(new Date().getUTCFullYear() - 1));
  await a.fetch("popular", { category: "技术" });
  expect(send.mock.calls[2][0]).toContain("/subjects/computer_science.json");
});
it("Douban parses Top 250 and interleaves unique fiction/nonfiction", async () => {
  const book = { id: "1", title: "A", author: ["B"], cover: { url: "https://example.com/a" } };
  const send = mock(
    {
      subject_collection_items: [
        {
          title: "A",
          card_subtitle: "B / 2024 / C",
          rank: 9,
          pic: { normal: "https://example.com/p" },
          rating: { value: 9.4 },
        },
      ],
    },
    { subject_collection_items: [book, { title: "C", id: "3" }] },
    { subject_collection_items: [{ title: "D", id: "2" }, book] },
    new Response("", { status: 418 }),
  );
  const a = builtin("douban")!;
  const r = await a.fetch("rating", relay);
  expect(r.status).toBe("cover_degraded");
  expect(r.items[0]).toMatchObject({
    rank: 9,
    authors: ["B"],
    cover_url: "https://example.com/p",
    cover_degraded: true,
    score: 9.4,
  });
  expect(send.mock.calls[0][1].headers).toMatchObject({ Referer: "https://example.com/prefix/" });
  expect((await a.fetch("recommended")).items.map((b) => b.title)).toEqual(["A", "D", "C"]);
  expect((await a.fetch("popular")).status).toBe("challenge");
});
it("Qidian mobile semantics, rec slug and challenge handling", async () => {
  const send = mock(
    '<a href="/book/1/"><h2>甲</h2><img src="/p" data-src="//example.com/a"><p>介绍</p><p>乙 · 玄幻 · 20万字</p><b>123月票</b></a>',
    "<script src='probe.js'></script>",
    new Response("", { status: 202 }),
  );
  const a = builtin("qidian")!;
  const r = await a.fetch("recommended");
  expect(send.mock.calls[0][0]).toMatch(/\/rank\/rec\/$/);
  expect(r.items[0]).toMatchObject({
    title: "甲",
    authors: ["乙"],
    cover_url: "https://example.com/a",
    description: "介绍",
    metric_label: "123月票",
    word_count: "20万字",
  });
  expect((await a.fetch("popular", { slug: "hotsales" })).status).toBe("challenge");
  expect(send.mock.calls[1][0]).toContain("/hotsales/");
  expect((await a.fetch("newest")).status).toBe("challenge");
});

// Replace a marker with the GB18030 bytes of 中. The rest of the fixture is ASCII.
function gb(html: string) {
  const bytes = Uint8Array.from(
    [...html].flatMap((c) => (c === "中" ? [0xd6, 0xd0] : [c.charCodeAt(0)])),
  );
  return new Response(bytes);
}
it("Jinjiang only reads 600 KiB, keeps 40 complete GB18030 rows and actual scores", async () => {
  const trs = Array.from(
    { length: 45 },
    (_, i) =>
      `<tr><td>${i + 1}</td><td>A</td><td><a href="onebook.php?novelid=${i}">中</a></td><td>B</td><td>C</td><td>200</td><td>900</td><td>9.8</td></tr>`,
  ).join("");
  const bytes = new Uint8Array(await gb(trs).arrayBuffer());
  let cancelled = false,
    count = 0;
  const stream = new ReadableStream<Uint8Array>({
    start(c) {
      c.enqueue(bytes);
    },
    pull(c) {
      count++;
      c.enqueue(new Uint8Array(65536));
    },
    cancel() {
      cancelled = true;
    },
  });
  mock(new Response(stream), gb(trs));
  const a = builtin("jjwxc")!;
  expect((await a.fetch("newest")).items).toHaveLength(40);
  expect(cancelled).toBe(true);
  expect(count).toBeLessThan(15);
  const r = await a.fetch("rating");
  expect(r.items[0]).toMatchObject({ title: "中", authors: ["A"], word_count: "200", score: 9.8 });
  expect(r.items[0].platform_url).toContain("novelid=0");
  expect(await readBoundedBytes(new Response("abcd"), 2)).toEqual(Uint8Array.of(97, 98));
});
it("Dangdang parses GB18030 after same-host redirect and refuses other locations", async () => {
  const send = mock(
    new Response(null, { status: 308, headers: { Location: "/next" } }),
    gb(
      '<ul class="bang_list"><li><div class="name"><a href="https://example.com/1">中</a></div><img src="http://example.com/cover"><div class="publisher_info"><a>A</a></div><div class="publisher_info"><span>2025</span><a>B</a></div><div class="star"><a>42</a><span class="tuijian">99%</span></div><span class="price_n">10</span></li></ul>',
    ),
    new Response(null, { status: 301, headers: { Location: "https://example.com/other" } }),
  );
  const a = builtin("dangdang")!;
  expect((await a.fetch("rating")).items[0]).toMatchObject({
    title: "中",
    authors: ["A"],
    publisher: "B",
    publish_date: "2025",
    score: 99,
    comment_count: 42,
    price: "10",
    cover_url: "https://example.com/cover",
  });
  expect((await a.fetch("newest")).status).toBe("error");
  expect(send).toHaveBeenCalledTimes(3);
});
it("Syosetu recovers missing days and joins compressed details in rank order", async () => {
  const data = Response.json([
    { allcount: 2 },
    { ncode: "B", title: "Second" },
    { ncode: "A", title: "First", genre: 201 },
  ]);
  const gzip = new Response(data.body!.pipeThrough(new CompressionStream("gzip")), {
    headers: { "Content-Type": "application/x-gzip" },
  });
  const send = mock(
    "Error: fixture",
    [],
    [
      { ncode: "a", pt: 300, rank: 1 },
      { ncode: "b", pt: 200, rank: 2 },
    ],
    gzip,
  );
  const r = await builtin("syosetu")!.fetch("popular");
  expect(send).toHaveBeenCalledTimes(4);
  expect(r.items.map((b) => b.title)).toEqual(["First", "Second"]);
  expect(r.items[0]).toMatchObject({ tags: ["轻小说", "玄幻"], rank: 1, score: 300 });
});
it("Goodreads maps both Work and Book edges to contributors and stats", async () => {
  const apolloState = {
    ROOT_QUERY: {
      getTopList: {
        edges: [
          { rank: 2, node: { __ref: "Work:1" } },
          { rank: 1, node: { __ref: "Book:2" } },
        ],
      },
    },
    "Book:1": {
      title: "A",
      legacyId: 1,
      primaryContributorEdge: { node: { __ref: "Contributor:1" } },
      work: { __ref: "Work:1" },
    },
    "Book:2": { title: "B", legacyId: 2 },
    "Contributor:1": { name: "C" },
    "Work:1": { stats: { averageRating: 4.9, ratingsCount: 234 } },
  };
  mock(
    `<script id="__NEXT_DATA__">${JSON.stringify({ props: { pageProps: { apolloState } } })}</script>`,
  );
  const r = await builtin("goodreads")!.fetch("newest");
  expect(r.items[1]).toMatchObject({ title: "A", authors: ["C"], score: 4.9, comment_count: 234 });
});
it("Goodreads fallback awards and community table", async () => {
  const send = mock(
    new Response("", { status: 404 }),
    '<div class="pollAnswer"><a href="/book/show/1"><img alt="A by B"></a><strong class="result">100 votes</strong></div>',
    '<tr><td><a class="bookTitle" href="/book/show/1">C</a><a class="authorName">D</a><span class="minirating">4.5 avg rating — 2,345 ratings</span><span class="statistic">score: 900</span></td></tr>',
  );
  const a = builtin("goodreads")!;
  expect((await a.fetch("recommended")).items[0]).toMatchObject({
    title: "A",
    authors: ["B"],
    metric_label: "100 votes",
  });
  expect(send.mock.calls[1][0]).toContain(String(new Date().getUTCFullYear() - 1));
  expect((await a.fetch("rating")).items[0]).toMatchObject({
    title: "C",
    score: 4.5,
    comment_count: 2345,
    metric_label: expect.stringContaining("社区票选分数"),
  });
});
it("Turing strictly validates ISBN-13 and ignores short codes", async () => {
  mock({
    bookItems: ["978-0-306-40615-7", "123", "9780306406158", "0306406152"].map((isbn, id) => ({
      isbn,
      id: id + 1,
      name: "A",
      authors: [{ name: "B" }],
      coverKey: "c",
    })),
  });
  const r = await builtin("ituring")!.fetch("recommended");
  expect(r.items.map((b) => b.isbn)).toEqual(["9780306406157", "", "", ""]);
  expect(r.items[0].cover_url).toContain("/LargeCover/c");
});
it("Pragmatic resolves relative URLs and subtitles", async () => {
  mock(
    '<div class="category-title-container"><a href="/book"><img src="/cover"><span class="category-title-title">A</span><span class="category-title-subtitle">B</span><span class="category-title-author">by C</span></a></div>',
  );
  const r = await builtin("pragmatic")!.fetch("newest");
  expect(r.items[0]).toMatchObject({
    title: "A",
    description: "B",
    authors: ["C"],
    cover_url: expect.stringMatching(/^https:.*\/cover$/),
  });
});
it("NYT fails closed without key and does not forward direct credentials to a relay", async () => {
  const data = {
    results: {
      books: [
        { title: "One", rank: 2, rank_last_week: 7, weeks_on_list: 10, primary_isbn13: "9780306406157" },
      ],
    },
  };
  const send = mock(data, data);
  const a = builtin("nyt-books")!;
  expect((await a.fetch("rating")).status).toBe("auth_required");
  expect(send).not.toHaveBeenCalled();
  expect((await a.fetch("rating", { nytKey: "FAKE-KEY" })).items[0]).toMatchObject({
    rank_delta: 5,
    isbn: "9780306406157",
  });
  await a.fetch("popular", { ...relay, nytKey: "FAKE-KEY" });
  expect(send.mock.calls[0][0]).toContain("business-books.json?api-key=");
  expect(send.mock.calls[1][0]).not.toContain("FAKE-KEY");
});
it("Books TW detects CF and parses real markup through relay", async () => {
  mock(
    new Response("", { headers: { "cf-mitigated": "challenge" } }),
    "<title>Just a moment...</title>",
    '<li class="item"><img data-src="/img"><h4><a href="/products/1">甲</a></h4><span class="author">作者：乙</span></li>',
  );
  const a = builtin("books-tw")!;
  expect((await a.fetch("popular")).status).toBe("challenge");
  expect((await a.fetch("newest")).status).toBe("challenge");
  expect((await a.fetch("popular", relay)).items[0]).toMatchObject({ title: "甲", authors: ["乙"] });
});
it("Fanqie rejects escaped and literal PUA, accepts plaintext", async () => {
  const html = (name: string) =>
    `<script>(function(){ window.__INITIAL_STATE__={"rank":{"book_list":[{"bookId":"1","bookName":"${name}","author":"B"}]}}; })()</script>`;
  mock(html("\\ue000"), html("\uf8ff"), html("甲"));
  const a = builtin("fanqie")!;
  for (const chart of ["popular", "newest"] as const)
    expect(await a.fetch(chart)).toMatchObject({ status: "obfuscated", items: [] });
  expect((await a.fetch("newest", relay)).items[0]).toMatchObject({ title: "甲", authors: ["B"] });
});
it("reports workerd TLS failure without returning upstream secrets", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => {
      throw new Error("Network connection failed: TLS handshake failed: fixture");
    }),
  );
  const r = await builtin("ituring")!.fetch("popular", relay);
  expect(r.status).toBe("error");
  expect(r.error_message).toContain("TLS");
  expect(r.error_message).not.toContain("fixture");
});
