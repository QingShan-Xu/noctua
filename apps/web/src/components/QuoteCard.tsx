import { useState } from "react"
import { Download } from "lucide-react"
import { download, type Note, type Book } from "../lib/model"
import { cardPapers, inks, surface } from "../lib/optics"
import { PaperPicker } from "./Optics"

const serif = "Baskerville, Georgia, Songti SC, STSong, serif"
const sans = "Helvetica Neue, Arial, PingFang SC, sans-serif"
const escape = (s: string) => s.replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll(">", "&gt;")

// Use the preview font's actual advances. Keep words intact and avoid stranded punctuation.
function wrap(text: string, ctx: CanvasRenderingContext2D, font: string) {
  ctx.font = font
  const lines: string[] = []
  for (const paragraph of text.split("\n")) {
    let line = ""
    const push = () => {
      lines.push(line.trimEnd())
      line = ""
    }
    for (const token of paragraph.match(/[a-zA-Z0-9’']+|./gu) ?? []) {
      const parts = ctx.measureText(token).width > 600 ? Array.from(token) : [token]
      for (const part of parts) {
        if (line && ctx.measureText(line + part).width > 600 && !/^[，。！？：；、」”）》,.!?]/u.test(part))
          push()
        if (line || part.trim()) line += part
      }
    }
    push()
  }
  return lines
}
function quoteSVG(note: Note, book: Book, paper: number, calendar: boolean, date: Date) {
  const { bg, ink, sub } = surface(paper)
  const ctx = document.createElement("canvas").getContext("2d")!
  const lines = wrap(note.text, ctx, "40px " + serif)
  const title = wrap(book.title, ctx, "500 27px " + sans)
  const author = wrap(book.author, ctx, "24px " + sans)
  const month = date.toLocaleString("en-US", { month: "long" }).toUpperCase()
  const day = String(date.getDate()).padStart(2, "0")
  const start = calendar ? 390 : 242
  const byline = Math.max(calendar ? 680 : 495, start + lines.length * 70 + 65)
  const authorTop = byline + title.length * 40 + 9
  const height = authorTop + author.length * 36 + 170
  const heading = calendar
    ? `
    <g font-family="${sans}" fill="${ink}">
      <text x="86" y="225" font-weight="600" font-size="180" letter-spacing="-10">${day}</text>
      <text x="312" y="218" font-weight="800" font-size="124">/</text>
      <text x="395" y="166" font-size="31" font-weight="600" letter-spacing="3">${month}</text>
      <text x="395" y="215" font-size="30" fill="${sub}" letter-spacing="4">${date.getFullYear()}</text>
    </g>`
    : `<text font-family="${serif}" font-size="146" x="95" y="174" fill="${inks[note.color].hex}">“</text>`
  const block = (rows: string[], y: number, leading: number) =>
    rows.map((s, i) => `<text x="100" y="${y + i * leading}">${escape(s)}</text>`).join("")
  return `<svg xmlns="http://www.w3.org/2000/svg" width="800" height="${height}" viewBox="0 0 800 ${height}">
    <rect width="800" height="100%" fill="${bg}"/>
    ${heading}
    <g font-family="${serif}" fill="${ink}" font-size="40">${block(lines, start, 70)}</g>
    <g font-family="${sans}">
      <g font-size="27" font-weight="500" fill="${ink}">${block(title, byline, 40)}</g>
      <g font-size="24" fill="${sub}">${block(author, authorTop, 36)}</g>
      <path d="M100 ${height - 119}h600" stroke="${ink}" opacity=".15"/>
      <text x="100" y="${height - 61}" fill="${ink}" font-size="24" font-weight="600" letter-spacing="-.7">Noctua</text>
    </g>
  </svg>`
}

export function QuoteCard({ note, book }: { note: Note; book: Book }) {
  const [paper, setPaper] = useState(cardPapers[0].id)
  const [calendar, setCalendar] = useState(true)
  const [date] = useState(() => new Date())
  const svg = quoteSVG(note, book, paper, calendar, date)
  return (
    <>
      <div className="segments" role="group" aria-label="书摘模板">
        <button aria-pressed={calendar} onClick={() => setCalendar(true)}>
          日历
        </button>
        <button aria-pressed={!calendar} onClick={() => setCalendar(false)}>
          经典
        </button>
      </div>
      <img
        className="card-preview"
        alt="书摘预览"
        src={"data:image/svg+xml;charset=utf-8," + encodeURIComponent(svg)}
      />
      <PaperPicker value={paper} change={setPaper} options={cardPapers} full />
      <button
        className="btn primary w-full mt-6"
        onClick={() => download("Noctua.svg", svg, "image/svg+xml")}
      >
        <Download size={16} /> 下载 SVG
      </button>
    </>
  )
}
