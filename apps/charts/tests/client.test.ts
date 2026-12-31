import { expect, it } from "vitest";
import {
  boardLabel,
  bookId,
  expandBoard,
  filterBoards,
  matches,
  metric,
  nativeBook,
  parseRoute,
  rankingFrom,
  rankingPath,
  routeURL,
  withRecords,
} from "../src/client/model";
import type { ChartResponse, Platform, WallBoard } from "../src/shared/types";
import { builtin } from "../src/worker/adapters";
import { makeItems } from "../src/worker/adapters/base";
import { fuseCharts } from "../src/worker/engine/fusion";

const weread = builtin("weread")!;
const apple = builtin("apple-books")!;
const douban = builtin("douban")!;
const qidian = builtin("qidian")!;
const sample = {
  title: "示例图书",
  authors: ["Test"],
  tags: ["科幻"],
  rank: 5,
  book_url: "https://example.com/1",
};
function panel(platform: Platform, variant?: string): WallBoard {
  return {
    platform,
    chart_id: "popular",
    variant,
    items: makeItems(platform, [sample, { title: "乙", authors: ["丙"], rank: 1 }]),
    item_count: 20,
    fetched_at: "2026-01-01T00:00:00Z",
  };
}

it("opens on the wall and ignores retired controls and invalid filters", () => {
  const r = parseRoute("");
  expect(rankingPath(r)).toBe("/api/v1/wall?chart=popular");
  expect(parseRoute("?view=status&panel=admin&category=文学")).toEqual(r);
  expect(parseRoute("?chart=bad&channel=bad&region=us&store=bad")).toEqual(r);
  expect(routeURL(r)).toBe("/?chart=popular");
  expect(routeURL(parseRoute("?source=weread&panel=api", weread))).toBe(
    "/?source=weread&chart=popular",
  );
});

it("keeps local search, book links and per-board switches out of the initial wall query", () => {
  const r = parseRoute("?region=jp&channel=publish&q=示例&book=abc&store=jp&sales=1");
  expect(parseRoute(new URL(routeURL(r), "https://example.com").search)).toEqual(r);
  expect(rankingPath(r)).toBe("/api/v1/wall?chart=popular&channel=publish&region=jp");
  expect(rankingPath(parseRoute("?channel=international"))).toBe(
    "/api/v1/wall?chart=popular&international=1",
  );
  expect(rankingPath(parseRoute("?chart=rating&channel=webnovel"))).toBe(
    "/api/v1/wall?chart=rating&channel=webnovel",
  );
});

it("expands a panel to its complete chart with the selected variant", () => {
  for (const [board, expected] of [
    [panel(weread), "weread/popular?limit=100"],
    [panel(apple, "jp"), "apple-books/popular?region=jp&limit=100"],
    [panel(qidian, "hotsales"), "qidian/popular?category=hotsales&limit=100"],
  ] as const) {
    const route = { ...parseRoute(""), ...expandBoard(board) };
    expect(rankingPath(route)).toBe("/api/v1/charts/" + expected);
    expect(
      parseRoute(new URL(routeURL(route), "https://example.com").search, board.platform),
    ).toEqual(route);
  }
  const route = parseRoute("?source=apple-books&region=tw&chart=newest", apple);
  expect(rankingPath(route)).toBe("/api/v1/charts/apple-books/recommended?region=tw&limit=100");
  expect(parseRoute("?source=qidian&chart=rating", qidian).chart).toBe("popular");
});

it("opens the unified Top 50 and the original platform list with their own categories", () => {
  expect(rankingPath(parseRoute("?source=unified"))).toBe(
    "/api/v1/unified?chart=popular&wall=1&limit=50",
  );
  const united = parseRoute(
    "?source=unified&channel=international&chart=newest&category=小说&q=示例",
  );
  expect(decodeURIComponent(rankingPath(united))).toBe(
    "/api/v1/unified?chart=newest&international=1&category=小说&limit=50",
  );
  const single = parseRoute("?source=weread&channel=publish&category=科幻&region=jp", weread);
  expect(decodeURIComponent(rankingPath(single))).toBe(
    "/api/v1/charts/weread/popular?channel=publish&category=科幻&limit=100",
  );
  expect(parseRoute("?source=douban&category=科幻", douban).category).toBe("");
});

it("searches visible titles and authors across boards while preserving ranks and totals", () => {
  const boards = [
    panel(weread),
    panel(douban),
    { ...panel(apple), items: makeItems(apple, [{ title: "甲" }]) },
  ];
  expect(filterBoards(boards, " ")).toBe(boards);
  for (const keyword of ["图书", " tEsT "]) {
    const found = filterBoards(boards, keyword);
    expect(found.map((b) => b.platform.id)).toEqual(["weread", "douban"]);
    expect(
      found.every((b) => b.item_count === 20 && b.items.length === 1 && b.items[0].rank === 5),
    ).toBe(true);
  }
  expect(filterBoards(boards, "不存在")).toEqual([]);
  expect(matches(boards[0].items[1], "科幻")).toBe(false);
  expect(boards[0].items).toHaveLength(2);
});

it("distinguishes regions, local channels and numerical signals from author fallbacks", () => {
  expect(boardLabel(panel(weread))).toBe("出版");
  expect(boardLabel(panel(qidian))).toBe("网文");
  expect(boardLabel(panel(apple, "jp"))).toBe("日本");
  expect(boardLabel(panel(builtin("goodreads")!))).toBe("全球");
  const book = panel(weread).items[0];
  expect(metric(book)).toBe("");
  expect(metric({ ...book, metric_label: "1840 人在读" })).toBe("1,840 人在读");
  expect(metric({ ...book, metric_label: "1840 人在读" }, true)).toBe("1,840 在读");
  expect(
    metric({ ...book, source_id: "goodreads", score: 4.61, metric_label: "500 ratings" }),
  ).toBe("4.61★");
  expect(metric({ ...book, metric_label: "100%推荐 · 500条评论" })).toBe("100%推荐");
});

it("keeps readable snapshots and per-platform book identities even for shared URLs", () => {
  const { items, fetched_at } = panel(weread);
  const data: ChartResponse = {
    items,
    source_id: weread.id,
    chart_id: "popular",
    category: "",
    item_count: 2,
    stale: true,
    status: "challenge",
    ingest_mode: "direct",
    fetched_at,
    last_success_at: fetched_at,
    last_attempt_at: fetched_at,
  };
  expect(rankingFrom(data).books.map((b) => b.rank)).toEqual([1, 5]);
  expect(rankingFrom(undefined).books).toEqual([]);
  const sameURL = panel(douban).items[1];
  expect(bookId(nativeBook(sameURL))).not.toBe(bookId(nativeBook(items[1])));
});

it("shows only verified records without replacing the reader's selected edition", () => {
  const book = nativeBook(panel(weread).items[1]);
  const items = fuseCharts(
    [
      { platform: weread, items: [book.primary] },
      { platform: douban, items: makeItems(douban, [{ ...sample, rank: 11 }]) },
    ],
    "popular",
  );
  const details = withRecords(book, items);
  expect(details.primary).toBe(book.primary);
  expect(details.chart_sources.map((s) => s.rank)).toEqual([5, 11]);
  expect(withRecords(book, [])).toBe(book);
  expect(withRecords(book, [{ ...items[0], sources: [] }])).toBe(book);
  expect(withRecords(nativeBook({ ...book.primary, rank: 2 }), items).chart_sources).toHaveLength(
    1,
  );
});

it("keeps long point counts short on narrow panels and exact on full lists", () => {
  const item = { ...panel(qidian).items[0], metric_label: "1,537,775,104 积分" };
  expect(metric(item, true)).toBe("15.38亿积分");
  expect(metric(item)).toBe(item.metric_label);
});

it("drops incompatible switches on a change of chart", () => {
  expect(parseRoute("?chart=rating&sales=1&store=tw")).toEqual(parseRoute("?chart=rating"));
  expect(parseRoute("?chart=recommended&store=tw").store).toBe("tw");
  expect(parseRoute("?source=qidian&chart=recommended&category=hotsales", qidian).category).toBe(
    "",
  );
});
