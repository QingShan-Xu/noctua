import { test } from "node:test"
import assert from "node:assert/strict"
import { spawn, execFileSync } from "node:child_process"
import { createHash, randomUUID } from "node:crypto"
import { once } from "node:events"
import { copyFile, mkdir, mkdtemp, readFile, rm, writeFile } from "node:fs/promises"
import { createServer } from "node:http"
import { tmpdir } from "node:os"
import { join, resolve } from "node:path"
import { strToU8, zipSync } from "fflate"
import { chromium } from "playwright"

const passage = "晨雾慢慢散去，渡口的第一班船离开了岸边。"
function epub(title) {
  const chapter = (name) =>
    strToU8(
      '<html xmlns="http://www.w3.org/1999/xhtml"><head><title>' +
        name +
        "</title></head><body><h1>" +
        name +
        "</h1>" +
        ("<p>" + passage + "船舷掠过清亮的水面，一行白鸟正飞往远山。</p>").repeat(45) +
        "</body></html>",
    )
  return zipSync({
    mimetype: [strToU8("application/epub+zip"), { level: 0 }],
    "META-INF/container.xml": strToU8(
      '<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="book.opf" media-type="application/oebps-package+xml"/></rootfiles></container>',
    ),
    "book.opf": strToU8(
      '<package xmlns="http://www.idpf.org/2007/opf" version="2.0" unique-identifier="id"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>' +
        title +
        '</dc:title><dc:creator>test</dc:creator><dc:identifier id="id">fixture</dc:identifier><dc:language>zh</dc:language></metadata><manifest><item id="one" href="one.xhtml" media-type="application/xhtml+xml"/><item id="two" href="two.xhtml" media-type="application/xhtml+xml"/></manifest><spine><itemref idref="one"/><itemref idref="two"/></spine></package>',
    ),
    "one.xhtml": chapter("渡口"),
    "two.xhtml": chapter("远山"),
  })
}

// An independent, offline sample exercises the unmodified production server.
// External plugin code, UI selectors and protocol fixtures stay outside the project.
async function sample(dir) {
  const title = "河岸随笔"
  const hash = (data) => createHash("sha256").update(data)
  const code = [
    'import {readFile,writeFile} from "node:fs/promises"',
    'const book={title:"' + title + '",book_url:"ref?a=1&b=2",format:"epub"}',
    'export async function grant(){await writeFile("/data/granted","yes");return true}',
    'export async function search(){try{await readFile("/data/granted")}catch{return {needsAuth:true,message:"Connect"}}return [book]}',
    "export function discover(){return [book]}",
    'export function getDetail(ref){return ref===book.book_url?{...book,description:"Fixture detail"}:{error:"Invalid reference"}}',
    "export async function download(ref,path){const items=await search();if(items.needsAuth)return items;await writeFile(path,new Uint8Array([" +
      epub(title).join(",") +
      ']));return {path,format:"epub"}}',
  ].join("\n")
  const manifest = {
    id: "demo",
    name: "Demo",
    description: "Reader fixture",
    version: "1.0.0",
    entrypoint: "main.js",
    ui: "ui/index.html",
    permissions: ["storage:sandbox", "ui:webview"],
    capabilities: ["content_source"],
    sha256: hash(code).digest("hex"),
  }
  const files = {
    "main.js": code,
    "plugin.json": JSON.stringify(manifest),
    "ui/index.html":
      '<!doctype html><html><head></head><body><button>Connect</button><script>document.querySelector("button").onclick=async()=>{await noctuaPlugin.call("grant");noctuaPlugin.notify("auth-changed")}</script></body></html>',
  }
  const digest = createHash("sha256")
  await mkdir(join(dir, "demo", "ui"), { recursive: true })
  for (const [name, text] of Object.entries(files)) {
    await writeFile(join(dir, "demo", name), text)
    digest.update(name + "\0").update(hash(text).digest())
  }
  const entry = {
    id: manifest.id,
    name: manifest.name,
    version: manifest.version,
    package_url: "demo",
    sha256: digest.digest("hex"),
  }
  await writeFile(join(dir, "registry.json"), JSON.stringify([entry]))
  return {
    title,
    query: "河岸",
    ready: "button",
    submit: "button",
    connected: "button",
    detail: "Fixture detail",
  }
}

async function serveFixtures(scenario, servers) {
  const requested = new Set()
  const listen = async (handler) => {
    const http = createServer(handler)
    servers.push(http)
    http.listen(0, "127.0.0.1")
    await once(http, "listening")
    return "http://127.0.0.1:" + http.address().port
  }
  const cdn = await listen((_req, res) => {
    requested.add("epub")
    res.writeHead(200, { "Content-Type": "application/epub+zip" }).end(epub(scenario.title))
  })
  const origin = await listen((req, res) => {
    const path = new URL(req.url, "http://127.0.0.1").pathname
    const body = scenario.responses[path]
    if (!body) return res.writeHead(404).end()
    requested.add(path)
    res
      .writeHead(200, { "Content-Type": "application/json" })
      .end(JSON.stringify(body).replaceAll("{{cdn}}", cdn))
  })
  return { origin, requested }
}

async function build(dir, loopback) {
  const binary = join(dir, "server")
  const flags = ["build", "-mod=readonly", "-modfile=" + join(dir, "fixture.mod"), "-o", binary]
  for (const ext of ["mod", "sum"]) await copyFile(resolve("../../go." + ext), join(dir, "fixture." + ext))
  if (loopback) {
    // The CLI does not expose the runtime's test-only loopback opt-in.
    // Apply it solely in the temporary build, never in the production tree.
    const main = resolve("../../apps/server/main.go")
    const original = await readFile(main, "utf8")
    const replacement = original.replace(
      "plugin.Options{Proxy: *proxy}",
      "plugin.Options{Proxy: *proxy, AllowLoopbackForTests: true}",
    )
    assert.ok(replacement !== original)
    const overlay = join(dir, "overlay.json"),
      entry = join(dir, "entry.go")
    await writeFile(entry, replacement)
    await writeFile(overlay, JSON.stringify({ Replace: { [main]: entry } }))
    flags.push("-overlay", overlay)
  }
  execFileSync("go", [...flags, "./apps/server"], {
    cwd: resolve("../.."),
    env: { ...process.env, CGO_ENABLED: "0" },
  })
  return binary
}

const button = (p, name) => p.getByRole("button", { name, exact: true })
const tab = (p) => p.getByRole("tab", { name: "书源", exact: true })
async function connect(p, url, token) {
  await p.goto(url + "/app/")
  await p.waitForSelector("astro-island:not([ssr])")
  assert.equal(await tab(p).count(), 0)
  await p.getByTitle("打开工作台").click()
  await button(p, "插件").click()
  await button(p, "设置服务器").click()
  await p.locator("input[type=url]").fill(url)
  await p.locator("input[type=password]").fill(token)
  await button(p, "连接服务器").click()
  await button(p, "刷新书库").waitFor()
}

async function exercise(t, external) {
  const dir = await mkdtemp(join(tmpdir(), "noctua-web-"))
  const servers = []
  let child, browser
  try {
    const scenario = external ? JSON.parse(process.env.NOCTUA_PLUGIN_SCENARIO) : await sample(dir)
    const imports = external ? resolve(process.env.NOCTUA_PLUGIN_DIR) : dir
    const mocks = external ? await serveFixtures(scenario, servers) : undefined
    const binary = await build(dir, external)
    const token = randomUUID()
    child = spawn(
      binary,
      [
        "-addr",
        "127.0.0.1:0",
        "-data-dir",
        join(dir, "library"),
        "-import-dir",
        imports,
        "-web-dir",
        resolve("dist"),
      ],
      {
        cwd: dir,
        env: { HOME: dir, NOCTUA_TOKEN: token, NOCTUA_LEGACY_DIR: join(dir, "legacy") },
        stdio: ["ignore", "pipe", "pipe"],
      },
    )
    const line = await Promise.race([
      once(child.stdout, "data"),
      once(child, "exit").then(() => {
        throw Error("Go server failed to start")
      }),
    ])
    const url = String(line[0]).match(/http:\/\/127\.0\.0\.1:\d+/)[0]
    browser = await chromium.launch({
      args: ["--force-device-scale-factor=2"],
      channel: process.env.CHROME_CHANNEL || "chrome",
    })
    const errors = [],
      networkDiagnostics = [],
      challenges = [],
      statuses = []
    const review = external && process.env.NOCTUA_PLUGIN_REVIEW
    const newPage = async () => {
      const p = await browser.newPage({ viewport: { width: 1440, height: 900 }, deviceScaleFactor: 2 })
      p.setDefaultTimeout(8500)
      p.on("pageerror", (e) => errors.push(e.name))
      p.on("response", (res) => {
        const path = new URL(res.url()).pathname
        if (res.status() === 401 && (path.endsWith("/search") || path.endsWith("/acquire")))
          challenges.push(res)
        else if (res.status() >= 400) errors.push("HTTP " + res.status() + " " + path)
        if (res.request().method() !== "OPTIONS") statuses.push([path.split("/").at(-1), res.status()])
      })
      p.on("console", (msg) => {
        if (msg.type() !== "error") return
        // Chromium can report a handled HTTP challenge as a network diagnostic.
        const request = challenges.find((r) => r.url() === msg.location().url && r.frame().page() === p)
        if (request && msg.text().includes("401")) networkDiagnostics.push(request)
        else errors.push(msg.text())
      })
      return p
    }
    let p = await newPage()
    async function capture(file) {
      if (!review) return
      assert.deepEqual(errors, [])
      assert.ok(!networkDiagnostics.some((r) => r.frame().page() === p))
      await p.mouse.move(3, 3)
      await p.evaluate(() => document.fonts.ready)
      await mkdir(review, { recursive: true })
      const png = await p.screenshot({ path: join(review, file + ".png"), animations: "disabled" })
      assert.deepEqual([png.readUInt32BE(16), png.readUInt32BE(20)], [2880, 1800])
    }
    await connect(p, url, token)
    await button(p, "插件").click()
    assert.equal(await tab(p).count(), 0)
    const registryResponse = p.waitForResponse((r) => new URL(r.url()).pathname.endsWith("/registry"))
    await button(p, "加载市场").click()
    const entries = await (await registryResponse).json()
    const entry = entries[0]
    const install = p.waitForResponse((r) => r.status() === 201 && r.url().endsWith("/plugins/install"))
    await button(p, "安装").first().click()
    assert.ok((await install).request().postDataJSON().sha256 === entry.sha256)
    await tab(p).waitFor()
    await button(p, "打开界面").waitFor()
    await capture("13-web-studio-plugins")
    const toggle = p.getByRole("switch")
    await toggle.click()
    await tab(p).waitFor({ state: "detached" })
    await toggle.click()
    await tab(p).waitFor()
    await p.keyboard.press("Escape")
    async function search() {
      await tab(p).click()
      await p.getByLabel("书源搜索").fill(scenario.query)
      await button(p, "搜索").click()
    }
    await search()
    const iframe = p.locator(".plugin-frame iframe")
    await iframe.waitFor()
    assert.equal(challenges.length, 1)
    const auth = await challenges[0].json()
    assert.equal(auth.needs_auth, true)
    assert.equal(auth.plugin_id, entry.id)
    assert.equal(await iframe.getAttribute("sandbox"), "allow-scripts")
    const f = iframe.contentFrame()
    await f.locator(scenario.ready).waitFor()
    const inner = p.frames().find((frame) => frame.parentFrame())
    const scoped = new URL(inner.url()).searchParams.get("ui_token")
    assert.ok(scoped && scoped !== token)
    assert.equal(await inner.evaluate(() => self.origin), "null")
    assert.equal(await inner.evaluate(() => innerWidth), 560)
    assert.deepEqual(
      await p.locator(".plugin-frame").evaluate((el) => [el.offsetWidth, el.offsetHeight]),
      [560, 680],
    )
    await inner.evaluate(() =>
      parent.postMessage({ type: "noctua-plugin", plugin_id: "different", event: "close" }, "*"),
    )
    await p.evaluate(
      (id) => window.postMessage({ type: "noctua-plugin", plugin_id: id, event: "close" }, "*"),
      entry.id,
    )
    await inner.evaluate(() => {
      window.__NOCTUA_PROXY__ = true
      window.noctuaPlugin.notify("toast", { message: "Ready" })
    })
    await p.getByText("Ready", { exact: true }).waitFor()
    assert.equal(
      await inner.evaluate(async () => {
        try {
          await window.noctuaPlugin.call("missingMethod")
          return false
        } catch {
          return true
        }
      }),
      true,
    )
    for (const [selector, value] of scenario.fields ?? [])
      await f.locator(selector).fill(value.replace("{{origin}}", mocks.origin))
    const proxyCall = p.waitForResponse(
      (r) =>
        r.url().includes("/call/") &&
        r.request().frame() === p.mainFrame() &&
        r.request().method() === "POST",
    )
    if (scenario.event) {
      t.diagnostic("External UI driven by a synthetic " + scenario.event + " event, not a native click")
      await f.locator(scenario.submit).dispatchEvent(scenario.event, { cancelable: true, bubbles: true })
    } else await f.locator(scenario.submit).click()
    const result = await proxyCall
    assert.equal(result.status(), 200)
    assert.ok((await result.request().allHeaders()).authorization === "Bearer " + token)
    await iframe.waitFor({ state: "detached" })
    await p.locator(".source-results h2").first().waitFor()
    assert.equal(statuses.filter(([name]) => name === "search").length, 2)
    assert.deepEqual(errors, [])
    t.diagnostic("One structured 401 challenge, scoped UI redirect and one successful search retry")
    // Verify a fresh connected page reuses the plugin's own server-side state.
    await p.close()
    p = await newPage()
    await connect(p, url, token)
    await p.keyboard.press("Escape")
    await tab(p).click()
    await button(p, "打开插件界面").click()
    const connected = p.frameLocator(".plugin-frame iframe")
    await connected.locator(scenario.connected).waitFor()
    await capture("14-web-plugin-iframe-ui")
    await connected
      .locator(scenario.connected)
      .first()
      .evaluate(() => window.noctuaPlugin.notify("close"))
    await button(p, "发现").click()
    await p.locator(".source-results h2").first().waitFor()
    await search()
    await p.getByRole("heading", { name: /搜索结果/ }).waitFor()
    const first = p.locator(".source-results article").first()
    assert.equal(await first.locator("h2").innerText(), scenario.title)
    await button(first, "详情").click()
    await p.getByText(scenario.detail, { exact: true }).waitFor()
    await button(p.getByRole("dialog"), "下载入库").click()
    await button(first, "开始阅读").waitFor()
    await capture("15-web-plugin-search-and-acquire")
    await button(first, "开始阅读").click()
    await p.locator(".folio.dual p").filter({ hasText: passage }).first().waitFor()
    assert.equal(await p.locator(".folio article").evaluate((el) => getComputedStyle(el).columnCount), "2")
    await button(p, "书架").click()
    await p.getByTitle("阅读 " + scenario.title).waitFor()
    await p.getByTitle("打开工作台").click()
    await button(p, "插件").click()
    await button(p, "卸载").click()
    await button(p, "确认卸载").click()
    await tab(p).waitFor({ state: "detached" })
    assert.equal(challenges.length, 1)
    for (const name of ["discover", "detail", "acquire", "chapters"])
      assert.ok(
        statuses.some(([key, status]) => key === name && status === 200),
        name,
      )
    if (external)
      for (const path of ["epub", ...Object.keys(scenario.responses)]) assert.ok(mocks.requested.has(path))
    if (!external) {
      await p.locator(".plugin-direct summary").click()
      await p.getByLabel("插件包地址").fill("demo")
      await button(p, "直接安装").click()
      await tab(p).waitFor()
      await p.setViewportSize({ width: 390, height: 844 })
      await button(p, "打开界面").click()
      await p.locator(".plugin-frame iframe").waitFor()
      assert.ok(
        await p
          .locator(".plugin-frame")
          .evaluate((el) => el.offsetWidth <= innerWidth && el.offsetHeight <= innerHeight),
      )
      await button(p, "关闭插件界面").click()
      await p.keyboard.press("Escape")
      await button(p, "书源").click()
      await button(p, "发现").click()
      await p.locator(".source-results h2").waitFor()
      assert.equal(await p.evaluate(() => document.documentElement.scrollWidth), 390)
      // Discovery is public, but this fresh installation requires authorization to acquire.
      await button(p, "下载入库").click()
      await p.frameLocator(".plugin-frame iframe").getByRole("button", { name: "Connect" }).click()
      await button(p, "开始阅读").waitFor()
      assert.equal(challenges.length, 2)
      assert.equal((await challenges[1].json()).plugin_id, entry.id)
      assert.deepEqual(
        statuses.filter(([key]) => key === "acquire").map(([, status]) => status),
        [200, 401, 200],
      )
    }
    assert.ok(networkDiagnostics.length <= challenges.length)
    t.diagnostic("Browser HTTP 401 diagnostics matching expected challenges: " + networkDiagnostics.length)
    if (!external) {
      await p.setViewportSize({ width: 1440, height: 900 })
      await p.getByTitle("打开工作台").click()
    }
    await button(p, "同步与 OPDS").click()
    await button(p, "断开连接").click()
    await button(p, "连接服务器").waitFor()
    await p.reload()
    await p.getByTitle("阅读 " + scenario.title).click()
    await p.locator(".folio.dual p").filter({ hasText: passage }).first().waitFor()
    assert.deepEqual(errors, [])
    t.diagnostic("Clean review page, EPUB in shelf, dual-column prose verified")
  } finally {
    await browser?.close()
    if (child && child.exitCode === null && child.signalCode === null) {
      const stopped = once(child, "exit")
      child.kill("SIGTERM")
      await stopped
    }
    for (const server of servers) {
      server.close()
      server.closeAllConnections()
    }
    await rm(dir, { recursive: true, force: true })
  }
}

test("Go server plugin lifecycle, isolated UI, authentication, EPUB and mobile layout", (t) =>
  exercise(t, false))
if (process.env.NOCTUA_PLUGIN_SCENARIO) {
  test("External registry, sandbox UI, mock API and CDN, acquisition into the live Go shelf", (t) =>
    exercise(t, true))
}
