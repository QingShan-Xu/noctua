import type { Status } from "../shared/types";

export const MiB = 1024 * 1024;

export class UpstreamError extends Error {
  constructor(
    public status: Status,
    message: string,
    public httpStatus?: number,
  ) {
    super(message);
  }
}

export function publicUrl(value: string): URL | null {
  let url: URL;
  try {
    url = new URL(value);
  } catch {
    return null;
  }
  const host = url.hostname.replace(/\.$/, "");
  // URL canonicalizes decimal, abbreviated and hex IP literals before this check.
  if (
    !/^https?:$/.test(url.protocol) ||
    url.username ||
    url.password ||
    url.port ||
    !/^(?:[a-z0-9-]+\.)+[a-z][a-z0-9-]*$/i.test(host) ||
    /(?:^|\.)(?:localhost|local|localdomain|lan|home|internal|intranet|arpa|metadata|nip\.io|sslip\.io|localtest\.me|lvh\.me)$/i.test(
      host,
    )
  )
    return null;
  return url;
}

export async function readBoundedBytes(response: Pick<Response, "body">, maxBytes: number) {
  const reader = response.body?.getReader();
  if (!reader) return new Uint8Array();
  const result = new Uint8Array(maxBytes);
  let size = 0;
  try {
    while (size < maxBytes) {
      const { done, value } = await reader.read();
      if (done) return result.subarray(0, size);
      const length = Math.min(maxBytes - size, value.byteLength);
      result.set(value.subarray(0, length), size);
      size += length;
    }
    await reader.cancel();
    return result;
  } finally {
    reader.releaseLock();
  }
}

// Some upstreams serve raw gzip as a file, without Content-Encoding.
async function bodyBytes(response: Response, maxBytes: number) {
  if (!response.body) return new Uint8Array();
  const reader = response.body.getReader();
  const first = await reader.read();
  if (first.done) {
    reader.releaseLock();
    return new Uint8Array();
  }
  const stream = new ReadableStream<Uint8Array>({
    start(controller) {
      controller.enqueue(first.value);
    },
    async pull(controller) {
      const r = await reader.read();
      if (r.done) controller.close();
      else controller.enqueue(r.value);
    },
    cancel(reason) {
      return reader.cancel(reason);
    },
  });
  const gzip = first.value[0] === 31 && (first.value[1] === 139 || first.value.length === 1);
  const body = gzip ? stream.pipeThrough(new DecompressionStream("gzip")) : stream;
  return readBoundedBytes({ body }, maxBytes);
}

export interface ReadOptions {
  headers?: Record<string, string>;
  charset?: string;
  maxBytes?: number;
  truncate?: boolean;
  dangdangRedirect?: boolean;
  timeout?: number;
}
export async function fetchText(input: string, options: ReadOptions = {}) {
  let url = publicUrl(input);
  if (!url) throw new UpstreamError("error", "上游地址无效");
  const signal = AbortSignal.timeout(options.timeout ?? 12000);
  for (let redirect = 0; ; redirect++) {
    const response = await fetch(url.href, { headers: options.headers, signal, redirect: "manual" });
    const status = response.status;
    if ([202, 403, 418].includes(status) || response.headers.get("cf-mitigated") === "challenge") {
      await response.body?.cancel();
      throw new UpstreamError("challenge", "上游要求验证，请配置 Relay 或 Push Ingest", status);
    }
    if (!response.ok) {
      const location = response.headers.get("location");
      await response.body?.cancel();
      if (options.dangdangRedirect && location && [301, 302, 308].includes(status) && redirect < 2) {
        const target = publicUrl(new URL(location, url).href);
        if (target?.hostname === "bang.dangdang.com" && url.hostname === target.hostname) {
          url = target;
          continue;
        }
      }
      throw new UpstreamError(status === 401 ? "auth_required" : "error", `上游 HTTP ${status}`, status);
    }
    const max = options.maxBytes ?? 2 * MiB;
    const bytes = await bodyBytes(response, max + Number(!options.truncate));
    if (bytes.length > max) throw new UpstreamError("error", "上游响应超过大小限制", status);
    const text = new TextDecoder(options.charset ?? "utf-8").decode(bytes);
    if (
      /probe\.js|cf-chl-|\/cdn-cgi\/challenge-platform|<title>\s*(?:Just a moment|WAF拦截|Attention Required)/i.test(
        text,
      )
    ) {
      throw new UpstreamError("challenge", "上游验证页，请配置 Relay 或 Push Ingest", status);
    }
    return { text, status };
  }
}

export async function digest(input: string) {
  return crypto.subtle.digest("SHA-256", new TextEncoder().encode(input));
}
export async function hash(input: string) {
  return Array.from(new Uint8Array(await digest(input)), (x) => x.toString(16).padStart(2, "0")).join(
    "",
  );
}
export async function authorized(token: string, provided: string) {
  const [a, b] = await Promise.all([digest(token), digest(provided)]);
  return crypto.subtle.timingSafeEqual(a, b);
}
