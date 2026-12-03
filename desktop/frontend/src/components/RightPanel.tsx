import { useEffect, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { AnimatePresence, motion } from "motion/react";
import {
  Check,
  ExternalLink,
  FolderOpen,
  Loader2,
  Smartphone,
  Trash2,
  X,
} from "lucide-react";
import {
  bookRef,
  bridge,
  coverProxyUrl,
  findMatchingLocalBook,
  formatBytes,
  localCoverUrl,
} from "../lib/bridge";
import { DESKTOP_EASE } from "../lib/motion";
import { queryKeys } from "../lib/queryClient";
import type { LocalBook, TransferTask, ZLibBook } from "../types";
import {
  AnimDownloadBookIcon,
  AnimPaperPlaneIcon,
  AnimQuillIcon,
} from "./AnimatedBookIcons";
import { BookCover } from "./BookCard";

export type RightPanelMode =
  | { kind: "online"; book: ZLibBook }
  | { kind: "local"; book: LocalBook }
  | null;

function formatBookDescription(raw?: string): string {
  if (!raw) return "";
  return raw
    .replace(/<br\s*\/?>/gi, "\n")
    .replace(/<\/(p|div|li)>/gi, "\n")
    .replace(/<[^>]+>/g, "")
    .replace(/&nbsp;/gi, " ")
    .replace(/&amp;/gi, "&")
    .replace(/&lt;/gi, "<")
    .replace(/&gt;/gi, ">")
    .replace(/&quot;/gi, '"')
    .replace(/&#39;/gi, "'")
    .replace(/\r\n/g, "\n")
    .replace(/\n{3,}/g, "\n\n")
    .trim();
}

interface RightPanelProps {
  mode: RightPanelMode;
  hiddenCoverKey?: string;
  localBooks: LocalBook[];
  tasks: TransferTask[];
  onClose: () => void;
  onSearchAuthor: (author: string) => void;
  onDownloadOnline: (book: ZLibBook, afterAction: "" | "weread" | "kindle") => void;
  onSendLocalWeRead: (path: string) => void;
  onSendLocalKindle: (path: string) => void;
  onOpenBook: (path: string) => void;
  onOpenScraper: (book: LocalBook) => void;
  onDeleteLocal: (book: LocalBook) => void;
}

function mergeBookDetail(base: ZLibBook, full?: ZLibBook | null): ZLibBook {
  if (!full?.id) return base;
  return {
    ...base,
    ...full,
    cover: full.cover || base.cover,
    authors: full.authors && full.authors.length > 0 ? full.authors : base.authors,
    extension: full.extension || base.extension,
    size: full.size || base.size,
    year: full.year || base.year,
  };
}

export function RightPanel({
  mode,
  hiddenCoverKey,
  localBooks,
  tasks,
  onClose,
  onSearchAuthor,
  onDownloadOnline,
  onSendLocalWeRead,
  onSendLocalKindle,
  onOpenBook,
  onOpenScraper,
  onDeleteLocal,
}: RightPanelProps) {
  const [confirmDeletePath, setConfirmDeletePath] = useState<string | null>(null);
  const scrollRef = useRef<HTMLDivElement>(null);
  const closeBtnRef = useRef<HTMLButtonElement>(null);
  const wasOpenRef = useRef(false);

  const inspectorKey = !mode
    ? ""
    : mode.kind === "online"
      ? `online-${bookRef(mode.book)}`
      : `local-${mode.book.path}`;

  useEffect(() => {
    setConfirmDeletePath(null);
    if (scrollRef.current) {
      scrollRef.current.scrollTop = 0;
    }
  }, [inspectorKey]);

  // Focus close button on initial open (null -> non-null)
  useEffect(() => {
    const isOpen = Boolean(mode);
    if (isOpen && !wasOpenRef.current) {
      requestAnimationFrame(() => {
        closeBtnRef.current?.focus({ preventScroll: true });
      });
    }
    wasOpenRef.current = isOpen;
  }, [mode]);

  const targetRef = mode?.kind === "online" ? bookRef(mode.book) : "";
  const detailQuery = useQuery({
    queryKey: queryKeys.bookDetail(targetRef),
    queryFn: () => bridge.getBookDetail(targetRef),
    enabled: Boolean(mode?.kind === "online" && targetRef),
    staleTime: 60 * 60 * 1000, // 1 hour
  });

  const detailBook =
    mode?.kind === "online" ? mergeBookDetail(mode.book, detailQuery.data) : null;
  const loadingDetail = detailQuery.isFetching && !detailQuery.data;

  const findOnlineTask = (ref: string, kinds: TransferTask["kind"][]) =>
    ref ? tasks.find((t) => t.book_ref === ref && kinds.includes(t.kind)) : undefined;

  const findLocalTask = (path: string, kinds: TransferTask["kind"][]) =>
    tasks.find(
      (t) => (t.source_path === path || t.file_path === path) && kinds.includes(t.kind),
    );

  const matchedLocal =
    mode?.kind === "online" && detailBook
      ? findMatchingLocalBook(detailBook, localBooks, tasks)
      : undefined;

  const onlineRef = detailBook ? bookRef(detailBook) : "";
  const onlineDesc = formatBookDescription(detailBook?.description);
  const localDesc = mode?.kind === "local" ? formatBookDescription(mode.book.description) : "";
  const onlineISBN = detailBook?.isbn_13 || detailBook?.isbn_10 || detailBook?.isbn || "";
  const hasOnlineMeta = Boolean(
    detailBook && (detailBook.publisher || onlineISBN || detailBook.language || detailBook.pages),
  );
  const onlineDownloadTask = findOnlineTask(onlineRef, ["download"]);
  const onlineWeReadTask = matchedLocal
    ? findLocalTask(matchedLocal.path, ["weread", "download_weread"])
    : findOnlineTask(onlineRef, ["download_weread"]);
  const onlineKindleTask = matchedLocal
    ? findLocalTask(matchedLocal.path, ["kindle", "download_kindle"])
    : findOnlineTask(onlineRef, ["download_kindle"]);

  const localWeReadTask =
    mode?.kind === "local" ? findLocalTask(mode.book.path, ["weread", "download_weread"]) : undefined;
  const localKindleTask =
    mode?.kind === "local" ? findLocalTask(mode.book.path, ["kindle", "download_kindle"]) : undefined;

  const coverKey = !mode
    ? ""
    : mode.kind === "online"
      ? targetRef
        ? `online:${targetRef}`
        : ""
      : `local:${mode.book.path}`;
  const isCoverHidden = Boolean(coverKey && hiddenCoverKey === coverKey);

  return (
    <AnimatePresence>
      {mode && (
        <div
          key="right-panel-root"
          className="absolute inset-0 z-30 flex justify-end"
          aria-modal="true"
          role="dialog"
          aria-label={mode.kind === "online" ? "书籍详情" : "本地书籍"}
        >
          {/* Subtle non-jarring backdrop over the untouched shelf grid */}
          <motion.div
            key="right-panel-backdrop"
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            transition={{ duration: 0.18, ease: "easeOut" }}
            onClick={onClose}
            className="absolute inset-0 bg-black/18 dark:bg-black/42"
          />

          {/* Floating Right Overlay Drawer (anchored at x:0 for 0.0px cover flight alignment) */}
          <motion.aside
            key="right-panel-aside"
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{
              opacity: 0,
              transition: { duration: 0.16, ease: DESKTOP_EASE },
            }}
            transition={{ duration: 0.18, ease: DESKTOP_EASE }}
            className="relative z-10 flex h-full w-[400px] max-w-[92%] shrink-0 flex-col border-l border-[var(--border-subtle)] bg-[var(--bg-surface)] shadow-2xl"
          >
            {mode.kind === "online" && detailBook ? (
              <>
                <div className="flex shrink-0 items-center justify-between border-b border-[var(--border-subtle)] px-5 py-4">
                  <div className="flex items-center gap-2">
                    <h2 className="text-base font-bold text-[var(--text-primary)]">书籍详情</h2>
                    {loadingDetail && <Loader2 className="h-4 w-4 animate-spin text-[var(--accent)]" />}
                  </div>
                  <button
                    ref={closeBtnRef}
                    type="button"
                    aria-label="关闭"
                    onClick={onClose}
                    className="flex h-8 w-8 items-center justify-center rounded-lg text-[var(--text-muted)] hover:bg-[var(--bg-subtle)] hover:text-[var(--text-primary)]"
                  >
                    <X className="h-4 w-4" />
                  </button>
                </div>

                <div
                  ref={scrollRef}
                  className="scroll-pane flex-1 space-y-5 py-5 pl-5 pr-3"
                >
                  <div
                    data-drawer-cover={coverKey || undefined}
                    className={`mx-auto aspect-[5/7] w-44 ${
                      isCoverHidden ? "opacity-0" : "opacity-100"
                    }`}
                  >
                    <BookCover
                      eager
                      src={coverProxyUrl(detailBook.cover, "zlib")}
                      title={detailBook.name}
                      authors={detailBook.authors}
                      className="h-full w-full"
                    />
                  </div>

                  <motion.div
                    key={inspectorKey}
                    initial={{ opacity: 0, y: 8 }}
                    animate={{ opacity: 1, y: 0 }}
                    exit={{ opacity: 0, transition: { duration: 0.08 } }}
                    transition={{ delay: 0.09, duration: 0.18, ease: DESKTOP_EASE }}
                    className="space-y-5"
                  >
                    <div>
                      <h3 className="font-editorial text-xl leading-snug font-bold text-[var(--text-primary)]">
                        {detailBook.name}
                      </h3>
                      <div className="mt-1.5 flex flex-wrap gap-x-2 gap-y-1 text-[15px] font-medium text-[var(--text-secondary)]">
                        {detailBook.authors && detailBook.authors.length > 0 ? (
                          detailBook.authors.map((a) => (
                            <button
                              key={a}
                              type="button"
                              onClick={() => {
                                onClose();
                                onSearchAuthor(a);
                              }}
                              className="text-[var(--accent)] hover:underline"
                            >
                              {a}
                            </button>
                          ))
                        ) : (
                          <span>未知作者</span>
                        )}
                      </div>

                      <div className="mt-3 flex flex-wrap gap-2">
                        {matchedLocal && (
                          <span className="inline-flex items-center gap-1 rounded-md bg-emerald-500/15 px-2.5 py-1 text-sm font-semibold text-emerald-700 dark:text-emerald-300">
                            <Check className="h-3.5 w-3.5 stroke-[2.5]" />
                            已在本地书库
                          </span>
                        )}
                        {detailBook.extension && (
                          <span className="rounded-md bg-[var(--bg-subtle)] px-2.5 py-1 text-sm font-semibold text-[var(--text-primary)]">
                            {detailBook.extension.toUpperCase()}
                          </span>
                        )}
                        {detailBook.size && (
                          <span className="rounded-md bg-[var(--bg-subtle)] px-2.5 py-1 text-sm font-medium text-[var(--text-secondary)]">
                            {detailBook.size}
                          </span>
                        )}
                        {detailBook.year && (
                          <span className="rounded-md bg-[var(--bg-subtle)] px-2.5 py-1 text-sm font-medium text-[var(--text-secondary)]">
                            {detailBook.year}
                          </span>
                        )}
                      </div>
                    </div>

                    {/* Provenance-Aware Actions with In-Place Progress */}
                    <div className="space-y-2.5">
                      {matchedLocal ? (
                        <div className="flex gap-2">
                          <button
                            type="button"
                            onClick={() => onOpenBook(matchedLocal.path)}
                            className="flex h-11 flex-1 items-center justify-center gap-2 rounded-xl bg-[var(--cta-bg)] text-[15px] font-semibold text-[var(--cta-fg)] transition-colors hover:bg-[var(--cta-hover)]"
                          >
                            <ExternalLink className="h-4 w-4" />
                            打开阅读
                          </button>
                          <button
                            type="button"
                            title="在 Finder 中定位"
                            aria-label="在 Finder 中定位"
                            onClick={() => bridge.revealInFinder(matchedLocal.path).catch(() => {})}
                            className="flex h-11 w-11 shrink-0 items-center justify-center rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-canvas)] text-[var(--text-secondary)] hover:bg-[var(--bg-subtle)] hover:text-[var(--text-primary)]"
                          >
                            <FolderOpen className="h-4 w-4" />
                          </button>
                        </div>
                      ) : (
                        <ProgressActionButton
                          primary
                          task={onlineDownloadTask}
                          idleIcon={<AnimDownloadBookIcon className="h-4 w-4" />}
                          idleLabel="下载到书库"
                          runningLabel="下载中"
                          doneLabel="已入库"
                          onClick={() => onDownloadOnline(detailBook, "")}
                        />
                      )}

                      <div className="grid grid-cols-2 gap-2.5">
                        <ProgressActionButton
                          task={onlineWeReadTask}
                          idleIcon={<Smartphone className="h-4 w-4 text-[var(--accent)]" />}
                          idleLabel="传微信读书"
                          runningLabel="上传中"
                          doneLabel="已传微信读书"
                          onClick={() =>
                            matchedLocal
                              ? onSendLocalWeRead(matchedLocal.path)
                              : onDownloadOnline(detailBook, "weread")
                          }
                        />
                        <ProgressActionButton
                          task={onlineKindleTask}
                          idleIcon={<AnimPaperPlaneIcon className="h-4 w-4 text-[var(--text-secondary)]" />}
                          idleLabel="推 Kindle"
                          runningLabel="推送中"
                          doneLabel="已推 Kindle"
                          onClick={() =>
                            matchedLocal
                              ? onSendLocalKindle(matchedLocal.path)
                              : onDownloadOnline(detailBook, "kindle")
                          }
                        />
                      </div>
                    </div>

                    {onlineDesc && (
                      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-canvas)] p-4 text-sm leading-relaxed whitespace-pre-line text-[var(--text-secondary)]">
                        {onlineDesc}
                      </div>
                    )}

                    {hasOnlineMeta && (
                      <div className="space-y-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-canvas)] p-4 text-sm">
                        {detailBook.publisher && (
                          <div className="flex justify-between gap-2">
                            <span className="text-[var(--text-muted)]">出版社</span>
                            <span className="text-right font-medium text-[var(--text-primary)]">
                              {detailBook.publisher}
                            </span>
                          </div>
                        )}
                        {onlineISBN && (
                          <div className="flex justify-between gap-2">
                            <span className="text-[var(--text-muted)]">ISBN</span>
                            <span className="font-mono text-[var(--text-primary)]">{onlineISBN}</span>
                          </div>
                        )}
                        {detailBook.language && (
                          <div className="flex justify-between gap-2">
                            <span className="text-[var(--text-muted)]">语言</span>
                            <span className="text-[var(--text-primary)]">{detailBook.language}</span>
                          </div>
                        )}
                        {detailBook.pages && (
                          <div className="flex justify-between gap-2">
                            <span className="text-[var(--text-muted)]">页数</span>
                            <span className="text-[var(--text-primary)]">{detailBook.pages}</span>
                          </div>
                        )}
                      </div>
                    )}

                    {loadingDetail && !onlineDesc && !hasOnlineMeta && (
                      <div className="space-y-2.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-canvas)] p-4">
                        <div className="h-3.5 w-3/4 animate-pulse rounded bg-[var(--bg-subtle)]" />
                        <div className="h-3.5 w-full animate-pulse rounded bg-[var(--bg-subtle)]" />
                        <div className="h-3.5 w-2/3 animate-pulse rounded bg-[var(--bg-subtle)]" />
                      </div>
                    )}
                  </motion.div>
                </div>
              </>
            ) : mode.kind === "local" ? (
              <>
                <div className="flex shrink-0 items-center justify-between border-b border-[var(--border-subtle)] px-5 py-4">
                  <h2 className="text-base font-bold text-[var(--text-primary)]">本地书籍</h2>
                  <div className="flex items-center gap-1.5">
                    {confirmDeletePath === mode.book.path ? (
                      <>
                        <button
                          type="button"
                          onClick={() => {
                            setConfirmDeletePath(null);
                            onDeleteLocal(mode.book);
                          }}
                          className="rounded-lg bg-rose-600 px-2.5 py-1 text-sm font-semibold text-white hover:bg-rose-700"
                        >
                          确认删除
                        </button>
                        <button
                          type="button"
                          onClick={() => setConfirmDeletePath(null)}
                          className="rounded-lg px-2 py-1 text-sm font-medium text-[var(--text-secondary)] hover:bg-[var(--bg-subtle)]"
                        >
                          取消
                        </button>
                      </>
                    ) : (
                      <button
                        type="button"
                        title="删除文件"
                        aria-label="删除文件"
                        onClick={() => setConfirmDeletePath(mode.book.path)}
                        className="flex h-8 w-8 items-center justify-center rounded-lg text-[var(--text-muted)] hover:bg-[var(--bg-subtle)] hover:text-rose-500"
                      >
                        <Trash2 className="h-4 w-4" />
                      </button>
                    )}
                    <button
                      ref={closeBtnRef}
                      type="button"
                      aria-label="关闭"
                      onClick={onClose}
                      className="flex h-8 w-8 items-center justify-center rounded-lg text-[var(--text-muted)] hover:bg-[var(--bg-subtle)] hover:text-[var(--text-primary)]"
                    >
                      <X className="h-4 w-4" />
                    </button>
                  </div>
                </div>

                <div
                  ref={scrollRef}
                  className="scroll-pane flex-1 space-y-5 py-5 pl-5 pr-3"
                >
                  <div
                    data-drawer-cover={coverKey || undefined}
                    className={`mx-auto aspect-[5/7] w-44 ${
                      isCoverHidden ? "opacity-0" : "opacity-100"
                    }`}
                  >
                    <BookCover
                      eager
                      src={
                        mode.book.has_cover
                          ? localCoverUrl(mode.book.path, mode.book.mod_time)
                          : undefined
                      }
                      title={mode.book.title}
                      authors={mode.book.authors}
                      className="h-full w-full"
                    />
                  </div>

                  <motion.div
                    key={inspectorKey}
                    initial={{ opacity: 0, y: 8 }}
                    animate={{ opacity: 1, y: 0 }}
                    exit={{ opacity: 0, transition: { duration: 0.08 } }}
                    transition={{ delay: 0.09, duration: 0.18, ease: DESKTOP_EASE }}
                    className="space-y-5"
                  >
                    <div>
                      <h3 className="font-editorial text-xl leading-snug font-bold text-[var(--text-primary)]">
                        {mode.book.title}
                      </h3>
                      <p className="mt-1 text-[15px] font-medium text-[var(--text-secondary)]">
                        {mode.book.authors?.join("、") || "未知作者"}
                      </p>
                      <div className="mt-3 flex flex-wrap gap-2">
                        <span className="rounded-md bg-[var(--bg-subtle)] px-2.5 py-1 text-sm font-semibold text-[var(--text-primary)]">
                          {mode.book.format}
                        </span>
                        <span className="rounded-md bg-[var(--bg-subtle)] px-2.5 py-1 text-sm font-medium text-[var(--text-secondary)]">
                          {formatBytes(mode.book.size)}
                        </span>
                      </div>
                    </div>

                    <div className="space-y-2.5">
                      <ProgressActionButton
                        primary
                        task={localWeReadTask}
                        idleIcon={<Smartphone className="h-4 w-4" />}
                        idleLabel="传至微信读书"
                        runningLabel="上传中"
                        doneLabel="已传微信读书"
                        onClick={() => onSendLocalWeRead(mode.book.path)}
                      />

                      <div className="grid grid-cols-2 gap-2.5">
                        <button
                          type="button"
                          onClick={() => onOpenScraper(mode.book)}
                          className="flex h-10 items-center justify-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-canvas)] text-sm font-semibold text-[var(--text-primary)] hover:bg-[var(--bg-subtle)]"
                        >
                          <AnimQuillIcon className="h-4 w-4 text-[var(--accent)]" />
                          匹配信息
                        </button>
                        <ProgressActionButton
                          task={localKindleTask}
                          idleIcon={<AnimPaperPlaneIcon className="h-4 w-4 text-[var(--text-secondary)]" />}
                          idleLabel="推 Kindle"
                          runningLabel="推送中"
                          doneLabel="已推 Kindle"
                          onClick={() => onSendLocalKindle(mode.book.path)}
                        />
                        <button
                          type="button"
                          onClick={() => onOpenBook(mode.book.path)}
                          className="flex h-10 items-center justify-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-canvas)] text-sm font-semibold text-[var(--text-primary)] hover:bg-[var(--bg-subtle)]"
                        >
                          <ExternalLink className="h-4 w-4 text-[var(--text-secondary)]" />
                          打开阅读
                        </button>
                        <button
                          type="button"
                          onClick={() => bridge.revealInFinder(mode.book.path).catch(() => {})}
                          className="flex h-10 items-center justify-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-canvas)] text-sm font-semibold text-[var(--text-primary)] hover:bg-[var(--bg-subtle)]"
                        >
                          <FolderOpen className="h-4 w-4 text-[var(--text-secondary)]" />
                          Finder
                        </button>
                      </div>
                    </div>

                    {localDesc && (
                      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-canvas)] p-4 text-sm leading-relaxed whitespace-pre-line text-[var(--text-secondary)]">
                        {localDesc}
                      </div>
                    )}

                    <div className="space-y-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-canvas)] p-4 text-sm">
                      {mode.book.publisher && (
                        <div className="flex justify-between gap-2">
                          <span className="text-[var(--text-muted)]">出版社</span>
                          <span className="text-[var(--text-primary)]">{mode.book.publisher}</span>
                        </div>
                      )}
                      {mode.book.isbn && (
                        <div className="flex justify-between gap-2">
                          <span className="text-[var(--text-muted)]">ISBN</span>
                          <span className="font-mono text-[var(--text-primary)]">{mode.book.isbn}</span>
                        </div>
                      )}
                      <div className="truncate text-sm text-[var(--text-muted)]">
                        {mode.book.file_name}
                      </div>
                    </div>
                  </motion.div>
                </div>
              </>
            ) : null}
          </motion.aside>
        </div>
      )}
    </AnimatePresence>
  );
}

function ProgressActionButton({
  primary = false,
  task,
  idleIcon,
  idleLabel,
  runningLabel,
  doneLabel,
  onClick,
}: {
  primary?: boolean;
  task?: TransferTask;
  idleIcon: React.ReactNode;
  idleLabel: string;
  runningLabel: string;
  doneLabel: string;
  onClick: () => void;
}) {
  const isRunning = task?.status === "running" || task?.status === "queued";
  const isDone = task?.status === "completed";

  if (isRunning) {
    const pct = Math.max(6, Math.min(100, task.percent || 0));
    return (
      <div
        className={`relative flex w-full items-center justify-center overflow-hidden rounded-xl font-semibold ${
          primary
            ? "h-11 bg-[var(--cta-bg)] text-[15px] text-[var(--cta-fg)]"
            : "h-10 border border-[var(--accent)]/40 bg-[var(--bg-canvas)] text-sm text-[var(--text-primary)]"
        }`}
      >
        <div
          className={`absolute inset-y-0 left-0 transition-all duration-200 ${
            primary ? "bg-[var(--accent)]/60" : "bg-[var(--accent-soft)]"
          }`}
          style={{ width: `${pct}%` }}
        />
        <span className="relative z-10 inline-flex items-center gap-1.5">
          <Loader2 className="h-4 w-4 animate-spin" />
          {runningLabel} {Math.round(pct)}%
        </span>
      </div>
    );
  }

  if (isDone) {
    return (
      <button
        type="button"
        onClick={onClick}
        className={`flex w-full items-center justify-center gap-1.5 rounded-xl font-semibold transition-colors ${
          primary
            ? "h-11 bg-emerald-600 text-[15px] text-white hover:bg-emerald-700"
            : "h-10 border border-emerald-500/40 bg-emerald-500/10 text-sm text-emerald-700 hover:bg-emerald-500/18 dark:text-emerald-300"
        }`}
      >
        <Check className="h-4 w-4 stroke-[2.5]" />
        {doneLabel}
      </button>
    );
  }

  return (
    <button
      type="button"
      onClick={onClick}
      className={`flex w-full items-center justify-center gap-2 rounded-xl font-semibold transition-colors ${
        primary
          ? "h-11 bg-[var(--cta-bg)] text-[15px] text-[var(--cta-fg)] hover:bg-[var(--cta-hover)]"
          : "h-10 border border-[var(--border-subtle)] bg-[var(--bg-canvas)] text-sm text-[var(--text-primary)] hover:bg-[var(--bg-subtle)]"
      }`}
    >
      {idleIcon}
      {idleLabel}
    </button>
  );
}
