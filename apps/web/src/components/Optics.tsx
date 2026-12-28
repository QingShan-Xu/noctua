import { type CSSProperties, useId } from "react"
import { Moon, Sun } from "lucide-react"
import { papers, paperProps } from "../lib/optics"
import type { Book } from "../lib/model"

export function Brand({ href = "/" }: { href?: string }) {
  return (
    <a className="brand inline-flex items-center" href={href}>
      <img src="/mark.svg" width="32" height="32" alt="" />
      Noctua
    </a>
  )
}
export function Theme({ en = false }) {
  return (
    <button
      className="icon theme"
      title={en ? "Switch theme" : "切换明暗"}
      onClick={() => {
        const dark = document.documentElement.classList.toggle("dark")
        localStorage.setItem("noctua-theme", dark ? "dark" : "light")
        window.dispatchEvent(new Event("noctua-theme"))
      }}
    >
      <Moon size={18} />
      <Sun size={19} />
    </button>
  )
}
export const faces = ["经典文学·宋体", "现代精读·黑体", "典籍竖排"]
export function PaperPicker({
  value,
  change,
  en = false,
  full = false,
  options = papers,
}: {
  value: number
  change: (v: number) => void
  en?: boolean
  full?: boolean
  options?: typeof papers
}) {
  return (
    <div className={"papers flex items-center " + (full ? "full" : "")}>
      {options.map(({ name, en: english, id }) => (
        <button
          key={id}
          aria-pressed={id === value}
          title={en ? english : name}
          aria-label={en ? english : name}
          onClick={() => change(id)}
        >
          <span {...paperProps(id)} />
          {full && (en ? english : name)}
        </button>
      ))}
    </div>
  )
}
// The same river study prints in ink on the sample page and in colour on the binding.
export function River({ cover = false }) {
  const id = "r" + useId().replace(/[^a-zA-Z0-9]/g, "")
  const ink = cover ? "#002c35" : "currentColor"
  const ranges = [
    [
      96, 89, 79, 86, 97, 93, 83, 88, 74, 63, 70, 82, 77, 90, 73, 68, 59, 63, 52, 64, 70, 63, 71, 78, 83,
      73, 70, 74, 85, 72, 68, 60, 76,
    ],
    [
      68, 74, 56, 62, 70, 84, 85, 98, 93, 101, 87, 80, 91, 98, 92, 100, 94, 85, 78, 90, 83, 73, 75, 61, 57,
      47, 60, 52, 63, 58, 45, 38, 55,
    ],
    [
      82, 77, 88, 80, 89, 85, 92, 94, 103, 108, 111, 115, 109, 112, 108, 99, 95, 98, 102, 96, 93, 81, 83,
      73, 84, 76, 71, 77, 86, 70, 59, 61, 52,
    ],
    [
      69, 76, 79, 93, 88, 96, 91, 99, 98, 106, 101, 112, 110, 117, 120, 123, 125, 122, 118, 113, 115, 109,
      110, 101, 94, 98, 86, 82, 78, 81, 72, 73, 68,
    ],
  ]
  return (
    <svg
      aria-hidden="true"
      className="river"
      viewBox="0 0 640 174"
      preserveAspectRatio={cover ? "none" : "xMidYMid meet"}
    >
      <defs>
        <linearGradient id={id + "mist"} x2="0" y2="1">
          <stop stopColor={ink} />
          <stop offset="1" stopColor={ink} stopOpacity=".05" />
        </linearGradient>
        <linearGradient id={id + "fade"}>
          {[0, 0.18, 0.82, 1].map((t, i) => (
            <stop key={t} offset={t} stopColor="white" stopOpacity={i === 0 || i === 3 ? 0 : 1} />
          ))}
        </linearGradient>
        <mask id={id}>
          <rect width="640" height="174" fill={`url(#${id}fade)`} />
        </mask>
      </defs>
      <g mask={cover ? undefined : `url(#${id})`}>
        {!cover && <circle cx="392" cy="45" r="30" fill="currentColor" opacity=".11" />}
        {ranges.map((ys, j) => {
          const ridge = Array.from({ length: 641 }, (_, x) => {
            const k = Math.floor(x / 20),
              t = x / 20 - k
            const y =
              ys[k] * (1 - t) +
              (ys[k + 1] || 0) * t +
              Math.sin(x * 0.37 + j) * 1.3 +
              Math.cos(x * 0.14 + j) * 1.9 +
              Math.sin(x * 12.7 + j * 4) * 1.1
            return x + "," + y.toFixed(1)
          }).join(" ")
          return (
            <polygon
              key={j}
              points={ridge + " 640,130 0,130"}
              fill={cover ? ["#81b8ad", "#458e8a", "#1d676c", "#084955"][j] : `url(#${id}mist)`}
              opacity={cover ? 1 : 0.18 + j * 0.14}
            />
          )
        })}
        <g fill="none" stroke={cover ? "#d0e2c0" : "currentColor"}>
          {Array.from({ length: 56 }, (_, i) => (
            <path
              key={i}
              d={`M${(i * 233) % 630} ${130 + ((i * 11) % 37)} h${8 + ((i * 23) % 95)}`}
              strokeWidth=".7"
              opacity={0.04 + (i % 4) * 0.04}
            />
          ))}
        </g>
        <g fill={cover ? "#ffefc1" : "currentColor"}>
          <path d="M291 137q20 3 41-1l-7 5h-28zM312 110q-3 13-13 25l13-2zM314 116l9 17h-9z" />
          <path d="M278 44q7-1 9 3 1-6 10-7-7 2-10 10-2-5-9-6m-25 12q4-1 7 2 1-5 8-6-6 3-8 9-2-4-7-5m47 4q3-1 6 1 2-4 6-4-4 2-6 7-2-3-6-4" />
        </g>
      </g>
    </svg>
  )
}
export const tint = (book: Book) => ({ "--tint": book.tint }) as CSSProperties
export function Cover({ book }: { book: Book }) {
  const english = book.id === "pride"
  return (
    <div className={"cover " + book.id.split(":")[0]} style={tint(book)} aria-hidden="true">
      {book.cover ? (
        <img src={book.cover} alt="" />
      ) : book.id === "dongpo" ? (
        <>
          <div className="cover-moon" />
          <River cover />
          <strong>东坡文选</strong>
          <span>苏轼</span>
          <small>SU SHI　 ·　 SELECTED PROSE</small>
        </>
      ) : book.id === "peach" ? (
        <>
          <svg viewBox="0 0 200 300" width="100%" height="100%">
            <circle cx="124" cy="98" r="59" fill="#dd704f" />
            <path fill="#cb9979" d="M0 162Q60 105 154 168T220 153V300H0" />
            <path fill="#a55441" d="M0 199Q60 197 99 175T200 156V300H0" />
            <path fill="#623438" d="M0 192Q26 161 125 207T205 194V300H0" />
            <path fill="#2f2832" d="M0 250Q100 217 200 179V300H0" />
            <path fill="#f9deb4" d="M110 198Q72 208 102 214T75 232Q88 225 80 221T110 198" />
            {Array.from({ length: 64 }, (_, i) => (
              <circle
                key={i}
                cx={(i * 147) % 200}
                cy={180 + ((i * 67) % 60)}
                r={(i % 3) + 0.8}
                fill="#ffb398"
              />
            ))}
          </svg>
          <strong>桃花源记</strong>
          <span>陶渊明</span>
        </>
      ) : book.id === "walden" ? (
        <>
          <svg viewBox="0 0 200 300" width="100%" height="100%">
            <circle fill="#ffe4a9" cx="120" cy="130" r="32" />
            <path fill="#80a9bc" d="M0 220V116l80 54 55-25 65-18v93" />
            <path fill="#46718b" d="M0 234V149l68 27 34-10 98 19v53" />
            <path fill="#162f44" d="M0 232V192L112 177 200 145V232" />
            {Array.from({ length: 70 }, (_, i) => {
              const x = i * 3,
                top = 192 - x * 0.18 - ((i * 43) % 37)
              return <path key={i} fill="#162f44" d={`M${x} ${top}l-6 39h12Z`} />
            })}
            <rect y="207" width="200" height="93" fill="#668fa8" />
            {Array.from({ length: 55 }, (_, i) => (
              <path
                key={i}
                stroke={i % 4 ? "#264f6b" : "#a9c8d4"}
                d={`M${(i * 37) % 200} ${208 + i * 1.65}h${22 + (i % 21)}`}
              />
            ))}
          </svg>
          <strong>Walden</strong>
          <span>HENRY DAVID THOREAU</span>
        </>
      ) : english ? (
        <>
          <span>JANE AUSTEN</span>
          <strong>
            Pride <i>and</i>
            <br />
            Prejudice
          </strong>
          <svg viewBox="0 0 220 160">
            {Array.from({ length: 19 }, (_, i) => (
              <ellipse
                key={i}
                fill="none"
                stroke="currentColor"
                strokeWidth="1"
                cx="110"
                cy="80"
                rx="38"
                ry="77"
                transform={`rotate(${i * 10} 110 80)`}
              />
            ))}
          </svg>
          <small>A NOVEL　 ·　 1813</small>
        </>
      ) : (
        <>
          <strong>{book.title}</strong>
          <span>{book.author}</span>
        </>
      )}
    </div>
  )
}
