import { readFile } from "node:fs/promises";

const [source, chart, file] = process.argv.slice(2);
const { CHARTS_BASE_URL, ADMIN_TOKEN } = process.env;
if (!source || !chart || !file || !CHARTS_BASE_URL || !ADMIN_TOKEN) {
  throw new Error(
    "Set CHARTS_BASE_URL and ADMIN_TOKEN, then run pnpm push-snapshot <source> <chart> <file.json>",
  );
}
const url = new URL(
  "/api/v1/ingest/" + encodeURIComponent(source) + "/" + encodeURIComponent(chart),
  CHARTS_BASE_URL,
);
if (url.protocol !== "https:" && url.hostname !== "127.0.0.1") throw new Error("Use HTTPS or loopback");
const data = JSON.parse(await readFile(file, "utf8"));
const response = await fetch(url, {
  method: "POST",
  redirect: "error",
  signal: AbortSignal.timeout(15000),
  headers: { Authorization: "Bearer " + ADMIN_TOKEN, "Content-Type": "application/json" },
  body: JSON.stringify(Array.isArray(data) ? { items: data } : data),
});
if (!response.ok) throw new Error("Push failed with HTTP " + response.status);
const { item_count, status, applied } = await response.json();
console.log(JSON.stringify({ source, chart, item_count, status, applied }));
