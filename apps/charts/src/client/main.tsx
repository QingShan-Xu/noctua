import { useEffect, useRef } from "react";
import { createRoot } from "react-dom/client";
import { ArrowLeft, ChevronRight, Search } from "lucide-react";
import { ChartKinds, chartNames, StandardCategories } from "../shared/taxonomy";
import type { Platform } from "../shared/types";
import {
  boardLabel,
  bookId,
  expandBoard,
  filterBoards,
  filters,
  matches,
  nativeBook,
  relativeTime,
  type Market,
  type Navigate,
  type Route,
} from "./model";
import { useCharts } from "./data";
import { BoardEntry, BookDetails, FullEntry, MiniBook } from "./Books";
import { Drawer, Empty, Picker, Segments, ThemeButton } from "./ui";
import "./style.css";

type Navigation = { r: Route; go: Navigate; selected?: Platform };
type Data = ReturnType<typeof useCharts>;

function Header({ r, go, selected }: Navigation) {
  const input = useRef<HTMLInputElement>(null);
  useEffect(() => {
    function shortcut(e: KeyboardEvent) {
      if (r.book || e.isComposing) return;
      if (
        (e.key === "/" && document.activeElement !== input.current) ||
        ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k")
      ) {
        e.preventDefault();
        input.current?.focus();
        input.current?.select();
      }
    }
    window.addEventListener("keydown", shortcut);
    return () => window.removeEventListener("keydown", shortcut);
  }, [r.book]);
  function scope(channel: Route["channel"]) {
    go({ channel, source: "", category: "", region: "", store: "", sales: false });
  }
  return (
    <header className="mast">
      <div className="page mast-inner">
        <a className="brand" href="/" aria-label="Noctua 阅榜">
          <img src="/mark.svg" alt="" width={24} height={24} />
          <span>Noctua</span>
          <small>阅榜</small>
        </a>
        <nav aria-label="榜型">
          {ChartKinds.map((chart) => (
            <button
              key={chart}
              aria-current={r.chart === chart ? "page" : undefined}
              disabled={selected && !selected.charts.includes(chart)}
              onClick={() =>
                go({
                  chart,
                  sales: false,
                  store: "",
                  category: r.category === "hotsales" ? "" : r.category,
                  region:
                    r.source === "apple-books" && r.region === "tw" && chart !== "recommended"
                      ? "us"
                      : r.region,
                })
              }
            >
              {chartNames[chart]}
            </button>
          ))}
        </nav>
        <div className="utilities">
          <div className="scope">
            <Segments label="筛选平台" options={filters} value={r.channel} onChange={scope} />
            <Picker label="筛选平台" options={filters} value={r.channel} onChange={scope} />
          </div>
          <label className="search">
            <Search size={15} />
            <input
              ref={input}
              type="search"
              aria-label="搜索"
              placeholder="书名、作者"
              aria-keyshortcuts="/ Meta+k Control+k"
              value={r.q}
              onChange={(e) => go({ q: e.target.value }, true)}
              onKeyDown={(e) => {
                if (
                  !e.nativeEvent.isComposing &&
                  (e.key === "Enter" || (e.key === "Escape" && !r.q))
                )
                  e.currentTarget.blur();
              }}
            />
            {!r.q && <kbd>/</kbd>}
          </label>
          <ThemeButton />
        </div>
      </div>
    </header>
  );
}

function Variants({ id, variant, r, go }: Navigation & { id: string; variant?: string }) {
  if (id === "qidian" && r.chart === "popular")
    return (
      <Segments
        label="起点榜单"
        options={{ "": "月票", hotsales: "畅销" }}
        value={variant === "hotsales" ? "hotsales" : ""}
        onChange={(category) => go(r.source ? { category } : { sales: !!category })}
      />
    );
  if (id === "apple-books")
    return (
      <Segments<Market>
        label="Apple Books 地区"
        options={{ us: "美", jp: "日", tw: "台" }}
        value={variant === "jp" || variant === "tw" ? variant : "us"}
        disabled={r.chart !== "recommended" ? { tw: "台湾仅提供推荐榜" } : undefined}
        onChange={(region) => go(r.source ? { region } : { store: region })}
      />
    );
  return null;
}

function Wall({ data }: { data: Data }) {
  const { route: r, navigate: go, wall, boards, switching, switchFailed } = data;
  if (!wall || !boards.length) return <Empty title="当前暂无榜单" />;
  const shown = filterBoards(boards, r.q);
  const highlights = wall.unified.slice(0, 5).filter((b) => matches(b.primary, r.q));
  if (!shown.length && !highlights.length) return <Empty title="未找到匹配的书目" />;
  return (
    <>
      {!!highlights.length && (
        <section className="summary panel" aria-label="全站综合">
          <header className="panel-head">
            <h1>全站综合 · {chartNames[r.chart]}</h1>
            <span className="update">
              综合 {boards.length} 个平台
              {wall.fetched_at && (
                <time dateTime={wall.fetched_at} title={new Date(wall.fetched_at).toLocaleString()}>
                  {" "}
                  · 更新于 {relativeTime(wall.fetched_at)}
                </time>
              )}
            </span>
            <button
              className="more"
              onClick={() => go({ source: "unified", sales: false, store: "" })}
            >
              查看完整 Top {Math.min(50, wall.unified_total)} <ChevronRight size={14} />
            </button>
          </header>
          <div className="mini-strip">
            {highlights.map((book) => (
              <MiniBook
                key={book.key}
                book={book}
                query={r.q}
                open={() => go({ book: bookId(book) })}
              />
            ))}
          </div>
        </section>
      )}
      {switchFailed && <p role="alert">榜单切换失败，请重试</p>}
      <div className="wall" aria-busy={switching}>
        {shown.map((board) => {
          const { platform: p, items, variant, item_count } = board;
          return (
            <section className="board panel" key={p.id} aria-label={p.name}>
              <header className="panel-head">
                <h2 title={p.name}>{p.name}</h2>
                <span className="label">{boardLabel(board)}</span>
                <Variants id={p.id} variant={variant} r={r} go={go} />
                <button className="more" onClick={() => go(expandBoard(board))}>
                  全部 {item_count} <ChevronRight size={14} />
                </button>
              </header>
              {items.map((item) => {
                const book = nativeBook(item);
                return (
                  <BoardEntry
                    key={book.key}
                    book={book}
                    query={r.q}
                    open={() => go({ book: bookId(book) })}
                  />
                );
              })}
              {!items.length && <Empty title="暂无该榜书目" />}
            </section>
          );
        })}
      </div>
    </>
  );
}

function FullChart({ data }: { data: Data }) {
  const { route: r, navigate: go, selected, ranking, pending, failed } = data;
  const unified = r.source === "unified";
  const categories = unified ? StandardCategories : (selected?.categories ?? []);
  const kind =
    r.source === "qidian" && r.chart === "popular"
      ? r.category === "hotsales"
        ? "畅销"
        : "月票"
      : chartNames[r.chart];
  const list = ranking.books.filter((book) => matches(book.primary, r.q));
  return (
    <div className="full">
      <header className="full-head">
        <button
          className="back"
          onClick={() =>
            go({
              source: "",
              category: "",
              region: unified ? r.region : "",
              sales: r.category === "hotsales",
              store:
                r.source === "apple-books" && (r.region === "jp" || r.region === "tw")
                  ? r.region
                  : "",
            })
          }
        >
          <ArrowLeft size={15} />
          全部榜单
        </button>
        <h1>
          {unified ? "全站综合" : (selected?.name ?? "平台")} · {kind}榜
        </h1>
        <Variants
          id={r.source}
          variant={r.source === "apple-books" ? r.region : r.category}
          r={r}
          go={go}
        />
        {!!categories.length && (
          <Picker
            label="分类"
            value={r.category}
            options={{ "": "全部分类", ...Object.fromEntries(categories.map((c) => [c, c])) }}
            onChange={(category) => go({ category })}
          />
        )}
      </header>
      {pending || failed || !list.length ? (
        <Empty
          title={
            pending
              ? "正在读取榜单…"
              : failed
                ? "暂时无法读取榜单，请稍后重试"
                : r.q.trim()
                  ? "未找到匹配的书目"
                  : "暂无该榜书目"
          }
        />
      ) : (
        <>
          <section className="entries panel" aria-label="书目">
            {list.map((book) => (
              <FullEntry
                key={book.key}
                book={book}
                unified={unified}
                query={r.q}
                open={() => go({ book: bookId(book) })}
              />
            ))}
          </section>
          <p className="end">
            {r.q.trim()
              ? "匹配 " + list.length + " 本"
              : (list.length < ranking.total ? "前 " + list.length + " 本 · " : "") +
                "共 " +
                ranking.total +
                " 本"}
          </p>
        </>
      )}
    </div>
  );
}

function App() {
  const data = useCharts();
  const { route: r, navigate: go, selected, book, pending, failed, switching } = data;
  return (
    <>
      <Header r={r} go={go} selected={selected} />
      <main className="page">
        {r.source ? (
          <FullChart data={data} />
        ) : pending || failed ? (
          <Empty title={pending ? "正在读取榜单…" : "暂时无法读取榜单，请稍后重试"} />
        ) : (
          <Wall data={data} />
        )}
      </main>
      {r.book && (
        <Drawer title="书籍详情" close={() => go({ book: "" }, true)}>
          {book ? (
            <BookDetails book={book} />
          ) : (
            <Empty title={pending || switching ? "正在读取书目…" : "当前榜单中已找不到此书"} />
          )}
        </Drawer>
      )}
    </>
  );
}
createRoot(document.getElementById("root")!).render(<App />);
