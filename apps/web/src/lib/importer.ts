import { unzipSync, strFromU8 } from "fflate"
import type { Book, Chapter } from "./model"

const titles =
  /^(?:第[〇零一二三四五六七八九十百千万两壹贰叁肆伍陆柒捌玖拾\d０-９]+[章回节卷篇部集]|卷[一二三四五六七八九十\d]+|序章|序言|楔子|后记|尾声|番外|chapter\s+[\divxlcm]+\b)/i

export function splitText(text: string, markdown: boolean, clean: boolean): Chapter[] {
  const chapters: Chapter[] = []
  let title = "正文",
    body: string[] = []
  const push = () => {
    if (body.length) chapters.push({ title, text: body.join("\n") })
    body = []
  }
  for (let line of text.split(/\r\n?|\n/)) {
    line = line.trim()
    if (!line) continue
    if (clean && line === title) continue
    const heading = markdown && line.match(/^#{1,6}\s+(.+)/)
    if (heading || (line.length < 72 && titles.test(line))) {
      push()
      title = heading ? heading[1] : line
    } else {
      if (markdown)
        line = line
          .replace(/^>\s?/, "")
          .replace(/!?\[([^\]]*)\]\([^)]+\)/g, "$1")
          .replace(/(\*\*|__|`)(.+?)\1/g, "$2")
      body.push(line)
    }
  }
  push()
  return chapters
}
function xml(text: string) {
  // Parsing as XML keeps embedded resources inert, including remote images.
  const doc = new DOMParser().parseFromString(text, "application/xml")
  if (doc.querySelector("parsererror")) throw Error("EPUB 文档结构无效")
  return doc
}
function resolveFile(base: string, relative: string) {
  const url = new URL(relative, new URL(base, "https://book.example/"))
  if (url.origin !== "https://book.example") throw Error("无效的书内路径")
  return decodeURIComponent(url.pathname.slice(1))
}
function epub(data: Uint8Array, clean: boolean) {
  let total = 0
  const entries = unzipSync(data, {
    filter: (f) => {
      total += f.originalSize
      if (total > 128 * 1024 * 1024) throw Error("解压后超过 128 MB")
      return !/\.(mp[34]|woff2?|ttf|otf)$/i.test(f.name)
    },
  })
  const read = (name: string) => {
    if (!entries[name]) throw Error("EPUB 缺少必要文件")
    return strFromU8(entries[name])
  }
  const opf = xml(read("META-INF/container.xml")).querySelector("rootfile")?.getAttribute("full-path")
  if (!opf) throw Error("无法定位 EPUB 书目")
  const doc = xml(read(opf)),
    items = new Map<string, string>(),
    chapters: Chapter[] = []
  const coverId = doc.querySelector('meta[name="cover"]')?.getAttribute("content")
  let cover: string | undefined
  for (const item of doc.querySelectorAll("manifest item")) {
    const id = item.getAttribute("id")!,
      path = resolveFile(opf, item.getAttribute("href")!)
    items.set(id, path)
    if (id === coverId || item.getAttribute("properties")?.includes("cover-image")) {
      const mime = item.getAttribute("media-type")!
      if (entries[path]?.length < 4000000 && /^image\/(jpeg|png|webp)$/.test(mime))
        cover = "data:" + mime + ";base64," + btoa(strFromU8(entries[path], true))
    }
  }
  for (const ref of doc.querySelectorAll("spine itemref")) {
    const path = items.get(ref.getAttribute("idref")!)
    if (!path || ref.getAttribute("linear") === "no") continue
    const part = xml(read(path).replaceAll("&nbsp;", "&#160;"))
    part.querySelectorAll("script,style,nav,svg,head link").forEach((el) => el.remove())
    const heading = part.querySelector("body :is(h1,h2,h3)")
    const title =
      (heading || part.querySelector("title"))?.textContent?.trim() || "第 " + (chapters.length + 1) + " 节"
    heading?.remove()
    part.querySelectorAll("br,p,div,li,h1,h2,h3,h4,section,blockquote,tr").forEach((el) => el.after("\n"))
    const text = part
      .querySelector("body")
      ?.textContent?.split("\n")
      .map((s) => s.trim())
      .filter((s) => s && (!clean || s !== title))
      .join("\n")
    if (text) chapters.push({ title, text })
  }
  const meta = (key: string) => doc.getElementsByTagNameNS("*", key)[0]?.textContent?.trim()
  return {
    title: meta("title"),
    author: meta("creator"),
    description: meta("description")?.replace(/<[^>]+>/g, ""),
    cover,
    chapters,
  }
}
export async function importBook(file: File, clean: boolean): Promise<Book> {
  const format = file.name.split(".").pop()!.toUpperCase()
  if (!["EPUB", "MD", "TXT"].includes(format)) throw Error("支持 EPUB、TXT、MD")
  if (file.size > 64 * 1024 * 1024) throw Error("单个文件上限为 64 MB")
  const data = new Uint8Array(await file.arrayBuffer())
  const parseText = () => {
    try {
      return new TextDecoder("utf-8", { fatal: true }).decode(data)
    } catch {
      return new TextDecoder(data[0] === 255 && data[1] === 254 ? "utf-16le" : "gb18030").decode(data)
    }
  }
  const parsed: Partial<Book> & { chapters: Chapter[] } =
    format === "EPUB" ? epub(data, clean) : { chapters: splitText(parseText(), format === "MD", clean) }
  if (!parsed.chapters.length) throw Error("未找到可阅读正文")
  const title = parsed.title || file.name.replace(/\.[^.]+$/, "")
  return {
    id: "local:" + crypto.randomUUID(),
    title,
    author: parsed.author || "佚名",
    formats: [format],
    source: "本地导入",
    chapters: parsed.chapters,
    cover: parsed.cover,
    description: parsed.description,
    tint: ["#354157", "#5d7057", "#885747", "#765673"][title.length % 4],
  }
}
