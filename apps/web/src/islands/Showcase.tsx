import { useEffect, useState } from "react"
import { useDesktop } from "../components/Shelf"
import {
  ChevronLeft,
  ChevronRight,
  Columns3,
  Menu,
  Columns2,
  Sparkles,
  Feather,
  Headphones,
  Moon,
  Sun,
} from "lucide-react"
import { faces, PaperPicker, River } from "../components/Optics"
import { paperProps } from "../lib/optics"
import { essays } from "../lib/chinese"

const english = [
  "It is a truth universally acknowledged, that a single man in possession of a good fortune must be in want of a wife.",
  "However little known the feelings or views of such a man may be on his first entering a neighbourhood,",
  "this truth is so well fixed in the minds of the surrounding families, that he is considered as the rightful property of some one or other of their daughters.",
]
const pages = [
  essays[0].text.split("\n")[0],
  essays[0].text.split("\n")[1].split("浩浩")[0],
  "浩浩" + essays[0].text.split("\n")[1].split("浩浩")[1],
]
const desktopPages = [
  [pages[0], essays[0].text.split("\n")[1]],
  [
    "于是饮酒乐甚，扣舷而歌之。歌曰：“桂棹兮兰桨，击空明兮溯流光。渺渺兮予怀，望美人兮天一方。”",
    "客有吹洞箫者，倚歌而和之。其声呜呜然，如怨如慕，如泣如诉，余音袅袅，不绝如缕。舞幽壑之潜蛟，泣孤舟之嫠妇。",
  ],
  [
    "苏子愀然，正襟危坐而问客曰：“何为其然也？”客曰：“月明星稀，乌鹊南飞，此非曹孟德之诗乎？",
    "西望夏口，东望武昌，山川相缪，郁乎苍苍，此非孟德之困于周郎者乎？方其破荆州，下江陵，顺流而东也，舳舻千里，旌旗蔽空。",
  ],
]
const englishPages = [
  [english[0], english[1]],
  [
    english[2],
    "“My dear Mr. Bennet,” said his lady to him one day, “have you heard that Netherfield Park is let at last?”",
  ],
  [
    "Mr. Bennet replied that he had not. “But it is,” returned she; “for Mrs. Long has just been here, and she told me all about it.”",
    "Mr. Bennet made no answer. “Do not you want to know who has taken it?” cried his wife, impatiently.",
  ],
]
export default function Showcase({ en = false }) {
  const desktop = useDesktop()
  const [menu, toggle] = useState(false)
  const [single, layout] = useState(false)
  const [paper, setPaper] = useState(0),
    [face, setFace] = useState(0),
    [page, setPage] = useState(0)
  useEffect(() => {
    const sync = () => setPaper(document.documentElement.classList.contains("dark") ? 2 : 0)
    sync()
    window.addEventListener("noctua-theme", sync)
    return () => window.removeEventListener("noctua-theme", sync)
  }, [])
  const turn = (n: number) => setPage((p) => (p + n + 3) % 3)
  const controls = (
    <>
      <PaperPicker value={paper} change={setPaper} en={en} />
      <i />
      <div className="flex">
        {(en ? ["Literary", "Modern", "Vertical"] : faces).map((f, i) => (
          <button className="icon" key={f} title={f} aria-pressed={face === i} onClick={() => setFace(i)}>
            {i === 2 ? (
              <Columns3 size={17} />
            ) : (
              <b style={{ fontFamily: i ? "var(--sans)" : "var(--serif)" }}>
                {en ? "Aa" : i ? "黑" : "宋"}
              </b>
            )}
          </button>
        ))}
      </div>
    </>
  )
  const spreads = en ? englishPages : desktopPages
  const [left, right] = spreads[page]
  const link = "/app?book=" + (en ? "pride" : "dongpo")
  const t = (zh: string, eng: string) => (en ? eng : zh)
  if (desktop)
    return (
      <div className="preview-stage">
        <div
          className="showcase mini-sheet"
          {...paperProps(paper)}
          onKeyDown={(e) => {
            if (e.key === "Escape") toggle(false)
            if (e.key === "ArrowLeft") turn(-1)
            if (e.key === "ArrowRight") turn(1)
          }}
        >
          <div className="page-meta">
            <span>{t("东坡文选　·　赤壁赋", "Pride and Prejudice　·　Chapter I")}</span>
            <span>{page + 1} / 3</span>
          </div>
          <section
            className={
              "print mini-body " +
              (face === 1 ? "sans " : face === 2 ? "vertical " : "") +
              (single ? "mini-single" : "")
            }
            key={face + "-" + page}
            aria-live="polite"
          >
            <div>
              {face !== 2 && <River />}
              <p>
                {left}
                {single && (en ? " " : "") + right}
              </p>
            </div>
            {!single && <p>{right}</p>}
          </section>
          <div className="preview-tools">
            <button className="mini-turn" title={t("上一页", "Previous")} onClick={() => turn(-1)}>
              <ChevronLeft size={14} />
              {t("上一页", "Prev")}
            </button>
            {controls}
            <button className="mini-turn" title={t("下一页", "Next")} onClick={() => turn(1)}>
              {t("下一页", "Next")}
              <ChevronRight size={14} />
            </button>
          </div>
          <aside className="mini-rail">
            <button title={t("目录", "Contents")} aria-expanded={menu} onClick={() => toggle(!menu)}>
              <Menu />
            </button>
            <a href={link + "&tool=ask"} title={t("AI 问书", "Ask the book")}>
              <Sparkles />
            </a>
            <a href={link + "&tool=notes"} title={t("笔记", "Notes")}>
              <Feather />
            </a>
            <a href={link + "&tool=speech"} title={t("听书", "Listen")}>
              <Headphones />
            </a>
            <button title={t("单栏 / 双栏", "Page layout")} onClick={() => layout(!single)}>
              <Columns2 />
            </button>
            <button title={t("切换排版", "Typography")} onClick={() => setFace((face + 1) % 3)}>
              A
            </button>
            <button
              title={t("切换纸面深浅", "Light or dark paper")}
              onClick={() => setPaper([2, 3].includes(paper) ? 0 : 2)}
            >
              {[2, 3].includes(paper) ? <Sun /> : <Moon />}
            </button>
          </aside>
          {menu && (
            <div className="mini-index glass">
              {spreads.map(([v], i) => (
                <button
                  key={i}
                  aria-current={i === page}
                  onClick={() => {
                    setPage(i)
                    toggle(false)
                  }}
                >
                  {i + 1}　{v.slice(0, en ? 26 : 10)}…
                </button>
              ))}
            </div>
          )}
        </div>
      </div>
    )
  return (
    <div
      className="showcase"
      {...paperProps(paper)}
      onKeyDown={(e) => {
        if (e.key === "ArrowLeft") turn(-1)
        if (e.key === "ArrowRight") turn(1)
      }}
    >
      <div className="page-meta flex items-center justify-between">
        <span>{en ? "Pride and Prejudice" : "东 坡 文 选"}</span>
        <span>{en ? "Jane Austen" : "苏 轼"}</span>
      </div>
      <River />
      <section
        className={"print " + ["", "sans", "vertical"][face]}
        key={face + "-" + page}
        aria-live="polite"
      >
        <h2>{en ? "Chapter I" : "赤壁赋"}</h2>
        <p>{(en ? english : pages)[page]}</p>
      </section>
      <div className="preview-tools glass flex items-center justify-between">
        {controls}
        <i />
        <div className="flex items-center">
          <button className="icon" title={en ? "Previous" : "上一页"} onClick={() => turn(-1)}>
            <ChevronLeft size={18} />
          </button>
          <span>{page + 1} / 3</span>
          <button className="icon" title={en ? "Next" : "下一页"} onClick={() => turn(1)}>
            <ChevronRight size={18} />
          </button>
        </div>
      </div>
    </div>
  )
}
