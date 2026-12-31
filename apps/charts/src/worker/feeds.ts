import type { ChartResponse, UnifiedResponse } from "../shared/types";
import { chartNames } from "../shared/taxonomy";

const xml = (s: string) =>
  s
    .replace(/[\u0000-\u0008\u000b\u000c\u000e-\u001f\ufffe\uffff]/gu, "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&apos;");
export function feed(
  chart: ChartResponse | UnifiedResponse,
  name: string,
  requestUrl: string,
  format: string,
) {
  const title = `Noctua · ${name} · ${chartNames[chart.chart_id]}`;
  const feed_url = new URL(requestUrl).href;
  const home_page_url = new URL("/", requestUrl).href;
  const updated = chart.fetched_at ?? new Date(0).toISOString();
  const items = chart.items.map((entry) => {
    const b = "primary" in entry ? entry.primary : entry;
    const key = "key" in entry ? entry.key : b.book_url || b.title;
    const id = `urn:noctua:${encodeURIComponent(key)}`;
    const url = b.platform_url || undefined;
    return {
      id,
      url,
      title: b.title,
      authors: b.authors.map((name) => ({ name })),
      tags: b.tags,
      content_text: b.description || b.metric_label || b.title,
      image: b.cover_url || undefined,
      date_modified: updated,
      _noctua: entry,
    };
  });
  if (format === "json")
    return new Response(
      JSON.stringify({
        version: "https://jsonfeed.org/version/1.1",
        title,
        home_page_url,
        feed_url,
        items,
      }),
      { headers: { "Content-Type": "application/feed+json; charset=utf-8" } },
    );
  const entries = items
    .map(
      (i) => `<entry><id>${xml(i.id)}</id><title>${xml(i.title)}</title><updated>${updated}</updated>
    ${i.url ? `<link href="${xml(i.url)}"/>` : ""}
    ${i.authors.map((a) => `<author><name>${xml(a.name)}</name></author>`).join("")}
    <content type="text">${xml(i.content_text)}</content></entry>`,
    )
    .join("\n");
  return new Response(
    `<?xml version="1.0" encoding="utf-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <id>${xml(feed_url)}</id><title>${xml(title)}</title><updated>${updated}</updated>
  <author><name>Noctua</name></author><link rel="self" href="${xml(feed_url)}"/>
  <link href="${xml(home_page_url)}"/>${entries}
</feed>`,
    { headers: { "Content-Type": "application/atom+xml; charset=utf-8" } },
  );
}
