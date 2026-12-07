import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { LayoutGroup, motion } from "motion/react";
import {
  CheckCircle2,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  ExternalLink,
  FolderOpen,
  LayoutGrid,
  List,
  Loader2,
  RefreshCw,
  Shuffle,
  Trash2,
  XCircle,
} from "lucide-react";
import {
  bookRef,
  bridge,
  coverProxyUrl,
  findMatchingLocalBook,
  formatBytes,
  localCoverUrl,
} from "../lib/bridge";
import { bookCoverLayoutId, DESKTOP_EASE } from "../lib/motion";
import { queryKeys } from "../lib/queryClient";
import type { HistoryItem, LocalBook, TransferTask, ZLibBook } from "../types";
import { AnimDownloadBookIcon, AnimLoupeIcon, AnimQuillIcon } from "./AnimatedBookIcons";
import {
  BookCard,
  BookCover,
  BookFrostedDoorSlot,
  BookRow,
  ImportBookCard,
  ImportBookRow,
  type InlineTaskProgress,
} from "./BookCard";
import {
  PageTurnLoader,
  ScanningLoupeBooksVignette,
  SteamingTeaBooksVignette,
} from "./BookMotion";
import type { NavMode } from "./LibrarySidebar";
import { formatBookDescription } from "./RightPanel";
import { SlidingSegmentedControl } from "./SlidingTabs";

export type DiscoverFilter = "all" | "popular" | "recommended";

interface MainStageProps {
  navMode: NavMode;
  viewLayout: "grid" | "list";
  onViewLayoutChange: (layout: "grid" | "list") => void;
  discoverFilter: DiscoverFilter;
  onDiscoverFilterChange: (filter: DiscoverFilter) => void;
  libraryFormatFilter: string;
  onLibraryFormatChange: (fmt: string) => void;
  popular: ZLibBook[];
  recommended: ZLibBook[];
  favorites: ZLibBook[];
  historyItems: HistoryItem[];
  feedLoading: boolean;
  favoritesLoading?: boolean;
  historyLoading?: boolean;
  libraryRefreshing?: boolean;
  searchQuery: string;
  searchBooks: ZLibBook[];
  searchPage: number;
  searchTotalPages: number;
  searching: boolean;
  searchFetching?: boolean;
  searchError: string;
  formatFilter: string;
  langFilter: string;
  orderFilter: string;
  onFormatChange: (fmt: string) => void;
  onLangChange: (lang: string) => void;
  onOrderChange: (order: string) => void;
  onSearchPage: (page: number) => void;
  onRefreshDiscover?: () => void;
  onRefreshFavorites?: () => void;
  onRefreshHistory?: () => void;
  onRefreshLibrary?: () => void;
  onRefreshSearch?: () => void;
  localBooks: LocalBook[];
  tasks: TransferTask[];
  isDraggingFiles: boolean;
  selectedOnlineRef?: string;
  selectedLocalPath?: string;
  flyingCoverKey?: string;
  onSelectOnline: (book: ZLibBook) => void;
  onSelectLocal: (book: LocalBook) => void;
  onQuickDownload: (book: ZLibBook) => void;
  onOpenBook: (path: string) => void;
  onImportLocal: () => void;
  onOpenScraper: (book: LocalBook) => void;
  onDeleteHistory: (item: HistoryItem) => void;
  onClearFinishedTasks: () => void;
}

const FORMATS = ["", "EPUB", "PDF", "MOBI", "AZW3", "TXT"];
const LOCAL_CHIPS = ["", "EPUB", "PDF", "MOBI", "AZW3"];
const LANGUAGES = [
  { value: "", label: "全部语言" },
  { value: "chinese", label: "中文" },
  { value: "english", label: "English" },
  { value: "japanese", label: "日本語" },
];
const ORDERS = [
  { value: "popular", label: "按热度" },
  { value: "bestmatch", label: "最佳匹配" },
  { value: "date_created", label: "最新上传" },
  { value: "year", label: "出版年份" },
];

function findRunningOnlineProgress(
  book: ZLibBook,
  tasks: TransferTask[],
): InlineTaskProgress | undefined {
  const ref = bookRef(book);
  if (!ref) return undefined;
  const active = tasks.find(
    (t) => t.book_ref === ref && (t.status === "running" || t.status === "queued"),
  );
  if (!active) return undefined;
  return {
    status: active.status,
    percent: active.percent,
    label: active.kind === "download" ? "下载中" : "发送中",
  };
}

function cleanAuthorName(raw?: string): string {
  if (!raw) return "";
  return raw.replace(/^(.+?)\s*\[(\1)\]$/, "$1").trim();
}

function normalizeWorkKey(book: ZLibBook): string {
  let title = (book.name || "").trim().toLowerCase().replace(/\s+/g, " ");
  if (!title) return "";
  title = title
    .replace(/\s*[:：]\s*a\s+[^:：]+?\s+novel$/i, "")
    .replace(/(?:\s*[\(（][^\)）]{4,}[\)）])+$/, "")
    .trim();
  if (title.length >= 4) {
    return title;
  }
  const primaryAuthor = cleanAuthorName(book.authors?.[0])
    .toLowerCase()
    .replace(/\s+/g, " ");
  return `${title}::${primaryAuthor}`;
}

export function dedupeShelfBooks(
  books: ZLibBook[],
  excludeBooks: ZLibBook[] = [],
): ZLibBook[] {
  const seenRefs = new Set<string>();
  const seenWorks = new Set<string>();
  for (const ex of excludeBooks) {
    const ref = bookRef(ex);
    if (ref) seenRefs.add(ref);
    const wk = normalizeWorkKey(ex);
    if (wk) seenWorks.add(wk);
  }
  const out: ZLibBook[] = [];
  for (const b of books) {
    const ref = bookRef(b);
    if (ref && seenRefs.has(ref)) continue;
    const wk = normalizeWorkKey(b);
    if (wk && seenWorks.has(wk)) continue;
    if (ref) seenRefs.add(ref);
    if (wk) seenWorks.add(wk);
    out.push(b);
  }
  return out;
}

export function historyItemToZLibBook(item: HistoryItem): ZLibBook {
  return {
    id: item.id || "",
    hash: item.hash,
    url: item.url,
    name: item.name,
    authors: item.authors,
    extension: item.extension,
    size: item.size,
    download_url: item.download_url,
    isbn: item.isbn,
    isbn_10: item.isbn_10,
    isbn_13: item.isbn_13,
  };
}

const ALL_INITIAL_COUNT = 20;
const ALL_LOAD_STEP = 20;
const TAB_INITIAL_COUNT = 25;
const TAB_LOAD_STEP = 25;
const MAX_LAYOUT_MORPH_ITEMS = 8;

const DISCOVER_TAB_ORDER: DiscoverFilter[] = ["all", "recommended", "popular"];
const TRANSFER_TAB_ORDER: Array<"all" | "active" | "history"> = [
  "all",
  "active",
  "history",
];

export function MainStage({
  navMode,
  viewLayout,
  onViewLayoutChange,
  discoverFilter,
  onDiscoverFilterChange,
  libraryFormatFilter,
  onLibraryFormatChange,
  popular,
  recommended,
  favorites,
  historyItems,
  feedLoading,
  favoritesLoading = false,
  historyLoading = false,
  libraryRefreshing = false,
  searchQuery,
  searchBooks,
  searchPage,
  searchTotalPages,
  searching,
  searchFetching = false,
  searchError,
  formatFilter,
  langFilter,
  orderFilter,
  onFormatChange,
  onLangChange,
  onOrderChange,
  onSearchPage,
  onRefreshDiscover,
  onRefreshFavorites,
  onRefreshHistory,
  onRefreshLibrary,
  onRefreshSearch,
  localBooks,
  tasks,
  isDraggingFiles,
  selectedOnlineRef,
  selectedLocalPath,
  flyingCoverKey,
  onSelectOnline,
  onSelectLocal,
  onQuickDownload,
  onOpenBook,
  onImportLocal,
  onOpenScraper,
  onDeleteHistory,
  onClearFinishedTasks,
}: MainStageProps) {
  const [libraryFilterText, setLibraryFilterText] = useState("");
  const [transferTab, setTransferTab] = useState<"all" | "active" | "history">("all");
  const [recExtra, setRecExtra] = useState(0);
  const [popExtra, setPopExtra] = useState(0);
  const discoverScrollRef = useRef<HTMLElement>(null);

  const prevViewLayoutRef = useRef(viewLayout);
  const hasSwitchedLayoutRef = useRef(false);
  if (prevViewLayoutRef.current !== viewLayout) {
    prevViewLayoutRef.current = viewLayout;
    hasSwitchedLayoutRef.current = true;
  }

  useEffect(() => {
    hasSwitchedLayoutRef.current = false;
  }, [navMode]);

  const prevDiscoverRef = useRef(discoverFilter);
  const hasChangedDiscoverRef = useRef(false);
  const discoverDirRef = useRef(1);
  if (prevDiscoverRef.current !== discoverFilter) {
    const prevIdx = DISCOVER_TAB_ORDER.indexOf(prevDiscoverRef.current);
    const nextIdx = DISCOVER_TAB_ORDER.indexOf(discoverFilter);
    discoverDirRef.current = nextIdx >= prevIdx ? 1 : -1;
    prevDiscoverRef.current = discoverFilter;
    hasChangedDiscoverRef.current = true;
  }

  const prevTransferRef = useRef(transferTab);
  const hasChangedTransferRef = useRef(false);
  const transferDirRef = useRef(1);
  if (prevTransferRef.current !== transferTab) {
    const prevIdx = TRANSFER_TAB_ORDER.indexOf(prevTransferRef.current);
    const nextIdx = TRANSFER_TAB_ORDER.indexOf(transferTab);
    transferDirRef.current = nextIdx >= prevIdx ? 1 : -1;
    prevTransferRef.current = transferTab;
    hasChangedTransferRef.current = true;
  }

  useEffect(() => {
    setRecExtra(0);
    setPopExtra(0);
    discoverScrollRef.current?.scrollTo({ top: 0 });
  }, [discoverFilter]);

  const dedupedRecommended = useMemo(() => dedupeShelfBooks(recommended), [recommended]);
  const dedupedPopular = useMemo(
    () =>
      dedupeShelfBooks(
        popular,
        discoverFilter === "all" ? dedupedRecommended : [],
      ),
    [popular, discoverFilter, dedupedRecommended],
  );

  const baseCount = discoverFilter === "all" ? ALL_INITIAL_COUNT : TAB_INITIAL_COUNT;
  const loadStep = discoverFilter === "all" ? ALL_LOAD_STEP : TAB_LOAD_STEP;
  const visibleRecommendedCount = baseCount + recExtra;
  const visiblePopularCount = baseCount + popExtra;

  const handleLoadMoreRecommended = useCallback(() => {
    setRecExtra((n) => n + loadStep);
  }, [loadStep]);

  const handleLoadMorePopular = useCallback(() => {
    setPopExtra((n) => n + loadStep);
  }, [loadStep]);

  const filteredLocal = useMemo(() => {
    const kw = libraryFilterText.trim().toLowerCase();
    return localBooks.filter((b) => {
      if (libraryFormatFilter && b.format.toUpperCase() !== libraryFormatFilter) {
        return false;
      }
      if (!kw) return true;
      return (
        b.title.toLowerCase().includes(kw) ||
        b.file_name.toLowerCase().includes(kw) ||
        (b.authors || []).some((a) => a.toLowerCase().includes(kw))
      );
    });
  }, [localBooks, libraryFormatFilter, libraryFilterText]);

  const showImportSlot = libraryFilterText.trim() === "";

  const handleDrawRandomLocal = useCallback(() => {
    if (filteredLocal.length === 0) return;
    const pool =
      filteredLocal.length > 1 && selectedLocalPath
        ? filteredLocal.filter((b) => b.path !== selectedLocalPath)
        : filteredLocal;
    const picked = pool[Math.floor(Math.random() * pool.length)] || filteredLocal[0];
    if (!picked) return;
    const key = `local:${picked.path}`;
    const el = document.querySelector(`[data-shelf-cover="${CSS.escape(key)}"]`);
    if (el) {
      const rect = el.getBoundingClientRect();
      if (rect.top < 56 || rect.bottom > window.innerHeight - 16) {
        el.scrollIntoView({ block: "center", behavior: "instant" });
      }
    }
    onSelectLocal(picked);
  }, [filteredLocal, onSelectLocal, selectedLocalPath]);

  // 1. Local Library Canvas
  if (navMode === "library") {
    return (
      <main className="@container scroll-pane flex-1 bg-[var(--bg-canvas)] py-6 pl-7 pr-5">
        <div className="mb-5 flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-baseline gap-3">
            <h1 className="font-editorial text-2xl font-bold text-[var(--text-primary)]">
              本地藏书
            </h1>
            <span className="font-ledger text-xs font-medium text-[var(--text-muted)]">
              已藏 {filteredLocal.length} 册
            </span>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {filteredLocal.length > 0 && (
              <button
                type="button"
                onClick={handleDrawRandomLocal}
                className="inline-flex h-9 items-center gap-1.5 rounded-[6px] border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3 text-sm font-semibold text-[var(--text-primary)] transition-colors hover:border-[var(--accent)]/50 hover:bg-[var(--bg-hover)]"
              >
                <Shuffle className="h-3.5 w-3.5 text-[var(--accent)]" />
                <span>随手抽一册</span>
              </button>
            )}
            <div className="group flex h-9 items-center gap-2 rounded-[6px] border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3 focus-within:border-[var(--accent)]">
              <AnimLoupeIcon className="h-4 w-4 text-[var(--text-muted)] group-focus-within:text-[var(--accent)]" />
              <input
                type="text"
                value={libraryFilterText}
                onChange={(e) => setLibraryFilterText(e.target.value)}
                placeholder="筛选书名或作者…"
                className="w-44 bg-transparent text-sm text-[var(--text-primary)] placeholder-[var(--text-muted)] outline-none"
              />
            </div>
            {onRefreshLibrary && (
              <RefreshIconButton
                refreshing={libraryRefreshing}
                label="重新扫描本地书库"
                onClick={onRefreshLibrary}
              />
            )}
            <ViewLayoutSwitcher viewLayout={viewLayout} onChange={onViewLayoutChange} />
          </div>
        </div>

        {/* Format chips */}
        <div className="mb-6">
          <SlidingSegmentedControl
            layoutId="local-format-pill"
            variant="chips"
            value={libraryFormatFilter}
            onChange={onLibraryFormatChange}
            options={LOCAL_CHIPS.map((fmt) => ({
              id: fmt,
              label: fmt || "全部",
            }))}
            containerClassName="flex flex-wrap items-center gap-2"
            buttonClassName="rounded-[5px] px-3.5 py-1.5 text-sm font-semibold transition-colors"
          />
        </div>

        {!showImportSlot && filteredLocal.length === 0 ? (
          <div className="py-6">
            <ScanningLoupeBooksVignette label="没有匹配的本地藏书" />
          </div>
        ) : (
          <LayoutGroup id="shelf-view-library">
            {viewLayout === "list" ? (
              <div className="space-y-2.5">
                {showImportSlot && (
                  <ImportBookRow onImport={onImportLocal} isDragging={isDraggingFiles} />
                )}
                {filteredLocal.map((book, idx) => {
                  const opened = selectedLocalPath === book.path;
                  const shelfKey = `local:${book.path}`;
                  const coverId =
                    idx < MAX_LAYOUT_MORPH_ITEMS
                      ? bookCoverLayoutId("local", book.path)
                      : undefined;
                  return (
                    <motion.div
                      key={book.path}
                      layout="position"
                      transition={{ duration: 0.26, ease: DESKTOP_EASE }}
                    >
                      <BookRow
                        title={book.title}
                        subtitle={[book.authors?.join("、") || "未知作者", book.publisher]
                          .filter(Boolean)
                          .join(" · ")}
                        metaTags={[book.format, formatBytes(book.size)]}
                        coverSrc={book.has_cover ? localCoverUrl(book.path, book.mod_time) : undefined}
                        authors={book.authors}
                        active={opened}
                        coverLayoutId={coverId}
                        shelfCoverKey={shelfKey}
                        isOpenedInDrawer={opened}
                        isCoverHidden={opened || flyingCoverKey === shelfKey}
                        onSelect={() => onSelectLocal(book)}
                        onDoubleClick={() => onOpenBook(book.path)}
                        action={
                          <button
                            type="button"
                            onClick={() => onOpenScraper(book)}
                            className="inline-flex h-9 items-center gap-1.5 rounded-[5px] border border-[var(--border-subtle)] bg-[var(--bg-subtle)] px-3 text-sm font-semibold text-[var(--text-primary)] hover:bg-[var(--bg-hover)]"
                          >
                            <AnimQuillIcon className="h-4 w-4 text-[var(--accent)]" />
                            匹配信息
                          </button>
                        }
                      />
                    </motion.div>
                  );
                })}
              </div>
            ) : (
              <div className="grid grid-cols-2 gap-x-4 gap-y-6 @md:grid-cols-3 @xl:grid-cols-4 @4xl:grid-cols-5">
                {showImportSlot && (
                  <ImportBookCard
                    onImport={onImportLocal}
                    staggerIndex={0}
                    isDragging={isDraggingFiles}
                    skipEntryAnimation={hasSwitchedLayoutRef.current}
                  />
                )}
                {filteredLocal.map((book, idx) => {
                  const opened = selectedLocalPath === book.path;
                  const shelfKey = `local:${book.path}`;
                  const coverId =
                    idx < MAX_LAYOUT_MORPH_ITEMS
                      ? bookCoverLayoutId("local", book.path)
                      : undefined;
                  return (
                    <motion.div
                      key={book.path}
                      layout="position"
                      transition={{ duration: 0.26, ease: DESKTOP_EASE }}
                    >
                      <BookCard
                        title={book.title}
                        subtitle={[book.authors?.join("、") || "未知作者", formatBytes(book.size)].join(
                          " · ",
                        )}
                        badge={book.format}
                        coverSrc={book.has_cover ? localCoverUrl(book.path, book.mod_time) : undefined}
                        authors={book.authors}
                        active={opened}
                        staggerIndex={showImportSlot ? idx + 1 : idx}
                        coverLayoutId={coverId}
                        shelfCoverKey={shelfKey}
                        isOpenedInDrawer={opened}
                        isCoverHidden={opened || flyingCoverKey === shelfKey}
                        skipEntryAnimation={hasSwitchedLayoutRef.current}
                        onSelect={() => onSelectLocal(book)}
                        onDoubleClick={() => onOpenBook(book.path)}
                        onPrimaryAction={() => onOpenScraper(book)}
                        primaryLabel="匹配信息"
                        primaryKind="scrape"
                      />
                    </motion.div>
                  );
                })}
              </div>
            )}
          </LayoutGroup>
        )}
      </main>
    );
  }

  // 2. Search Results Canvas
  if (navMode === "search") {
    const seenSearchLayoutRefs = new Set<string>();
    const searchCoverLayoutId = (ref: string, idx: number) => {
      if (!ref || idx >= MAX_LAYOUT_MORPH_ITEMS || seenSearchLayoutRefs.has(ref)) {
        return undefined;
      }
      seenSearchLayoutRefs.add(ref);
      return bookCoverLayoutId("online", `search:${ref}`);
    };
    const seenSearchShelfKeys = new Set<string>();
    const searchShelfKey = (ref: string) => {
      if (!ref) return undefined;
      const key = `online:${ref}`;
      if (seenSearchShelfKeys.has(key)) return undefined;
      seenSearchShelfKeys.add(key);
      return key;
    };

    return (
      <main className="@container scroll-pane flex-1 bg-[var(--bg-canvas)] py-6 pl-7 pr-5">
        {/* Filter Bar */}
        <div className="mb-5 flex flex-wrap items-center justify-between gap-3">
          <SlidingSegmentedControl
            layoutId="search-format-pill"
            variant="chips"
            value={formatFilter}
            onChange={onFormatChange}
            options={FORMATS.map((f) => ({
              id: f,
              label: f || "全部",
            }))}
            containerClassName="flex flex-wrap items-center gap-2"
            buttonClassName="rounded-[5px] px-3.5 py-1.5 text-sm font-semibold transition-colors"
          />

          <div className="flex items-center gap-2">
            <select
              value={langFilter}
              onChange={(e) => onLangChange(e.target.value)}
              className="h-9 rounded-[6px] border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3 text-sm font-medium text-[var(--text-primary)] outline-none"
            >
              {LANGUAGES.map((l) => (
                <option key={l.value} value={l.value}>
                  {l.label}
                </option>
              ))}
            </select>
            <select
              value={orderFilter}
              onChange={(e) => onOrderChange(e.target.value)}
              className="h-9 rounded-[6px] border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3 text-sm font-medium text-[var(--text-primary)] outline-none"
            >
              {ORDERS.map((o) => (
                <option key={o.value} value={o.value}>
                  {o.label}
                </option>
              ))}
            </select>
          </div>
        </div>

        <div className="mb-5 flex items-center justify-between gap-3">
          <h1 className="font-editorial text-2xl font-bold text-[var(--text-primary)]">
            搜索：{searchQuery}
          </h1>
          <div className="flex items-center gap-2">
            {onRefreshSearch && (
              <RefreshIconButton
                refreshing={searchFetching}
                label="刷新搜索结果"
                onClick={onRefreshSearch}
              />
            )}
            <ViewLayoutSwitcher viewLayout={viewLayout} onChange={onViewLayoutChange} />
          </div>
        </div>

        {searchError && (
          <div className="mb-5 rounded-[6px] border border-[var(--status-err)]/35 bg-[var(--status-err-soft)] px-4 py-3 text-[15px] font-medium text-[var(--status-err)]">
            {searchError}
          </div>
        )}

        {searching ? (
          <PageTurnLoader label="翻找书海…" />
        ) : searchBooks.length === 0 ? (
          <div className="py-6">
            <ScanningLoupeBooksVignette label="没有找到匹配书籍" />
          </div>
        ) : (
          <>
            <LayoutGroup id="shelf-view-search">
              {viewLayout === "list" ? (
                <div className="space-y-2.5">
                  {searchBooks.map((book, idx) => {
                    const ref = bookRef(book);
                    const matched = findMatchingLocalBook(book, localBooks, tasks);
                    const prog = findRunningOnlineProgress(book, tasks);
                    const opened = Boolean(ref && selectedOnlineRef === ref);
                    const coverId = searchCoverLayoutId(ref, idx);
                    const shelfKey = searchShelfKey(ref);
                    return (
                      <BookRow
                        key={ref || `${book.name}-${idx}`}
                        title={book.name}
                        subtitle={[book.authors?.join("、") || "未知作者", book.publisher, book.year]
                          .filter(Boolean)
                          .join(" · ")}
                        metaTags={[book.extension?.toUpperCase() || "", book.size || ""].filter(
                          Boolean,
                        )}
                        coverSrc={coverProxyUrl(book.cover, "zlib")}
                        authors={book.authors}
                        active={opened}
                        inLibrary={Boolean(matched)}
                        coverLayoutId={coverId}
                        shelfCoverKey={shelfKey}
                        isOpenedInDrawer={opened}
                        isCoverHidden={opened || (Boolean(shelfKey) && flyingCoverKey === shelfKey)}
                        onSelect={() => onSelectOnline(book)}
                        action={
                          <OnlineRowActionButton
                            matched={matched}
                            progress={prog}
                            onOpenBook={onOpenBook}
                            onQuickDownload={() => onQuickDownload(book)}
                          />
                        }
                      />
                    );
                  })}
                </div>
              ) : (
                <div className="grid grid-cols-2 gap-x-4 gap-y-6 @md:grid-cols-3 @xl:grid-cols-4 @4xl:grid-cols-5">
                  {searchBooks.map((book, idx) => {
                    const ref = bookRef(book);
                    const matched = findMatchingLocalBook(book, localBooks, tasks);
                    const prog = findRunningOnlineProgress(book, tasks);
                    const opened = Boolean(ref && selectedOnlineRef === ref);
                    const coverId = searchCoverLayoutId(ref, idx);
                    const shelfKey = searchShelfKey(ref);
                    return (
                      <BookCard
                        key={ref || `${book.name}-${idx}`}
                        title={book.name}
                        subtitle={[cleanAuthorName(book.authors?.[0]) || "未知作者", book.size]
                          .filter(Boolean)
                          .join(" · ")}
                        badge={book.extension?.toUpperCase()}
                        coverSrc={coverProxyUrl(book.cover, "zlib")}
                        authors={book.authors}
                        active={opened}
                        inLibrary={Boolean(matched)}
                        taskProgress={prog}
                        staggerIndex={idx}
                        coverLayoutId={coverId}
                        shelfCoverKey={shelfKey}
                        isOpenedInDrawer={opened}
                        isCoverHidden={opened || (Boolean(shelfKey) && flyingCoverKey === shelfKey)}
                        skipEntryAnimation={hasSwitchedLayoutRef.current}
                        onSelect={() => onSelectOnline(book)}
                        onPrimaryAction={() =>
                          matched ? onOpenBook(matched.path) : onQuickDownload(book)
                        }
                        primaryLabel={matched ? "打开阅读" : "下载"}
                        primaryKind={matched ? "open" : "download"}
                      />
                    );
                  })}
                </div>
              )}
            </LayoutGroup>

            {searchTotalPages > 1 && (
              <div className="mt-8 flex items-center justify-center gap-4">
                <button
                  type="button"
                  disabled={searchPage <= 1}
                  onClick={() => onSearchPage(searchPage - 1)}
                  className="inline-flex h-9 items-center gap-1.5 rounded-[6px] border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-4 text-sm font-semibold text-[var(--text-primary)] hover:bg-[var(--bg-hover)] disabled:opacity-40"
                >
                  <ChevronLeft className="h-4 w-4" />
                  上一页
                </button>
                <span className="font-ledger text-sm font-semibold text-[var(--text-secondary)]">
                  {searchPage} / {searchTotalPages}
                </span>
                <button
                  type="button"
                  disabled={searchPage >= searchTotalPages}
                  onClick={() => onSearchPage(searchPage + 1)}
                  className="inline-flex h-9 items-center gap-1.5 rounded-[6px] border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-4 text-sm font-semibold text-[var(--text-primary)] hover:bg-[var(--bg-hover)] disabled:opacity-40"
                >
                  下一页
                  <ChevronRight className="h-4 w-4" />
                </button>
              </div>
            )}
          </>
        )}
      </main>
    );
  }

  // 3. Cloud Favorites
  if (navMode === "favorites") {
    return (
      <main className="@container scroll-pane flex-1 bg-[var(--bg-canvas)] py-6 pl-7 pr-5">
        <div className="mb-5 flex items-center justify-between gap-3">
          <h1 className="font-editorial text-2xl font-bold text-[var(--text-primary)]">
            云端收藏
          </h1>
          <div className="flex items-center gap-2">
            {onRefreshFavorites && (
              <RefreshIconButton
                refreshing={favoritesLoading}
                label="刷新云端收藏"
                onClick={onRefreshFavorites}
              />
            )}
            <ViewLayoutSwitcher viewLayout={viewLayout} onChange={onViewLayoutChange} />
          </div>
        </div>
        <LayoutGroup id="shelf-view-favorites">
          <BookCollectionSection
            title="云端收藏"
            showHeader={false}
            books={favorites}
            localBooks={localBooks}
            tasks={tasks}
            loading={favoritesLoading}
            viewLayout={viewLayout}
            layoutScope="favorites"
            skipEntryAnimation={hasSwitchedLayoutRef.current}
            selectedOnlineRef={selectedOnlineRef}
            flyingCoverKey={flyingCoverKey}
            onSelectOnline={onSelectOnline}
            onQuickDownload={onQuickDownload}
            onOpenBook={onOpenBook}
          />
        </LayoutGroup>
      </main>
    );
  }

  // 4. Unified Transfers & Download History Page
  if (navMode === "transfers") {
    const runningTasks = tasks.filter(
      (t) => t.status === "running" || t.status === "queued",
    );
    const hasFinishedTasks = tasks.some(
      (t) => t.status !== "running" && t.status !== "queued",
    );
    const showActiveSection =
      transferTab === "active" || (transferTab === "all" && tasks.length > 0);
    const showHistorySection =
      transferTab === "history" || transferTab === "all";

    return (
      <main className="@container scroll-pane flex-1 bg-[var(--bg-canvas)] py-6 pl-7 pr-5">
        <div className="mb-5 flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-3">
            <h1 className="font-editorial text-2xl font-bold text-[var(--text-primary)]">
              下载记录
            </h1>
            {runningTasks.length > 0 && (
              <span className="font-ledger inline-flex items-center gap-1.5 rounded-[5px] bg-[var(--accent-soft)] px-2.5 py-1 text-xs font-semibold text-[var(--accent)]">
                <Loader2 className="h-3.5 w-3.5 animate-spin" />
                {runningTasks.length} 项进行中
              </span>
            )}
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <SlidingSegmentedControl
              layoutId="transfer-tab-pill"
              value={transferTab}
              onChange={setTransferTab}
              options={[
                { id: "all", label: "全部", count: null },
                {
                  id: "active",
                  label: "正在进行",
                  count: tasks.length > 0 ? tasks.length : null,
                },
                {
                  id: "history",
                  label: "下载历史",
                  count: historyItems.length > 0 ? historyItems.length : null,
                },
              ]}
            />

            {hasFinishedTasks && (
              <button
                type="button"
                onClick={onClearFinishedTasks}
                className="h-9 rounded-[6px] border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3.5 text-sm font-semibold text-[var(--text-secondary)] transition-colors hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
              >
                清空已完成
              </button>
            )}
            {onRefreshHistory && (
              <RefreshIconButton
                refreshing={historyLoading}
                label="刷新下载历史"
                onClick={onRefreshHistory}
              />
            )}
          </div>
        </div>

        <motion.div
          key={transferTab}
          initial={
            hasChangedTransferRef.current
              ? { opacity: 0, x: transferDirRef.current * 16 }
              : false
          }
          animate={{ opacity: 1, x: 0 }}
          transition={{ duration: 0.2, ease: DESKTOP_EASE }}
        >
        {/* Section A: Active & Recent Session Downloads */}
        {showActiveSection && (
          <section className={showHistorySection ? "mb-7" : ""}>
            {transferTab === "all" && (
              <div className="mb-3 flex items-center justify-between">
                <h2 className="text-[15px] font-semibold text-[var(--text-secondary)]">
                  本次任务 ({tasks.length})
                </h2>
              </div>
            )}

            {tasks.length === 0 ? (
              <div className="py-6">
                <SteamingTeaBooksVignette label="当前没有正在进行的任务" />
              </div>
            ) : (
              <div className="divide-y divide-[var(--border-subtle)] overflow-hidden rounded-[8px] border border-[var(--border-subtle)] bg-[var(--bg-surface)]">
                {tasks.map((t) => {
                  const isRunning =
                    t.status === "running" || t.status === "queued";
                  const kindLabel =
                    t.kind === "download"
                      ? "下载"
                      : t.kind === "weread" || t.kind === "download_weread"
                        ? "微信读书"
                        : "Kindle";

                  return (
                    <div
                      key={t.id}
                      className="flex flex-col gap-2.5 px-5 py-4 transition-colors hover:bg-[var(--bg-subtle)]/40"
                    >
                      <div className="flex items-center justify-between gap-4">
                        <div className="flex min-w-0 flex-1 items-start gap-3">
                          <div className="mt-0.5 shrink-0">
                            {isRunning ? (
                              <Loader2 className="h-4.5 w-4.5 animate-spin text-[var(--accent)]" />
                            ) : t.status === "completed" ? (
                              <CheckCircle2 className="h-4.5 w-4.5 text-[var(--status-ok)]" />
                            ) : (
                              <XCircle className="h-4.5 w-4.5 text-[var(--status-err)]" />
                            )}
                          </div>
                          <div className="min-w-0 flex-1">
                            <div className="flex items-center gap-2">
                              <span className="font-editorial truncate text-[15.5px] font-bold text-[var(--text-primary)]">
                                {t.title}
                              </span>
                              <span className="font-ledger shrink-0 rounded-[4px] bg-[var(--bg-subtle)] px-2 py-0.5 text-xs font-medium text-[var(--text-secondary)]">
                                {kindLabel}
                              </span>
                            </div>
                            <div className="mt-0.5 flex flex-wrap items-center gap-x-2 text-sm text-[var(--text-secondary)]">
                              <span>{t.stage_text || t.status}</span>
                              {t.total > 0 && (
                                <span className="font-ledger text-xs text-[var(--text-muted)]">
                                  · {formatBytes(t.written)} / {formatBytes(t.total)}
                                </span>
                              )}
                            </div>
                            {t.error && (
                              <div className="mt-1 text-sm text-[var(--status-err)]">
                                {t.error}
                              </div>
                            )}
                          </div>
                        </div>

                        <div className="flex shrink-0 items-center gap-2">
                          {isRunning && (
                            <>
                              <span className="font-ledger text-sm font-semibold text-[var(--accent)]">
                                {t.percent.toFixed(0)}%
                              </span>
                              <button
                                type="button"
                                onClick={() => bridge.cancelTask(t.id)}
                                className="h-9 rounded-[6px] border border-[var(--border-subtle)] bg-[var(--bg-subtle)] px-3 text-sm font-semibold text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--status-err)]"
                              >
                                取消
                              </button>
                            </>
                          )}
                          {t.status === "completed" && t.file_path && (
                            <>
                              <button
                                type="button"
                                onClick={() => t.file_path && onOpenBook(t.file_path)}
                                className="inline-flex h-9 items-center gap-1.5 rounded-[6px] bg-[var(--cta-bg)] px-3.5 text-sm font-semibold text-[var(--cta-fg)] hover:opacity-90"
                              >
                                <ExternalLink className="h-4 w-4" />
                                打开阅读
                              </button>
                              <button
                                type="button"
                                onClick={() => t.file_path && bridge.revealInFinder(t.file_path)}
                                className="inline-flex h-9 items-center gap-1.5 rounded-[6px] border border-[var(--border-subtle)] bg-[var(--bg-subtle)] px-3 text-sm font-semibold text-[var(--text-primary)] hover:bg-[var(--bg-hover)]"
                              >
                                <FolderOpen className="h-4 w-4" />
                                定位
                              </button>
                            </>
                          )}
                        </div>
                      </div>

                      {isRunning && (
                        <div className="h-1.5 w-full overflow-hidden rounded-full bg-[var(--bg-subtle)]">
                          <div
                            className="h-full rounded-full bg-[var(--accent)] transition-all duration-200"
                            style={{
                              width: `${Math.max(4, Math.min(100, t.percent))}%`,
                            }}
                          />
                        </div>
                      )}
                    </div>
                  );
                })}
              </div>
            )}
          </section>
        )}

        {/* Section B: Cloud Download History (Clickable Rows + Provenance Aware) */}
        {showHistorySection && (
          <section>
            {transferTab === "all" && tasks.length > 0 && (
              <div className="mb-3 flex items-center justify-between">
                <h2 className="text-[15px] font-semibold text-[var(--text-secondary)]">
                  下载历史 ({historyItems.length})
                </h2>
              </div>
            )}

            {historyLoading && historyItems.length === 0 ? (
              <PageTurnLoader label="正在读取下载历史…" />
            ) : historyItems.length === 0 ? (
              <div className="py-6">
                <SteamingTeaBooksVignette label="暂无下载历史" />
              </div>
            ) : (
              <div className="divide-y divide-[var(--border-subtle)] overflow-hidden rounded-[8px] border border-[var(--border-subtle)] bg-[var(--bg-surface)]">
                {historyItems.map((item, idx) => {
                  const asBook = historyItemToZLibBook(item);
                  const ref = bookRef(asBook);
                  const matched = findMatchingLocalBook(asBook, localBooks, tasks);
                  const prog = findRunningOnlineProgress(asBook, tasks);
                  const active = Boolean(ref && selectedOnlineRef === ref);

                  return (
                    <div
                      key={`${item.id}-${item.date}-${idx}`}
                      onClick={() => {
                        if (item.id) onSelectOnline(asBook);
                      }}
                      className={`flex items-center justify-between gap-4 px-5 py-3.5 transition-colors ${
                        item.id ? "cursor-pointer" : ""
                      } ${
                        active
                          ? "bg-[var(--accent-soft)]"
                          : "hover:bg-[var(--bg-subtle)]/60"
                      }`}
                    >
                      <div className="min-w-0 flex-1">
                        <div className="flex items-center gap-2">
                          <span
                            className={`font-editorial truncate text-[15.5px] font-bold ${
                              active ? "text-[var(--accent)]" : "text-[var(--text-primary)]"
                            }`}
                          >
                            {item.name}
                          </span>
                          {matched && (
                            <span className="ex-libris-stamp font-ledger inline-flex shrink-0 items-center rounded-[4px] px-1.5 py-0.5 text-[11px] font-semibold">
                              已入库
                            </span>
                          )}
                        </div>
                        <div className="mt-0.5 truncate text-sm text-[var(--text-secondary)]">
                          {[item.authors?.join("、"), item.extension?.toUpperCase(), item.size, item.date]
                            .filter(Boolean)
                            .join(" · ")}
                        </div>
                      </div>

                      <div
                        className="flex shrink-0 items-center gap-2"
                        onClick={(e) => e.stopPropagation()}
                      >
                        {item.id && (
                          <OnlineRowActionButton
                            matched={matched}
                            progress={prog}
                            onOpenBook={onOpenBook}
                            onQuickDownload={() => onQuickDownload(asBook)}
                          />
                        )}
                        <button
                          type="button"
                          onClick={() => onDeleteHistory(item)}
                          className="flex h-9 w-9 items-center justify-center rounded-[6px] text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--status-err)]"
                        >
                          <Trash2 className="h-4 w-4" />
                        </button>
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </section>
        )}
        </motion.div>
      </main>
    );
  }

  // 5. Default Discover Shelves ("今日展台" + "为你推荐" + "热门排行")
  const spotlightFromRec = discoverFilter === "all" && dedupedRecommended.length > 0;
  const spotlightBook =
    discoverFilter === "all"
      ? (dedupedRecommended[0] ?? dedupedPopular[0] ?? null)
      : null;
  const gridRecommended = spotlightFromRec
    ? dedupedRecommended.slice(1)
    : dedupedRecommended;
  const gridPopular =
    discoverFilter === "all" && !spotlightFromRec && spotlightBook
      ? dedupedPopular.slice(1)
      : dedupedPopular;

  return (
    <main
      ref={discoverScrollRef}
      className="@container scroll-pane flex-1 bg-[var(--bg-canvas)] py-6 pl-7 pr-5"
    >
      <div className="mb-5 flex flex-wrap items-center justify-between gap-3">
        <h1 className="font-editorial text-2xl font-bold text-[var(--text-primary)]">
          精选书架
        </h1>
        <div className="flex items-center gap-2">
          <SlidingSegmentedControl
            layoutId="discover-filter-pill"
            value={discoverFilter}
            onChange={onDiscoverFilterChange}
            options={[
              { id: "all", label: "全部" },
              { id: "recommended", label: "为你推荐" },
              { id: "popular", label: "热门排行" },
            ]}
          />
          {onRefreshDiscover && (
            <RefreshIconButton
              refreshing={feedLoading}
              label="刷新精选书架"
              onClick={onRefreshDiscover}
            />
          )}
          <ViewLayoutSwitcher viewLayout={viewLayout} onChange={onViewLayoutChange} />
        </div>
      </div>

      <LayoutGroup
        key={`shelf-view-discover-${discoverFilter}`}
        id={`shelf-view-discover-${discoverFilter}`}
      >
        <motion.div
          key={discoverFilter}
          initial={
            hasChangedDiscoverRef.current
              ? { opacity: 0, x: discoverDirRef.current * 18 }
              : false
          }
          animate={{ opacity: 1, x: 0 }}
          transition={{ duration: 0.22, ease: DESKTOP_EASE }}
          className={discoverFilter === "all" ? "space-y-8" : ""}
        >
          {spotlightBook && (
            <BookstoreSpotlightCard
              book={spotlightBook}
              localBooks={localBooks}
              tasks={tasks}
              selectedOnlineRef={selectedOnlineRef}
              flyingCoverKey={flyingCoverKey}
              onSelect={() => onSelectOnline(spotlightBook)}
              onQuickDownload={() => onQuickDownload(spotlightBook)}
              onOpenBook={onOpenBook}
            />
          )}

          {(discoverFilter === "all" || discoverFilter === "recommended") && (
            <BookCollectionSection
              title="为你推荐"
              showHeader={discoverFilter === "all"}
              books={gridRecommended}
              visibleLimit={visibleRecommendedCount}
              infiniteScroll={discoverFilter !== "all"}
              scrollRootRef={discoverScrollRef}
              onLoadMore={handleLoadMoreRecommended}
              onViewAll={
                discoverFilter === "all" && gridRecommended.length > visibleRecommendedCount
                  ? () => onDiscoverFilterChange("recommended")
                  : undefined
              }
              localBooks={localBooks}
              tasks={tasks}
              loading={feedLoading}
              viewLayout={viewLayout}
              layoutScope={`discover-${discoverFilter}`}
              enableLayoutMorph={true}
              skipEntryAnimation={hasSwitchedLayoutRef.current}
              selectedOnlineRef={selectedOnlineRef}
              flyingCoverKey={flyingCoverKey}
              onSelectOnline={onSelectOnline}
              onQuickDownload={onQuickDownload}
              onOpenBook={onOpenBook}
            />
          )}
          {(discoverFilter === "all" || discoverFilter === "popular") && (
            <BookCollectionSection
              title="热门排行"
              showHeader={discoverFilter === "all"}
              books={gridPopular}
              visibleLimit={visiblePopularCount}
              infiniteScroll={discoverFilter !== "all"}
              scrollRootRef={discoverScrollRef}
              onLoadMore={handleLoadMorePopular}
              onViewAll={
                discoverFilter === "all" && gridPopular.length > visiblePopularCount
                  ? () => onDiscoverFilterChange("popular")
                  : undefined
              }
              localBooks={localBooks}
              tasks={tasks}
              loading={feedLoading}
              viewLayout={viewLayout}
              layoutScope={`discover-${discoverFilter}`}
              enableLayoutMorph={discoverFilter === "popular"}
              skipEntryAnimation={hasSwitchedLayoutRef.current}
              selectedOnlineRef={selectedOnlineRef}
              flyingCoverKey={flyingCoverKey}
              onSelectOnline={onSelectOnline}
              onQuickDownload={onQuickDownload}
              onOpenBook={onOpenBook}
            />
          )}
        </motion.div>
      </LayoutGroup>
    </main>
  );
}

function BookstoreSpotlightCard({
  book,
  localBooks,
  tasks,
  selectedOnlineRef,
  flyingCoverKey,
  onSelect,
  onQuickDownload,
  onOpenBook,
}: {
  book: ZLibBook;
  localBooks: LocalBook[];
  tasks: TransferTask[];
  selectedOnlineRef?: string;
  flyingCoverKey?: string;
  onSelect: () => void;
  onQuickDownload: () => void;
  onOpenBook: (path: string) => void;
}) {
  const ref = bookRef(book);
  const shelfKey = ref ? `online:${ref}` : undefined;
  const opened = Boolean(ref && selectedOnlineRef === ref);
  const hideCover = opened || (Boolean(shelfKey) && flyingCoverKey === shelfKey);

  const detailQuery = useQuery({
    queryKey: queryKeys.bookDetail(ref),
    queryFn: () => bridge.getBookDetail(ref),
    enabled: Boolean(ref),
    staleTime: 60 * 60 * 1000,
  });

  const hydrated = detailQuery.data?.id
    ? {
        ...book,
        ...detailQuery.data,
        cover: detailQuery.data.cover || book.cover,
        authors:
          detailQuery.data.authors && detailQuery.data.authors.length > 0
            ? detailQuery.data.authors
            : book.authors,
      }
    : book;

  const matched = findMatchingLocalBook(hydrated, localBooks, tasks);
  const prog = findRunningOnlineProgress(hydrated, tasks);
  const isRunning = prog?.status === "running" || prog?.status === "queued";
  const excerpt = formatBookDescription(hydrated.description);
  const coverSrc = coverProxyUrl(hydrated.cover, "zlib");
  const metaParts = [
    cleanAuthorName(hydrated.authors?.[0]) || "未知作者",
    hydrated.publisher,
    hydrated.year,
    hydrated.extension?.toUpperCase(),
  ].filter(Boolean);

  return (
    <section
      onClick={onSelect}
      className="group cursor-pointer rounded-[8px] border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-5 transition-colors hover:border-[var(--border-strong)]"
    >
      <div className="flex flex-col gap-5 sm:flex-row sm:items-center">
        <div
          data-shelf-cover={shelfKey}
          className="book-3d-wrap relative mx-auto aspect-[5/7] w-28 shrink-0 sm:mx-0 sm:w-32"
        >
          {!hideCover && <div className="book-page-edge" />}
          <div
            className={`book-3d-cover absolute inset-0 overflow-hidden rounded-[4px] ${
              hideCover ? "!transform-none !transition-none" : ""
            }`}
          >
            <BookCover
              eager
              src={coverSrc}
              title={hydrated.name}
              authors={hydrated.authors}
              className="h-full w-full"
            />
            {hideCover && (
              <BookFrostedDoorSlot
                src={coverSrc}
                title={hydrated.name}
                variant="card"
                className="absolute inset-0 z-10"
              />
            )}
          </div>
        </div>

        <div className="flex min-w-0 flex-1 flex-col justify-between">
          <div>
            <div className="flex flex-wrap items-center gap-2">
              <span className="font-ledger text-[11px] font-semibold tracking-[0.16em] uppercase text-[var(--accent)]">
                今日展台 · FEATURED VOLUME
              </span>
              {matched && (
                <span className="ex-libris-stamp font-ledger inline-flex items-center rounded-[4px] px-1.5 py-0.5 text-[11px] font-semibold">
                  已入库
                </span>
              )}
            </div>

            <h2 className="font-editorial mt-2 line-clamp-2 text-xl leading-snug font-bold text-[var(--text-primary)] sm:text-[22px]">
              {hydrated.name}
            </h2>

            <div className="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-1 text-sm text-[var(--text-secondary)]">
              <span>{metaParts.join(" · ")}</span>
            </div>

            {excerpt ? (
              <p className="mt-3 line-clamp-2 text-sm leading-relaxed text-[var(--text-secondary)]">
                {excerpt}
              </p>
            ) : detailQuery.isFetching ? (
              <div className="mt-3 space-y-1.5">
                <div className="h-3.5 w-11/12 animate-pulse rounded bg-[var(--bg-subtle)]" />
                <div className="h-3.5 w-3/4 animate-pulse rounded bg-[var(--bg-subtle)]" />
              </div>
            ) : (
              <p className="mt-3 text-sm text-[var(--text-muted)]">
                点击展开完整藏书卡，查看出版详情或收入本地书架。
              </p>
            )}
          </div>

          <div
            className="mt-4 flex flex-wrap items-center gap-2.5"
            onClick={(e) => e.stopPropagation()}
          >
            <button
              type="button"
              onClick={onSelect}
              className="inline-flex h-9 items-center gap-1.5 rounded-[6px] border border-[var(--border-subtle)] bg-[var(--bg-canvas)] px-3.5 text-sm font-semibold text-[var(--text-primary)] transition-colors hover:bg-[var(--bg-hover)]"
            >
              查看藏书卡
            </button>

            {isRunning ? (
              <span className="font-ledger inline-flex h-9 items-center gap-1.5 rounded-[6px] bg-[var(--accent-soft)] px-3.5 text-xs font-semibold text-[var(--accent)]">
                <Loader2 className="h-3.5 w-3.5 animate-spin" />
                {prog?.label || "下载中"} {Math.round(prog?.percent || 0)}%
              </span>
            ) : matched ? (
              <button
                type="button"
                onClick={() => onOpenBook(matched.path)}
                className="inline-flex h-9 items-center gap-1.5 rounded-[6px] bg-[var(--cta-bg)] px-4 text-sm font-semibold text-[var(--cta-fg)] transition-colors hover:bg-[var(--cta-hover)]"
              >
                <ExternalLink className="h-4 w-4" />
                打开阅读
              </button>
            ) : (
              <button
                type="button"
                onClick={onQuickDownload}
                className="inline-flex h-9 items-center gap-1.5 rounded-[6px] bg-[var(--cta-bg)] px-4 text-sm font-semibold text-[var(--cta-fg)] transition-colors hover:bg-[var(--cta-hover)]"
              >
                <AnimDownloadBookIcon className="h-4 w-4" />
                下载
              </button>
            )}
          </div>
        </div>
      </div>
    </section>
  );
}

function RefreshIconButton({
  refreshing,
  label,
  onClick,
}: {
  refreshing?: boolean;
  label: string;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      title={label}
      aria-label={label}
      disabled={refreshing}
      onClick={onClick}
      className="flex h-9 w-9 items-center justify-center rounded-[6px] border border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-muted)] transition-colors hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)] disabled:opacity-60"
    >
      <RefreshCw className={`h-4 w-4 ${refreshing ? "animate-spin text-[var(--accent)]" : ""}`} />
    </button>
  );
}

function ViewLayoutSwitcher({
  viewLayout,
  onChange,
}: {
  viewLayout: "grid" | "list";
  onChange: (layout: "grid" | "list") => void;
}) {
  return (
    <SlidingSegmentedControl
      layoutId="view-layout-pill"
      variant="subtle"
      value={viewLayout}
      onChange={onChange}
      options={[
        {
          id: "grid",
          label: <LayoutGrid className="h-4 w-4" />,
          title: "卡片视图",
          ariaLabel: "卡片视图",
        },
        {
          id: "list",
          label: <List className="h-4 w-4" />,
          title: "列表视图",
          ariaLabel: "列表视图",
        },
      ]}
      containerClassName="flex items-center gap-0.5 rounded-[6px] border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-1"
      buttonClassName="flex h-7 w-8 items-center justify-center rounded-[4px] transition-colors"
    />
  );
}

function BookCollectionSection({
  title,
  showHeader = true,
  books,
  visibleLimit,
  infiniteScroll = false,
  scrollRootRef,
  onLoadMore,
  onViewAll,
  localBooks,
  tasks,
  loading,
  viewLayout,
  layoutScope = "section",
  enableLayoutMorph = true,
  skipEntryAnimation = false,
  selectedOnlineRef,
  flyingCoverKey,
  onSelectOnline,
  onQuickDownload,
  onOpenBook,
}: {
  title: string;
  showHeader?: boolean;
  books: ZLibBook[];
  visibleLimit?: number;
  infiniteScroll?: boolean;
  scrollRootRef?: React.RefObject<HTMLElement | null>;
  onLoadMore?: () => void;
  onViewAll?: () => void;
  localBooks: LocalBook[];
  tasks: TransferTask[];
  loading: boolean;
  viewLayout: "grid" | "list";
  layoutScope?: string;
  enableLayoutMorph?: boolean;
  skipEntryAnimation?: boolean;
  selectedOnlineRef?: string;
  flyingCoverKey?: string;
  onSelectOnline: (b: ZLibBook) => void;
  onQuickDownload: (b: ZLibBook) => void;
  onOpenBook: (path: string) => void;
}) {
  const sentinelRef = useRef<HTMLDivElement>(null);
  const shownBooks =
    visibleLimit && visibleLimit > 0 ? books.slice(0, visibleLimit) : books;
  const remainingCount = Math.max(0, books.length - shownBooks.length);
  const seenSectionRefs = new Set<string>();
  const sectionCoverLayoutId = (ref: string, idx: number) => {
    if (
      !enableLayoutMorph ||
      !ref ||
      idx >= MAX_LAYOUT_MORPH_ITEMS ||
      seenSectionRefs.has(ref)
    ) {
      return undefined;
    }
    seenSectionRefs.add(ref);
    return bookCoverLayoutId("online", `${layoutScope}:${ref}`);
  };
  const seenShelfKeys = new Set<string>();
  const sectionShelfKey = (ref: string) => {
    if (!ref) return undefined;
    const key = `online:${ref}`;
    if (seenShelfKeys.has(key)) return undefined;
    seenShelfKeys.add(key);
    return key;
  };

  useEffect(() => {
    if (!infiniteScroll || remainingCount <= 0 || !onLoadMore) return;
    const el = sentinelRef.current;
    if (!el) return;
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting)) {
          onLoadMore();
        }
      },
      {
        root: scrollRootRef?.current ?? null,
        rootMargin: "0px 0px 320px 0px",
      },
    );
    observer.observe(el);
    return () => observer.disconnect();
  }, [infiniteScroll, remainingCount, onLoadMore, scrollRootRef, shownBooks.length]);

  return (
    <section className="space-y-3.5">
      {showHeader && (
        <div className="flex items-center justify-between gap-3">
          <h2 className="font-editorial text-xl font-bold text-[var(--text-primary)]">{title}</h2>
          {onViewAll && (
            <button
              type="button"
              onClick={onViewAll}
              className="text-sm font-medium text-[var(--text-secondary)] transition-colors hover:text-[var(--text-primary)]"
            >
              查看全部 ({books.length})
            </button>
          )}
        </div>
      )}
      {loading && books.length === 0 ? (
        <PageTurnLoader label={`正在整理${title}…`} />
      ) : books.length === 0 ? (
        <div className="py-6">
          <SteamingTeaBooksVignette label="书架暂无书籍" />
        </div>
      ) : viewLayout === "list" ? (
        <div className="space-y-2.5">
          {shownBooks.map((book, idx) => {
            const ref = bookRef(book);
            const matched = findMatchingLocalBook(book, localBooks, tasks);
            const prog = findRunningOnlineProgress(book, tasks);
            const opened = Boolean(ref && selectedOnlineRef === ref);
            const coverId = sectionCoverLayoutId(ref, idx);
            const shelfKey = sectionShelfKey(ref);
            return (
              <BookRow
                key={ref || `${title}-${idx}`}
                title={book.name}
                subtitle={[book.authors?.join("、") || "未知作者", book.publisher, book.year]
                  .filter(Boolean)
                  .join(" · ")}
                metaTags={[book.extension?.toUpperCase() || "", book.size || ""].filter(Boolean)}
                coverSrc={coverProxyUrl(book.cover, "zlib")}
                authors={book.authors}
                active={opened}
                inLibrary={Boolean(matched)}
                coverLayoutId={coverId}
                shelfCoverKey={shelfKey}
                isOpenedInDrawer={opened}
                isCoverHidden={opened || (Boolean(shelfKey) && flyingCoverKey === shelfKey)}
                onSelect={() => onSelectOnline(book)}
                action={
                  <OnlineRowActionButton
                    matched={matched}
                    progress={prog}
                    onOpenBook={onOpenBook}
                    onQuickDownload={() => onQuickDownload(book)}
                  />
                }
              />
            );
          })}
        </div>
      ) : (
        <div className="grid grid-cols-2 gap-x-4 gap-y-5 @md:grid-cols-3 @xl:grid-cols-4 @4xl:grid-cols-5">
          {shownBooks.map((book, idx) => {
            const ref = bookRef(book);
            const matched = findMatchingLocalBook(book, localBooks, tasks);
            const prog = findRunningOnlineProgress(book, tasks);
            const opened = Boolean(ref && selectedOnlineRef === ref);
            const coverId = sectionCoverLayoutId(ref, idx);
            const shelfKey = sectionShelfKey(ref);
            return (
              <BookCard
                key={ref || `${title}-${idx}`}
                title={book.name}
                subtitle={cleanAuthorName(book.authors?.[0]) || "未知作者"}
                badge={book.extension?.toUpperCase()}
                coverSrc={coverProxyUrl(book.cover, "zlib")}
                authors={book.authors}
                active={opened}
                inLibrary={Boolean(matched)}
                taskProgress={prog}
                staggerIndex={idx}
                coverLayoutId={coverId}
                shelfCoverKey={shelfKey}
                isOpenedInDrawer={opened}
                isCoverHidden={opened || (Boolean(shelfKey) && flyingCoverKey === shelfKey)}
                skipEntryAnimation={skipEntryAnimation}
                onSelect={() => onSelectOnline(book)}
                onPrimaryAction={() =>
                  matched ? onOpenBook(matched.path) : onQuickDownload(book)
                }
                primaryLabel={matched ? "打开阅读" : "下载"}
                primaryKind={matched ? "open" : "download"}
              />
            );
          })}
        </div>
      )}

      {infiniteScroll ? (
        remainingCount > 0 ? (
          <div
            ref={sentinelRef}
            onClick={onLoadMore}
            className="flex cursor-pointer items-center justify-center gap-2 py-4 text-sm text-[var(--text-muted)]"
          >
            <Loader2 className="h-4 w-4 animate-spin text-[var(--accent)]" />
            <span>
              正在加载更多 ({shownBooks.length}/{books.length})
            </span>
          </div>
        ) : books.length > TAB_INITIAL_COUNT ? (
          <div className="py-3 text-center text-sm text-[var(--text-muted)]">
            已显示全部 {books.length} 本
          </div>
        ) : null
      ) : (
        remainingCount > 0 &&
        onLoadMore && (
          <div className="flex justify-center pt-1">
            <button
              type="button"
              onClick={onLoadMore}
              className="inline-flex h-9 items-center gap-1.5 rounded-[6px] border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-4 text-sm font-semibold text-[var(--text-primary)] transition-colors hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)]"
            >
              <ChevronDown className="h-4 w-4 text-[var(--text-muted)]" />
              <span>继续加载</span>
              <span className="font-ledger text-xs font-normal text-[var(--text-muted)]">
                ({shownBooks.length}/{books.length})
              </span>
            </button>
          </div>
        )
      )}
    </section>
  );
}

function OnlineRowActionButton({
  matched,
  progress,
  onOpenBook,
  onQuickDownload,
}: {
  matched?: LocalBook;
  progress?: InlineTaskProgress;
  onOpenBook: (path: string) => void;
  onQuickDownload: () => void;
}) {
  if (progress?.status === "running" || progress?.status === "queued") {
    return (
      <div className="font-ledger inline-flex h-9 items-center gap-1.5 rounded-[6px] bg-[var(--accent-soft)] px-3.5 text-xs font-semibold text-[var(--accent)]">
        <Loader2 className="h-3.5 w-3.5 animate-spin" />
        <span>{Math.round(progress.percent)}%</span>
      </div>
    );
  }
  if (matched) {
    return (
      <button
        type="button"
        onClick={() => onOpenBook(matched.path)}
        className="inline-flex h-9 items-center gap-1.5 rounded-[6px] border border-[var(--border-subtle)] bg-[var(--bg-subtle)] px-3.5 text-sm font-semibold text-[var(--text-primary)] hover:bg-[var(--bg-hover)]"
      >
        <ExternalLink className="h-4 w-4 text-[var(--accent)]" />
        打开阅读
      </button>
    );
  }
  return (
    <button
      type="button"
      onClick={onQuickDownload}
      className="inline-flex h-9 items-center gap-1.5 rounded-[6px] bg-[var(--cta-bg)] px-3.5 text-sm font-semibold text-[var(--cta-fg)] hover:bg-[var(--cta-hover)]"
    >
      <AnimDownloadBookIcon className="h-4 w-4" />
      下载
    </button>
  );
}
