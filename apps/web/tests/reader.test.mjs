import { test, before, after } from "node:test"
import { strict as assert } from "node:assert"
import { createServer } from "node:http"
import { readFile } from "node:fs/promises"
import { chromium } from "playwright"
import { zipSync, strToU8 } from "fflate"

let browser, server, origin
const errors = []
before(async () => {
  server = createServer(async (req, res) => {
    const path = new URL(req.url, "http://127.0.0.1").pathname
    const file = path.includes(".") ? path : path.replace(/\/$/, "") + "/index.html"
    const mime = { html: "text/html", js: "text/javascript", css: "text/css", svg: "image/svg+xml" }
    try {
      const body = await readFile(new URL("../dist" + file, import.meta.url))
      res.setHeader("Content-Type", mime[file.split(".").pop()])
      res.end(body)
    } catch {
      res.writeHead(404).end()
    }
  })
  await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve))
  origin = "http://127.0.0.1:" + server.address().port
  browser = await chromium.launch({ channel: process.env.CHROME_CHANNEL || "chrome" })
})
after(async () => {
  await browser?.close()
  server.close()
  assert.deepEqual(errors, [])
})
async function page(path = "/app", width = 1440) {
  const p = await browser.newPage({ viewport: { width, height: 900 } })
  p.setDefaultTimeout(4500)
  p.on("console", (msg) => {
    if (msg.type() === "error") errors.push(msg.text())
  })
  p.on("pageerror", (e) => errors.push(e.message))
  await p.goto(origin + path)
  await p.waitForSelector("astro-island:not([ssr])")
  return p
}
async function readSample(p) {
  if (p.viewportSize().width < 1024) {
    await p.locator(".main-cover").click()
  } else {
    await p.getByTitle("阅读 东坡文选").click()
    await p.locator(".title-start,.folio").first().waitFor()
    if (await p.locator(".title-start").count()) await button(p, "开始阅读").click()
  }
  await p.locator(".folio").waitFor()
}
async function selection(p, text) {
  await p.evaluate((text) => {
    const span = [...document.querySelectorAll(".folio p span")].find((el) => el.textContent.includes(text))
    const node = span.querySelector("mark")?.firstChild ?? span.firstChild,
      at = node.textContent.indexOf(text)
    getSelection().setBaseAndExtent(node, at, node, at + text.length)
  }, text)
  await p.locator(".pill").waitFor()
}
const button = (p, name) => p.getByRole("button", { name, exact: true })
test("all static pages fit both languages on narrow and wide screens", async () => {
  const p = await page("/")
  for (const path of ["/", "/en", "/docs", "/en/docs"]) {
    await p.goto(origin + path)
    for (const width of [375, 768, 1440]) {
      await p.setViewportSize({ width, height: 900 })
      assert.equal(
        await p.evaluate(() => document.documentElement.scrollWidth),
        width,
        path + " has horizontal overflow",
      )
    }
  }
  await p.goto(origin + "/")
  await p.getByTitle("象牙纸").click()
  await p.getByTitle("典籍竖排").click()
  const spread = p.locator('.showcase[data-paper="1"] .vertical')
  assert.match(await spread.innerText(), /少焉/)
  await p.getByTitle("下一页").click()
  assert.match(await spread.innerText(), /于是饮酒乐甚/)
  assert.doesNotMatch(await spread.innerText(), /少焉/)
  await p.close()
})
test("reader reopens at the same page, saves precise notes, exports and searches", async () => {
  const p = await page()
  await readSample(p)
  await selection(p, "清风徐来，水波不兴。")
  assert.equal(
    await p.locator(".pill").evaluate((el) => getComputedStyle(el).backdropFilter),
    "blur(24px) saturate(1.8)",
  )
  await button(p, "想法").click()
  await p.locator("textarea").fill("fixture")
  await button(p, "保存").click()
  assert.equal(await p.locator("mark").innerText(), "清风徐来，水波不兴。")
  await p.keyboard.press("ArrowRight")
  await p.waitForFunction(() => document.querySelector(".folio-number").innerText.startsWith("2"))
  await p.keyboard.press("Escape")
  await p.reload()
  await readSample(p)
  await p.waitForFunction(() => document.querySelector(".folio-number").innerText.startsWith("2"))
  await p.keyboard.press("Control+k")
  await p.locator(".commands input").fill("fixt")
  await p.keyboard.press("Enter")
  await p.waitForFunction(() => document.querySelector(".folio-number").innerText.startsWith("1"))
  await p.keyboard.press("Escape")
  await button(p, "思绪").click()
  assert.equal(await p.locator(".entry p").first().innerText(), "fixture")
  for (const format of ["Markdown", "JSON", "下载 SVG"]) {
    if (format === "下载 SVG") await p.getByTitle("生成书摘卡片").first().click()
    const [file] = await Promise.all([p.waitForEvent("download"), button(p, format).click()])
    const content = await readFile(await file.path(), "utf8")
    assert.ok(content.includes("清风徐来，水波不兴。"))
  }
  await p.close()
})
test("EPUB spine order, safe text extraction, drag and drop, chapter splitting and offline reload", async () => {
  const p = await page()
  const epub = zipSync(
    Object.fromEntries(
      Object.entries({
        "META-INF/container.xml":
          '<container><rootfiles><rootfile full-path="OPS/package.opf"/></rootfiles></container>',
        "OPS/package.opf":
          '<package xmlns="http://www.idpf.org/2007/opf" xmlns:dc="http://purl.org/dc/elements/1.1/"><metadata><dc:title>Fixture Book</dc:title></metadata><manifest><item id="b" href="b.xhtml"/><item id="a" href="a.xhtml"/></manifest><spine><itemref idref="a"/><itemref idref="b"/></spine></package>',
        "OPS/a.xhtml":
          '<html xmlns="http://www.w3.org/1999/xhtml"><body><h1>Opening</h1><p>First paragraph</p><script>throw Error("inert")</script></body></html>',
        "OPS/b.xhtml": "<html><body><h2>Ending</h2><p>Second paragraph</p></body></html>",
      }).map(([key, value]) => [key, strToU8(value)]),
    ),
  )
  const dt = await p.evaluateHandle(
    (bytes) => {
      const dt = new DataTransfer()

      dt.items.add(new File(["第一章 开始\n山水\n第二章 结尾\n天地"], "chapter.txt"))
      dt.items.add(new File(["# Title\n**Markdown**\n## End\nText"], "notes.md"))
      dt.items.add(new File([new Uint8Array(bytes)], "fixture.epub"))
      return dt
    },
    [...epub],
  )
  await p.locator(".workspace").dispatchEvent("drop", { dataTransfer: dt })
  await p.locator(".tile").nth(6).waitFor()
  await p.evaluate(async () => {
    await navigator.serviceWorker.ready
  })
  await p.context().setOffline(true)
  await p.reload()
  await button(p, "书架").click()
  for (const [title, first, last] of [
    ["Fixture Book", "First paragraph", "Second paragraph"],
    ["chapter", "山水", "天地"],
    ["notes", "Markdown", "Text"],
  ]) {
    await p.locator(".tile").filter({ hasText: title }).click()
    await button(p, "开始阅读").click()
    assert.equal(await p.locator(".folio p").first().innerText(), first)
    await p.keyboard.press("ArrowRight")
    await p.locator(".folio p").filter({ hasText: last }).waitFor()
    await p.keyboard.press("Escape")
  }
  await p.close()
})
test("server mode reads books, annotations, remote search, OPDS and opt-in AI endpoints", async (t) => {
  const calls = []
  let written
  const api = createServer(async (req, res) => {
    res.setHeader("Access-Control-Allow-Origin", origin)
    res.setHeader("Access-Control-Allow-Headers", "Content-Type")
    if (req.method === "OPTIONS") {
      res.writeHead(204).end()
      return
    }
    const path = req.url.slice("/api/v1/".length)
    calls.push(path)
    let body = ""
    for await (const data of req) body += data
    if (path === "annotations" && body) written = JSON.parse(body)
    const routes = {
      plugins: [],
      books: [{ id: "book-id", title: "Server Book", authors: ["test"] }],
      "books/book-id/chapters": [
        { title: "First", blocks: [{ text: "𠮷" }, {}, { text: "First selection." }] },
        { title: "Second", blocks: [{ text: "Not read yet." }] },
      ],
      annotations:
        req.method === "POST"
          ? { id: "fixture" }
          : [
              {
                id: "annotation",
                book_id: "book-id",
                selected_text: "First",
                style_color: "rose",
                style_mode: "underline",
                locator: { chapter_index: 0 },
              },
            ],
      "search?q=server": [{ book_id: "book-id", snippet: "Server match" }],
    }
    res.setHeader("Content-Type", "application/json")
    if (path.startsWith("ai/")) {
      const request = JSON.parse(body)
      res.end(
        JSON.stringify({
          text:
            request.book_id === "book-id" && request.chapter_index === 0 && !body.includes("Not read yet")
              ? "Verified " + path
              : "Unexpected progress",
        }),
      )
    } else res.end(JSON.stringify(routes[path]))
  })
  t.after(() => api.close())
  await new Promise((resolve) => api.listen(0, "127.0.0.1", resolve))
  const url = "http://127.0.0.1:" + api.address().port
  const p = await page()
  await p.getByTitle("打开工作台").click()
  await button(p, "同步与 OPDS").click()
  await p.locator("input[type=url]").fill(url)
  await button(p, "连接服务器").click()
  await p.getByText("已连接 · 已缓存远程书籍").waitFor()
  await assertCatalogLinks(p, url)
  await p.getByTitle("关闭").click()
  await p.keyboard.press("Control+k")
  await p.locator(".commands input").fill("server")
  await p.getByText("Server match").click()
  await selection(p, "selection")
  await button(p, "释义").click()
  await p.getByText("Verified ai/gloss").waitFor()
  await p.getByTitle("关闭").click()
  await p.mouse.click(720, 450)
  await p.getByTitle("目录").click()
  await button(p, "前情提要").click()
  await p.getByText("Verified ai/recap").waitFor()
  await p.getByTitle("关闭").click()
  await selection(p, "selection")
  await button(p, "问 AI").click()
  await p.locator("textarea").fill("fixture")
  await button(p, "提问").click()
  await p.getByText("Verified ai/ask").waitFor()
  await p.getByTitle("关闭").click()
  await selection(p, "selection")
  await button(p, "划线").click()
  await p.locator('mark[data-stroke="underline"][data-color="coral"]').waitFor()
  await button(p, "波浪线 · 暮紫").click()
  await p.locator("mark").nth(1).waitFor()
  assert.equal(written.style_mode, "wave")
  assert.equal(written.style_color, "plum")
  assert.equal(calls.filter((path) => path === "annotations").length, 2)
  assert.equal(written.locator.char_offset, 9)
  assert.equal(written.end_locator.char_offset, 18)
  await p.close()
})
test("five paper surfaces, dual page, scroll, vertical, and a narrow screen", async () => {
  const p = await page()
  await readSample(p)
  await p.mouse.click(720, 450)
  await p.getByTitle("排版设置").click()
  for (const [name, background] of [
    ["象牙纸", "245, 241, 232"],
    ["松烟绿", "227, 240, 227"],
    ["静谧灰", "37, 38, 41"],
    ["深邃黑", "0, 0, 0"],
    ["晴空纸", "253, 253, 251"],
  ]) {
    await p.getByTitle(name).click()
    await p.waitForFunction(
      (bg) => getComputedStyle(document.querySelector(".book-sheet")).backgroundColor === "rgb(" + bg + ")",
      background,
    )
  }
  await button(p, "双页").click()
  assert.equal(await p.locator(".folio article").evaluate((el) => getComputedStyle(el).columnCount), "2")
  await button(p, "滚动").click()
  assert.ok(await p.locator(".folio").evaluate((el) => el.scrollHeight > el.clientHeight))
  await button(p, "竖排").click()
  assert.equal(
    await p.locator(".folio article").evaluate((el) => getComputedStyle(el).writingMode),
    "vertical-rl",
  )
  await p.setViewportSize({ width: 390, height: 844 })
  await p.getByTitle("关闭").click()
  await p.keyboard.press("ArrowRight")
  await p.waitForFunction(() => document.querySelector(".folio-number").innerText.startsWith("2"))
  await p.close()
})
test("checksum compares a local file without uploading it", async () => {
  const p = await page("/#download")
  await p.waitForSelector("astro-island:not([ssr]) .btn")
  await button(p, "SHA-256 文件校验").click()
  const input = p.locator(".checksum input[type=text]")
  await input.fill("0".repeat(64))
  await p
    .locator(".checksum input[type=file]")
    .setInputFiles({ name: "test.txt", mimeType: "text/plain", buffer: Buffer.from("abc") })
  await p.getByText("摘要不匹配").waitFor()
  const hash = await p.locator("output code").innerText()
  assert.equal(hash.length, 64)
  await input.fill(hash)
  await p.getByText("校验通过").waitFor()
  await p.close()
})
test("listening follows sentence events, changes speed and cleans up on exit", async () => {
  const p = await page()
  // Headless machines may have no installed voices. Keep native utterances and simulate playback events.
  await p.evaluate(() => {
    const synth = window.speechSynthesis
    synth.speak = (utterance) => {
      window.voice = utterance
    }
    synth.pause = () => {
      window.stopped = true
    }
    synth.cancel = () => {
      window.voice = null
    }
  })
  await readSample(p)
  await p.mouse.click(720, 450)
  await p.getByTitle("听书").click()
  await p.getByTitle("播放").click()
  assert.match(await p.locator(".spoken").first().innerText(), /壬戌之秋/)
  await p.evaluate(() => window.voice.onend())
  await p.locator(".spoken").filter({ hasText: "清风徐来" }).waitFor()
  await p.getByTitle("调整语速").click()
  assert.equal(await p.evaluate(() => window.voice.rate), 1.25)
  await p.getByTitle("暂停").click()
  assert.ok(await p.evaluate(() => window.stopped))
  await p.getByTitle("停止朗读").click()
  await p.waitForFunction(() => !window.voice)
  await p.close()
})
test("choosing the current chapter returns to its opening page", async () => {
  const p = await page()
  await readSample(p)
  await p.keyboard.press("ArrowRight")
  await p.waitForFunction(() => document.querySelector(".folio-number").innerText.startsWith("2"))
  await p.mouse.click(720, 450)
  await p.getByTitle("目录").click()
  await p.locator('.sheet button[aria-current="true"]').click()
  await p.waitForFunction(() => document.querySelector(".folio-number").innerText.startsWith("1"))
  await p.close()
})
test("user-selected model receives no later pages and no book before an explicit request", async () => {
  const p = await page()
  const requests = []
  await p.route("https://ai.example/**", async (route) => {
    requests.push(route.request().postDataJSON())
    await route.fulfill({ json: { message: { content: "Local reply" } } })
  })
  await p.getByTitle("打开工作台").click()
  await button(p, "AI 模型").click()
  await p.locator("input[type=url]").fill("https://ai.example")
  await button(p, "本次会话启用").click()
  await p.getByTitle("关闭").click()
  await readSample(p)
  await selection(p, "清风徐来")
  await button(p, "问 AI").click()
  assert.equal(requests.length, 0)
  await p.locator("textarea").fill("清风")
  await button(p, "提问").click()
  await p.getByText("Local reply").waitFor()
  assert.equal(requests.length, 1)
  const payload = JSON.parse(requests[0].messages.at(-1).content)
  assert.equal(payload.selection, "清风徐来")
  assert.ok(payload.passages.some((s) => s.includes("水波不兴")))
  assert.ok(!JSON.stringify(payload).includes("东方之既白"))
  assert.ok(!JSON.stringify(payload).includes("黄泥之坂"))
  await p.close()
})

async function assertCatalogLinks(p, base) {
  const links = p.locator('a[href$="/opds"], a[href$="/opds/v2"]')
  assert.deepEqual(
    await links.evaluateAll((nodes) => nodes.map((node) => [node.textContent.trim(), node.href])),
    [base + "/opds", base + "/opds/v2"].map((url) => [url, url]),
  )
}

test("OPDS catalogs use the same canonical links in both docs and the editable Studio preview", async () => {
  const p = await page("/docs")
  const url = "http://127.0.0.1:8787"
  await assertCatalogLinks(p, url)
  await p.goto(origin + "/en/docs")
  await assertCatalogLinks(p, url)
  await p.goto(origin + "/app")
  await p.getByTitle("打开工作台").click()
  await button(p, "同步与 OPDS").click()
  await assertCatalogLinks(p, url)
  await p.locator("input[type=url]").fill("https://reader.example/library/")
  await assertCatalogLinks(p, "https://reader.example/library")
  // Avoid touching the system clipboard in browser tests.
  await p.evaluate(() => {
    Object.defineProperty(navigator, "clipboard", {
      value: { writeText: async (text) => (window.copied = text) },
    })
  })
  for (const [version, suffix] of [
    ["1.2", "/opds"],
    ["2.0", "/opds/v2"],
  ]) {
    await button(p, "复制 OPDS " + version + " 地址").click()
    assert.equal(await p.evaluate(() => window.copied), "https://reader.example/library" + suffix)
  }
  await p.close()
})

test("HUD fades only the running header and preserves the chapter layout", async () => {
  const p = await page("/app", 390)
  await readSample(p)
  const title = p.locator(".folio h1")
  await title.waitFor()
  const top = await title.evaluate((el) => el.offsetTop)
  for (const opacity of ["0", "1"]) {
    await p.mouse.click(195, 450)
    await p.waitForFunction(
      (value) => getComputedStyle(document.querySelector(".folio header div")).opacity === value,
      opacity,
    )
    assert.equal(await title.evaluate((el) => el.offsetTop), top)
    assert.equal(await title.evaluate((el) => getComputedStyle(el).opacity), "1")
    if (opacity === "0")
      assert.equal(
        await p.locator(".folio header div").evaluate((el) => getComputedStyle(el).pointerEvents),
        "none",
      )
  }
  await p.close()
})

test("the Thoughts summary counts only visible notes and distinguishes removable samples", async () => {
  const p = await page()
  await readSample(p)
  await selection(p, "清风徐来")
  await button(p, "划线").click()
  await button(p, "马克笔底色 · 琥珀").click()
  await p.locator("mark").waitFor()
  await p.keyboard.press("Escape")
  await button(p, "思绪").click()
  async function check(mine, samples) {
    assert.equal(await p.locator(".entry").count(), mine + samples)
    const summary = await p.locator(".rhythm .row").innerText()
    assert.match(summary, new RegExp("我的摘录\\s*" + mine + " 条"))
    if (samples) assert.match(summary, new RegExp("示例\\s*" + samples + " 条"))
    else assert.ok(!summary.includes("示例"))
  }
  await check(1, 3)
  await p.getByTitle("琥珀").click()
  await check(1, 1)
  await p.getByTitle("琥珀").click()
  await p.getByLabel("书籍筛选").selectOption("pride")
  await check(0, 1)
  await p.getByLabel("书籍筛选").selectOption("")
  for (const count of [2, 1, 0]) {
    await p.locator(".entry").filter({ hasText: "示例" }).first().getByTitle("移除").click()
    await check(1, count)
  }
  await p.close()
})

test("Sage Mist uses the same palette on both landing pages, in the command cycle and after reload", async () => {
  const p = await page("/", 320)
  async function sage(root) {
    const el = p.locator(root + '[data-surface="sage_mist"]')
    await el.waitFor()
    await el.evaluate((el) => Promise.all(el.getAnimations().map((animation) => animation.finished)))
    assert.equal(await el.evaluate((el) => getComputedStyle(el).color), "rgb(30, 42, 32)")
    const colors = await el.evaluate((el) => [
      getComputedStyle(el).backgroundColor,
      getComputedStyle(el.querySelector(".page-meta, header div")).color,
    ])
    assert.deepEqual(colors, ["rgb(227, 240, 227)", "rgb(74, 94, 78)"])
  }
  for (const [path, name] of [
    ["/", "松烟绿"],
    ["/en", "Sage Mist"],
  ]) {
    await p.goto(origin + path)
    await p.waitForSelector(".showcase")
    assert.equal(await p.locator(".showcase .papers button").count(), 5)
    await p.getByTitle(name).click()
    await sage(".showcase")
    assert.ok(await p.locator(".preview-tools").evaluate((el) => el.scrollWidth <= el.clientWidth))
  }
  await p.goto(origin + "/app")
  await readSample(p)
  for (let i = 0; i < 2; i++) {
    await p.keyboard.press("Control+k")
    await p.locator(".commands button").filter({ hasText: "切换纸面" }).click()
  }
  await sage(".reader")
  await p.reload()
  await readSample(p)
  await sage(".reader")
  await p.close()
})

test("all fifteen pen choices render, survive edits and persist in the exported notebook", async () => {
  const p = await page()
  await readSample(p)
  const phrases = [
    "壬戌之秋",
    "七月既望",
    "苏子",
    "泛舟",
    "清风徐来",
    "水波不兴",
    "举酒属客",
    "诵明月之诗",
    "歌窈窕之章",
    "少焉",
    "东山之上",
    "徘徊",
    "白露横江",
    "水光接天",
    "一苇",
  ]
  let count = 0
  for (const [mode, stroke] of Object.entries({
    multiply: "马克笔底色",
    underline: "实线下划线",
    wave: "波浪线",
  })) {
    for (const [color, ink] of Object.entries({
      amber: "琥珀",
      coral: "珊瑚",
      sage: "松绿",
      sky: "雾蓝",
      plum: "暮紫",
    })) {
      const text = phrases[count++]
      await selection(p, text)
      await button(p, "划线").click()
      assert.equal(await p.locator(".pill .stroke-row button").count(), 15)
      await button(p, stroke + " · " + ink).click()
      const mark = p.locator('mark[data-stroke="' + mode + '"][data-color="' + color + '"]')
      assert.equal(await mark.innerText(), text)
      const [blend, image] = await mark.evaluate((el) => [
        getComputedStyle(el).mixBlendMode,
        getComputedStyle(el).backgroundImage,
      ])
      if (mode === "multiply") assert.equal(blend, "multiply")
      else assert.ok(image.includes(mode === "wave" ? "image/svg+xml" : "linear-gradient"))
    }
  }
  await p.reload()
  await readSample(p)
  assert.equal(await p.locator("mark").count(), 15)
  await p.mouse.click(720, 450)
  await p.getByTitle("排版设置").click()
  await button(p, "竖排").click()
  await p.getByTitle("深邃黑").click()
  assert.equal(
    await p
      .locator('mark[data-stroke="wave"]')
      .first()
      .evaluate((el) => getComputedStyle(el).backgroundRepeat),
    "repeat-y",
  )
  assert.notEqual(
    await p
      .locator('mark[data-stroke="multiply"]')
      .first()
      .evaluate((el) => getComputedStyle(el).backgroundColor),
    "rgba(0, 0, 0, 0)",
  )
  await button(p, "单页").click()
  await p.getByTitle("关闭").click()
  await p.locator("mark").first().click()
  await button(p, "波浪线 · 暮紫").click()
  await p.locator("textarea").fill("fixture")
  await button(p, "保存").click()
  assert.equal(await p.locator('mark[data-stroke="wave"][data-color="plum"]').count(), 2)
  await p.keyboard.press("Escape")
  await button(p, "思绪").click()
  await p.getByTitle("暮紫").click()
  assert.equal(await p.locator(".entry").count(), 4)
  const [file] = await Promise.all([p.waitForEvent("download"), button(p, "JSON").click()])
  const notes = JSON.parse(await readFile(await file.path(), "utf8"))
  assert.equal(notes[0].mode, "wave")
  assert.equal(notes[0].body, "fixture")
  await p.close()
})

test("calendar and classic cards export the displayed SVG in all three papers", async () => {
  const p = await page("/app", 390)
  await button(p, "思绪").click()
  await p.getByTitle("生成书摘卡片").first().click()
  const preview = p.locator(".card-preview")
  const now = await p.evaluate(() => new Date().toLocaleString("en-US", { month: "long" }).toUpperCase())
  for (const [name, bg, ink] of [
    ["晴空纸", "#FDFDFB", "#1A1A1A"],
    ["松烟绿", "#E3F0E3", "#1E2A20"],
    ["深邃黑", "#000000", "#C4C4C8"],
  ]) {
    await p.getByTitle(name).click()
    await preview.evaluate((im) => im.decode())
    const src = decodeURIComponent((await preview.getAttribute("src")).split(",")[1])
    for (const sample of [bg, ink, now, ">/</text>", "凡物皆有可观", "苏轼", "东坡文选"])
      assert.ok(src.includes(sample), sample)
    const [file] = await Promise.all([p.waitForEvent("download"), button(p, "下载 SVG").click()])
    assert.equal(await readFile(await file.path(), "utf8"), src)
  }
  await button(p, "经典").click()
  const classic = decodeURIComponent(await preview.getAttribute("src"))
  assert.ok(classic.includes("“") && !classic.includes(now))
  assert.ok(await p.locator(".sheet").evaluate((el) => el.scrollWidth <= el.clientWidth))
  await p.close()
})

test("a late selectionchange for the same drag keeps the stroke picker open", async () => {
  const p = await page()
  await readSample(p)
  await selection(p, "清风徐来")
  await button(p, "划线").click()
  await p.locator(".pill .stroke-picker").waitFor()
  await p.evaluate(() => document.dispatchEvent(new Event("selectionchange")))
  // Wait past the reader's selection debounce.
  await p.waitForTimeout(160)
  assert.equal(await p.locator(".pill .stroke-row button").count(), 15)
  await p.keyboard.press("Escape")
  await p.locator(".stroke-picker").waitFor({ state: "detached" })
  assert.ok(await p.locator(".pill").isVisible())
  await p.keyboard.press("Escape")
  await p.locator(".pill").waitFor({ state: "detached" })
  assert.ok(await p.locator(".reader").isVisible())
  await p.close()
})

test("desktop shelf, title spread, seven rail tools and persistent in-book bookmarks", async () => {
  const p = await page()
  await p.locator(".shelf-grid").waitFor()
  assert.equal(await p.locator(".shelf-grid .tile").count(), 4)
  assert.equal(
    await p
      .locator(".shelf-grid")
      .evaluate((el) => getComputedStyle(el).gridTemplateColumns.split(" ").length),
    4,
  )
  await p.locator(".shelf-omni").click()
  await p.locator(".commands input").fill("walden")
  await p.getByText("Henry David Thoreau", { exact: true }).last().waitFor()
  await p.keyboard.press("Escape")
  await p.getByRole("tab", { name: "文学经典" }).click()
  await p.getByTitle("阅读 东坡文选").click()
  await p.locator(".title-spread .title-art").waitFor()
  assert.match(await p.locator(".title-spread section").innerText(), /赤壁/)
  assert.equal(await p.locator(".book-rail button").count(), 7)
  await button(p, "开始阅读").click()
  await p.locator(".folio.dual").waitFor()
  assert.equal(await p.locator(".folio article").evaluate((el) => getComputedStyle(el).columnCount), "2")
  await button(p, "下一页").click()
  await p.waitForFunction(() => document.querySelector(".folio-number").innerText.startsWith("2"))
  await p.getByTitle("目录").click()
  const index = p.locator(".book-index")
  assert.equal((await index.boundingBox()).width, 440)
  await button(p, "+ 书签").click()
  await button(p, "已加书签").waitFor()
  await p.getByLabel("书内搜索").fill("孤鹤")
  await index.locator(".index-list button").filter({ hasText: "孤鹤" }).first().click()
  assert.equal(await p.locator(".chapter-label").innerText(), "后赤壁赋")
  await p.reload()
  await p.getByRole("tab", { name: "正在读" }).click()
  await p.getByTitle("阅读 东坡文选").click()
  await p.locator(".folio").waitFor()
  assert.equal(await p.locator(".chapter-label").innerText(), "后赤壁赋")
  await p.getByTitle("目录").click()
  await index.getByRole("button", { name: "书签", exact: true }).click()
  await index.locator(".index-chapter button").first().click()
  await p.waitForFunction(() => document.querySelector(".folio-number").innerText.startsWith("2"))
  await button(p, "上一页").click()
  await p.waitForFunction(() => document.querySelector(".folio-number").innerText.startsWith("1"))
  await p.getByTitle("笔记").click()
  await index.getByText("选中文字", { exact: false }).waitFor()
  await p.keyboard.press("Escape")
  await p.getByTitle("AI 问书").click()
  await p.getByRole("dialog", { name: "问书" }).waitFor()
  await p.keyboard.press("Escape")
  await p.getByTitle("纸面/深浅色").click()
  assert.equal(await p.locator(".paper-menu .papers button").count(), 5)
  await p.getByTitle("松烟绿").click()
  await p.locator('.reader[data-surface="sage_mist"]').waitFor()
  for (const mode of ["scroll", "vertical", "dual"]) {
    await p.getByTitle("单/双栏/竖排").click()
    await p.locator(".folio." + mode).waitFor()
  }
  await p.getByTitle("打开工作台").click()
  await button(p, "同步与 OPDS").click()
  await assertCatalogLinks(p, "http://127.0.0.1:8787")
  await p.keyboard.press("Escape")
  await button(p, "书架").click()
  await p.locator(".shelf-filter input").fill("Walden")
  assert.equal(await p.locator(".tile").count(), 1)
  await p.close()
})
test("desktop breakpoint keeps navigation outside the sheet and mobile full-bleed", async () => {
  const p = await page()
  await readSample(p)
  for (const width of [1440, 1024, 1023, 767, 390, 1280]) {
    await p.setViewportSize({ width, height: 800 })
    const desktop = width >= 1024
    await p.locator(desktop ? ".book-sheet" : ".mobile-sheet").waitFor({ state: "attached" })
    if (desktop) {
      const book = await p.locator(".book-sheet").boundingBox()
      const rail = await p.locator(".book-rail button").first().boundingBox()
      assert.ok(rail.x >= book.x + book.width && rail.x + rail.width <= width)
      assert.equal(rail.width, 44)
      assert.equal(rail.height, 44)
      await p
        .locator(".desk-reader")
        .evaluate((el) => Promise.all(el.getAnimations().map((a) => a.finished)))
      assert.equal(
        await p.locator(".desk-reader").evaluate((el) => getComputedStyle(el).backgroundColor),
        "rgb(244, 245, 247)",
      )
    } else {
      assert.equal(await p.locator(".book-rail").count(), 0)
      assert.equal(await p.locator(".hud").getAttribute("aria-hidden"), "true")
      assert.equal((await p.locator(".reader").boundingBox()).width, width)
    }
  }
  await p.close()
})
test("desktop preview rail changes layout and opens the correct book in the reader", async () => {
  const p = await page("/en")
  await p.getByTitle("Page layout").click()
  await p.locator(".mini-single").waitFor()
  await p.getByTitle("Contents").click()
  await p.locator(".mini-index button").nth(1).click()
  await p.locator(".mini-body").getByText("My dear Mr. Bennet", { exact: false }).waitFor()
  await p.getByTitle("Notes").click()
  await p.locator(".book-index").waitFor()
  assert.equal(await p.locator(".reader-title span").innerText(), "Pride and Prejudice")
  await p.close()
})
