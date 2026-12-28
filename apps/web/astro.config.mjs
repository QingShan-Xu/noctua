import { readFile, writeFile, readdir } from "node:fs/promises"
import { createHash } from "node:crypto"
import { defineConfig } from "astro/config"
import react from "@astrojs/react"
import tailwindcss from "@tailwindcss/vite"

const offline = {
  name: "noctua-offline",
  hooks: {
    async "astro:build:done"({ dir }) {
      const assets = await readdir(new URL("_astro/", dir))
      const files = ["/app/", "/mark.svg", ...assets.map((asset) => "/_astro/" + asset)]
      const source = await readFile(new URL("src/offline.js", import.meta.url), "utf8")
      const html = await readFile(new URL("app/index.html", dir))
      const id = createHash("sha256").update(html).update(JSON.stringify(files)).digest("hex").slice(0, 16)
      await writeFile(
        new URL("sw.js", dir),
        `const version="noctua-app-${id}",files=${JSON.stringify(files)};\n${source}`,
      )
    },
  },
}
export default defineConfig({
  integrations: [react(), offline],
  vite: { plugins: [tailwindcss()] },
})
