import { expect, it } from "vitest";
import { builtin } from "../src/worker/adapters";
import { makeItems, type Book } from "../src/worker/adapters/base";
import { fuseCharts, isbn13 } from "../src/worker/engine/fusion";

function lane(id: string, ...books: Book[]) {
  const platform = builtin(id)!;
  return { platform, items: makeItems(platform, books) };
}

it("validates ISBN checksums including ISBN-10 X", () => {
  expect(isbn13("0-306-40615-2")).toBe("9780306406157");
  expect(isbn13("080442957X")).toBe("9780804429573");
  for (const code of ["0-306-40615-3", "9780306406158", "1234567890128", "100"])
    expect(isbn13(code)).toBe("");
});
it("matches cleaned title and author and enriches a degraded primary without mutating editions", () => {
  const douban = lane("douban", {
    title: "《示例》（全三册）",
    authors: ["（美）乙 编著"],
    cover_degraded: true,
    cover_url: "https://example.com/a",
    description: "简介",
    score: 9,
    tags: ["科幻"],
    rank: 2,
  });
  const other = lane("weread", {
    title: "示例（精装）",
    authors: ["[中]乙著"],
    cover_url: "https://example.com/b",
    isbn: "0306406152",
    tags: ["小说"],
    rank: 1,
  });
  const result = fuseCharts([douban, other], "popular");
  expect(result).toHaveLength(1);
  expect(result[0].primary).toMatchObject({
    source_id: "douban",
    cover_url: "https://example.com/b",
    cover_degraded: false,
    description: "简介",
    isbn: "9780306406157",
    score: 9,
    tags: ["科幻", "小说"],
  });
  expect(result[0].sources[0].cover_degraded).toBe(true);
  expect(result[0].fusion_score).toBe(
    Math.round(((0.95 / 14 + 1 / 13) * 1.25 + 0.0004 * 9) * 10000) / 10000,
  );
  expect(result[0].chart_sources.map((v) => v.source_id)).toEqual(["weread", "douban"]);
});
it("resolves a late bridge between ISBN and title aliases, only scores a platform once", () => {
  const lanes = [
    lane("weread", { title: "A", isbn: "0306406152", rank: 4, book_url: "https://example.com/a" }),
    lane("douban", { title: "乙", authors: ["甲"], rank: 3 }),
    lane("openlibrary", { title: "乙", authors: ["甲"], isbn: "9780306406157" }),
    lane("weread", { title: "A", isbn: "9780306406157", rank: 2, book_url: "https://example.com/b" }),
  ];
  const r = fuseCharts(lanes, "rating");
  expect(r).toHaveLength(1);
  expect(r[0].chart_sources).toHaveLength(3);
  expect(r[0].chart_sources[0].rank).toBe(2);
  expect(r[0].sources).toHaveLength(4);
  expect(r[0].fusion_score).toBe(
    Math.round(((1 / 14 + 0.95 / 15 + 0.65 / 13) * 1.5 + 0.0004 * 2) * 10000) / 10000,
  );
});
it("does not reuse unsupported charts, outranks a single first place with consensus", () => {
  const lanes = [
    lane("apple-books", { title: "A" }),
    lane("pragmatic", { title: "A" }),
    lane("weread", { title: "A" }, { title: "B" }),
    lane("douban", { title: "B", rank: 2 }),
  ];
  expect(fuseCharts(lanes, "rating").map((b) => b.primary.title)).toEqual(["B", "A"]);
  expect(fuseCharts(lanes, "popular")[0].primary.title).toBe("A");
});
it("folds full-width and traditional titles and names without changing the upstream text", () => {
  const books = fuseCharts(
    [
      lane("books-tw", { title: "《圖書Ａ》（精裝）", authors: ["乙"] }),
      lane("weread", { title: "图书a", authors: ["乙"] }),
    ],
    "popular",
  );
  expect(books).toHaveLength(1);
  expect(books[0].sources[0].title).toContain("圖書");
});
