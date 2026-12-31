import { ArrowUpRight } from "lucide-react";
import { useState } from "react";
import type { ChartItem } from "../shared/types";
import { author, channels, hashLabel, metric, regions, type Book } from "./model";
import { CopyISBN } from "./ui";

function BookCover({ item: b }: { item: ChartItem }) {
  const [failed, setFailed] = useState("");
  const src = b.cover_url;
  return (
    <span className="cover" data-design={hashLabel(b.title) % 4} aria-hidden="true">
      <span className="fallback" data-long-word={/[a-z]{8,}/i.test(b.title) || undefined}>
        {b.title}
      </span>
      {src && !b.cover_degraded && failed !== src && (
        <img
          key={src}
          src={"/api/v1/cover?url=" + encodeURIComponent(src)}
          alt=""
          loading="lazy"
          decoding="async"
          onLoad={(e) => {
            if (e.currentTarget.naturalWidth <= 1) setFailed(src);
            else e.currentTarget.classList.add("ready");
          }}
          onError={() => setFailed(src)}
        />
      )}
    </span>
  );
}

const publication = (b: ChartItem) => b.publish_date?.replace(/[ T]00:00:00(?:\.0+)?Z?$/, "");
const href = (b: ChartItem) =>
  [b.platform_url, b.book_url].find((u) => u && /^https?:\/\//i.test(u));

function highlight(text: string, query: string) {
  const q = query.trim();
  if (!q) return text;
  const parts = text.split(new RegExp("(" + q.replace(/[.*+?^${}()|[\]\\]/g, "\\$&") + ")", "gi"));
  return parts.map((part, i) => (i % 2 ? <mark key={i}>{part}</mark> : part));
}

function Credit({ book }: { book: Book }) {
  const votes = book.chart_sources;
  const multiple = votes.length > 1;
  return (
    <span className={multiple ? "credit resonance" : "credit"}>
      {multiple ? votes.length + " 榜共振" : votes[0].source_name + " #" + votes[0].rank}
    </span>
  );
}

type EntryProps = { book: Book; query: string; open: () => void };
function Rank({ rank }: { rank: number }) {
  return (
    <span className="rank" data-rank={rank}>
      {rank}
    </span>
  );
}

export function MiniBook({ book, query, open }: EntryProps) {
  const b = book.primary;
  return (
    <button className="mini" onClick={open}>
      <BookCover item={b} />
      <span className="identity">
        <span className="mini-title">
          <Rank rank={book.rank} />
          <strong title={b.title}>{highlight(b.title, query)}</strong>
        </span>
        <span className="byline">{highlight(author(b), query)}</span>
        <Credit book={book} />
      </span>
    </button>
  );
}

export function BoardEntry({ book, query, open }: EntryProps) {
  const b = book.primary;
  const lead = book.rank === 1;
  const by = author(b);
  const value = metric(b, true);
  const showAuthor =
    !value || (!!query.trim() && by.toLowerCase().includes(query.trim().toLowerCase()));
  return (
    <button className={lead ? "row lead" : "row"} onClick={open}>
      <Rank rank={book.rank} />
      {lead && <BookCover item={b} />}
      <span className="identity">
        <strong title={b.title}>{highlight(b.title, query)}</strong>
        {lead && (
          <span className="byline">
            {highlight(by, query)}
            {by && value && " · "}
            {value}
          </span>
        )}
      </span>
      {!lead && (
        <span className="signal" title={showAuthor ? by : value}>
          {showAuthor ? highlight(by, query) : value}
        </span>
      )}
    </button>
  );
}

export function FullEntry({ book, query, open, unified }: EntryProps & { unified: boolean }) {
  const b = book.primary;
  return (
    <button className="entry" onClick={open}>
      <Rank rank={book.rank} />
      <BookCover item={b} />
      <span className="identity">
        <span className="entry-title">
          <strong title={b.title}>{highlight(b.title, query)}</strong>
          {unified ? <Credit book={book} /> : <span className="signal">{metric(b)}</span>}
        </span>
        <span className="byline">{highlight(author(b), query)}</span>
        {b.description && <span className="synopsis">{b.description}</span>}
      </span>
    </button>
  );
}

export function BookDetails({ book }: { book: Book }) {
  const b = book.primary;
  const url = href(b) || book.sources.map(href).find(Boolean);
  const info = [
    ["出版社", b.publisher],
    ["出版日期", publication(b)],
    ["频道", channels[b.channel]],
    ["标签", b.tags.join(" · ")],
  ];
  return (
    <div className="drawer-body">
      <div className="portrait">
        <BookCover item={b} />
        <div>
          <h1>{b.title}</h1>
          <p>{author(b)}</p>
          {url && (
            <a className="action" href={url} target="_blank" rel="noopener noreferrer">
              在原平台打开 <ArrowUpRight size={15} />
            </a>
          )}
        </div>
      </div>
      {b.description && (
        <section>
          <h3>内容简介</h3>
          <p className="description">{b.description}</p>
        </section>
      )}
      <dl>
        {info.map(([label, value]) =>
          value ? (
            <div key={label}>
              <dt>{label}</dt>
              <dd>{value}</dd>
            </div>
          ) : null,
        )}
        {b.isbn && (
          <div>
            <dt>ISBN</dt>
            <dd>
              <CopyISBN value={b.isbn} />
            </dd>
          </div>
        )}
      </dl>
      <section>
        <h3>上榜记录</h3>
        {book.chart_sources.map((v) => {
          const item =
            book.sources.find((s) => s.source_id === v.source_id && s.rank === v.rank) ??
            book.sources.find((s) => s.source_id === v.source_id);
          const link = item && href(item);
          const market =
            v.source_id === "apple-books"
              ? v.region === "global"
                ? "美国"
                : v.region === "tw"
                  ? "台湾"
                  : regions[v.region]
              : regions[v.region];
          return (
            <div key={v.source_id} className="origin">
              <b>#{v.rank}</b>
              <span>
                {link ? (
                  <a href={link} target="_blank" rel="noopener noreferrer">
                    {v.source_name} <ArrowUpRight size={14} />
                  </a>
                ) : (
                  v.source_name
                )}
              </span>
              <span>{market}</span>
            </div>
          );
        })}
      </section>
    </div>
  );
}
