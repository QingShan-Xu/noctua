import type { Platform } from "../shared/types";
import { failure } from "./adapters/base";
import { mapFeed } from "./external";
import { fetchText, MiB, publicUrl } from "./http";
import { InvalidRequest } from "./query";

// On shared COS infrastructure only the named host is trusted.
const weReadCosHost = "wfqqreader-1252317822.image.myqcloud.com";
const coverDomains = [
  "weread.qq.com",
  weReadCosHost,
  "qpic.cn",
  "qidian.cn",
  "qidian.com",
  "qidian.qpic.cn",
  "bookcover.yuewen.com",
  "mzstatic.com",
  "covers.openlibrary.org",
  "doubanio.com",
  "ddimg.cn",
  "file.ituring.com.cn",
  "pragprog.com",
  "media.pragprog.com",
  "images-na.ssl-images-amazon.com",
  "m.media-amazon.com",
  "images.gr-assets.com",
  "i.gr-assets.com",
  "images.books.com.tw",
  "im1.book.com.tw",
  "books.com.tw",
  "images.penguinrandomhouse.com",
  "static01.nyt.com",
  "s1.nyt.com",
  "p6-novel.byteimg.com",
];
function coverTarget(input: string, redirected = false) {
  const target = publicUrl(input);
  const nyt =
    target?.hostname === "storage.googleapis.com" &&
    target.pathname.startsWith("/du-prd/books/images/");
  if (!target) return null;
  const matches = (domain: string) =>
    target.hostname === domain ||
    (domain !== weReadCosHost && target.hostname.endsWith("." + domain));
  return nyt || coverDomains.some(matches) || (redirected && matches("archive.org"))
    ? target
    : null;
}
export async function coverProxy(input: string) {
  let target = coverTarget(input);
  if (!target) throw new InvalidRequest("封面域名未获允许", 403);
  let upstream;
  try {
    const signal = AbortSignal.timeout(12000);
    for (let hops = 0; ; hops++) {
      upstream = await fetch(target.href, { redirect: "manual", signal });
      if (![301, 302, 303, 307, 308].includes(upstream.status)) break;
      await upstream.body?.cancel();
      const location = upstream.headers.get("Location");
      if (!location || hops === 3) throw new Error("Invalid cover redirect");
      target = coverTarget(new URL(location, target).href, true);
      if (!target) throw new Error("Forbidden cover redirect");
    }
  } catch {
    return Response.json({ error: "封面请求失败" }, { status: 502 });
  }
  const type = upstream.headers.get("Content-Type")?.split(";")[0].trim() ?? "";
  if (upstream.status !== 200 || !/^image\/(jpeg|png|webp|avif|gif|bmp|x-icon)$/i.test(type)) {
    await upstream.body?.cancel();
    return Response.json({ error: "上游未提供可用图片" }, { status: 502 });
  }
  const headers = new Headers({
    "Content-Type": type,
    "Cache-Control": "public, max-age=86400, s-maxage=604800",
    "X-Content-Type-Options": "nosniff",
  });
  return new Response(upstream.body, { headers });
}
export async function preview(body: Record<string, unknown>) {
  const url = publicUrl(String(body.url ?? body.feed_url ?? ""));
  if (!url) throw new InvalidRequest("仅允许公开 HTTP(S) 域名", 403);
  const fields = body.field_map;
  if (
    fields != null &&
    (typeof fields !== "object" ||
      Array.isArray(fields) ||
      Object.values(fields).some((v) => typeof v !== "string"))
  )
    throw new InvalidRequest("无效字段映射");
  try {
    const { text } = await fetchText(url.href, { maxBytes: MiB, timeout: 8000 });
    const platform: Platform = {
      id: "preview",
      name: "预览",
      description: "",
      region: "global",
      channels: ["publish"],
      charts: ["popular"],
      categories: [],
      weight: 1,
      ingest_mode: "external_feed",
    };
    const items = mapFeed(
      JSON.parse(text),
      platform,
      fields as Record<string, string> | undefined,
      url.href,
    );
    return Response.json({ items, item_count: items.length });
  } catch (e) {
    return Response.json(failure(e), { status: 502 });
  }
}
