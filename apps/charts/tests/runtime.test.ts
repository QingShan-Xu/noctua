import { expect, it } from "vitest";
import { env } from "cloudflare:workers";
it("runs inside workerd with D1 and GB18030", async () => {
  expect(await env.DB.prepare("SELECT 1").first("1")).toBe(1);
  expect(new TextDecoder("gb18030").decode(Uint8Array.of(0xd6, 0xd0))).toBe("中");
});
