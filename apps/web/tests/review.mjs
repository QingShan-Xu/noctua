import { chromium } from "playwright"
import { strict as assert } from "node:assert"
import { mkdir, realpath, readFile } from "node:fs/promises"
import { resolve, relative } from "node:path"

const [origin, out, ...screens] = process.argv.slice(2)
assert(origin && out, "Pass a preview origin and an external review directory")
await mkdir(out, { recursive: true })
assert(
  relative(await realpath("../.."), await realpath(out)).startsWith(".."),
  "Use a directory outside the repository",
)
const browser = await chromium.launch({ channel: process.env.CHROME_CHANNEL || "chrome" })
const errors = []
async function visit(path, mobile = false) {
  const viewport = mobile ? { width: 390, height: 844 } : { width: 1440, height: 900 }
  const page = await browser.newPage({
    viewport,
    deviceScaleFactor: 2,
    colorScheme: "light",
    hasTouch: mobile,
    isMobile: mobile,
  })
  page.on("console", (m) => {
    if (m.type() === "error") errors.push(m.text())
  })
  page.on("pageerror", (e) => errors.push(e.message))
  page.on("response", (r) => {
    if (r.status() >= 400) errors.push(r.status() + " " + r.url())
  })
  page.setDefaultTimeout(8000)
  await page.goto(origin + path)
  await page.waitForSelector("astro-island:not([ssr])")
  await page.evaluate(() => document.fonts.ready)
  return page
}
async function snap(p, file) {
  const path = resolve(out, file + ".png")
  await p.mouse.move(12, 200)
  await p.waitForTimeout(650)
  if (screens.length && !screens.includes(file.slice(0, 2))) return
  await p.screenshot({ path, scale: "device" })
  const bytes = await readFile(path)
  const { width, height } = p.viewportSize()
  assert.equal(bytes.readUInt32BE(16), width * 2)
  assert.equal(bytes.readUInt32BE(20), height * 2)
  console.log(file, width * 2, height * 2)
}
try {
  const landing = await visit("/")
  await landing.getByTitle("松烟绿").click()
  await snap(landing, "01-landing-hero-light")
  await landing.getByTitle("切换明暗").click()
  await snap(landing, "02-landing-hero-dark")
  await landing.getByTitle("切换明暗").click()
  await landing.evaluate(() => {
    const heading = document.querySelector("#features h2")
    window.scrollBy({ top: heading.getBoundingClientRect().top - 45, behavior: "instant" })
  })
  await snap(landing, "03-landing-pillars")
  const app = await visit("/app")
  const nav = (name) => app.getByRole("button", { name, exact: true }).click()
  await snap(app, "04-app-reading-now")
  await app.getByTitle("阅读 东坡文选").click()
  const paper = async (name) => {
    await app.getByTitle("纸面/深浅色").click()
    await app.getByTitle(name).click()
  }
  await paper("静谧灰")
  await snap(app, "05-app-library")
  await nav("开始阅读")
  await paper("晴空白")
  await snap(app, "06-app-reader-pure-paper")
  await paper("静谧灰")
  await snap(app, "07-app-reader-true-night-hud")
  await paper("晴空白")
  await app.getByTitle("目录").click()
  await snap(app, "08-app-reader-selection-pill")
  await app.keyboard.press("Escape")
  await app.evaluate(() => {
    const el = document.querySelectorAll(".folio p span")[1].firstChild
    getSelection().setBaseAndExtent(el, 0, el, 19)
  })
  await nav("想法")
  await app.locator("textarea").fill("读到这里，视线从江面移向了夜空。")
  await nav("保存")
  await app.keyboard.press("Escape")
  await app.keyboard.press("Meta+k")
  await app.locator(".commands").waitFor()
  await snap(app, "09-app-cmdk")
  await app.keyboard.press("Escape")
  await nav("思绪")
  await snap(app, "10-app-thoughts")
  await nav("首页")
  await app.getByTitle("打开工作台").click()
  await nav("同步与 OPDS")
  await snap(app, "11-app-studio")
  const mobile = await visit("/app", true)
  await mobile.locator(".main-cover").tap()
  await snap(mobile, "12-mobile-reader")
  assert.deepEqual(errors, [])
  console.log("No console errors, runtime errors or HTTP errors.")
} finally {
  await browser.close()
}
