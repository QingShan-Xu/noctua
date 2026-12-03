import { useEffect, useState } from "react";
import { motion } from "motion/react";
import { Check, ExternalLink, Plus } from "lucide-react";
import { COVER_FLIGHT_POINTER, DESKTOP_EASE } from "../lib/motion";
import { AnimDownloadBookIcon, AnimQuillIcon } from "./AnimatedBookIcons";
import { BookmarkRibbon, PlusBookplateIllustration } from "./BookMotion";
import type { TransferTask } from "../types";

const CLOTH_PALETTES = [
  "from-stone-700 to-stone-900 text-stone-50",
  "from-slate-700 to-slate-900 text-slate-50",
  "from-amber-800 to-stone-900 text-amber-50",
  "from-emerald-800 to-stone-900 text-emerald-50",
  "from-indigo-900 to-slate-950 text-indigo-50",
  "from-rose-900 to-stone-950 text-rose-50",
];

function paletteFor(title: string): string {
  let hash = 0;
  for (let i = 0; i < title.length; i++) {
    hash = (hash * 31 + title.charCodeAt(i)) | 0;
  }
  return CLOTH_PALETTES[Math.abs(hash) % CLOTH_PALETTES.length];
}

const oddAspectCache = new Map<string, boolean>();

interface BookCoverProps {
  src?: string;
  title: string;
  authors?: string[];
  className?: string;
  eager?: boolean;
}

export function BookCover({
  src,
  title,
  authors,
  className = "",
  eager = false,
}: BookCoverProps) {
  const [failed, setFailed] = useState(false);
  const [oddAspect, setOddAspect] = useState(() =>
    src ? (oddAspectCache.get(src) ?? false) : false,
  );

  useEffect(() => {
    setFailed(false);
    setOddAspect(src ? (oddAspectCache.get(src) ?? false) : false);
  }, [src]);

  const showImage = Boolean(src) && !failed;
  const imgLoading = eager ? "eager" : "lazy";
  const imgDecoding = eager ? "sync" : "async";

  return (
    <div
      className={`book-cover-frame relative overflow-hidden rounded-[6px] bg-[var(--bg-subtle)] ${className}`}
    >
      {showImage ? (
        oddAspect ? (
          <div className="absolute inset-0 flex items-center justify-center overflow-hidden bg-[var(--bg-subtle)]">
            <img
              src={src}
              alt=""
              aria-hidden="true"
              loading={imgLoading}
              decoding={imgDecoding}
              className="pointer-events-none absolute inset-0 h-full w-full scale-125 object-cover opacity-35 blur-xl saturate-125"
            />
            <img
              src={src}
              alt={title}
              loading={imgLoading}
              decoding={imgDecoding}
              onError={() => setFailed(true)}
              className="relative z-10 max-h-[88%] max-w-[88%] rounded-[3px] object-contain shadow-md"
            />
          </div>
        ) : (
          <img
            src={src}
            alt={title}
            loading={imgLoading}
            decoding={imgDecoding}
            onLoad={(e) => {
              const img = e.currentTarget;
              if (img.naturalWidth > 0 && img.naturalHeight > 0) {
                const ratio = img.naturalWidth / img.naturalHeight;
                const isOdd = ratio > 0.85 || ratio < 0.52;
                if (src) oddAspectCache.set(src, isOdd);
                if (isOdd) {
                  setOddAspect(true);
                }
              }
            }}
            onError={() => setFailed(true)}
            className="absolute inset-0 h-full w-full object-cover object-center"
          />
        )
      ) : (
        <div
          className={`absolute inset-0 flex flex-col justify-between bg-gradient-to-br p-3 ${paletteFor(title)}`}
        >
          <div className="my-auto line-clamp-4 text-[15px] leading-snug font-bold tracking-tight">
            {title || "Untitled"}
          </div>
          <div className="truncate text-sm opacity-80">
            {authors?.join("、") || "Noctua"}
          </div>
        </div>
      )}
    </div>
  );
}

interface BookFrostedDoorSlotProps {
  src?: string;
  title: string;
  variant?: "card" | "row";
  className?: string;
}

function BookFrostedDoorSlot({
  src,
  title,
  variant = "card",
  className = "",
}: BookFrostedDoorSlotProps) {
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    setFailed(false);
  }, [src]);

  const showImage = Boolean(src) && !failed;
  const isCard = variant === "card";

  return (
    <div
      data-frosted-door="true"
      aria-hidden="true"
      className={`book-frosted-door h-full w-full ${
        isCard ? "rounded-[6px]" : "rounded-[4px]"
      } ${className || "relative"}`}
    >
      {/* Under-glass diffused color ghost */}
      {showImage ? (
        <img
          src={src}
          alt=""
          aria-hidden="true"
          decoding="sync"
          onError={() => setFailed(true)}
          className="pointer-events-none absolute inset-0 h-full w-full scale-110 object-cover opacity-55 blur-md saturate-125"
        />
      ) : (
        <div
          aria-hidden="true"
          className={`pointer-events-none absolute inset-0 scale-110 bg-gradient-to-br opacity-50 blur-md ${paletteFor(
            title,
          )}`}
        />
      )}

      {/* Translucent frosted glass pane */}
      <div
        aria-hidden="true"
        className="book-frosted-door-pane pointer-events-none absolute inset-0"
      />
      {/* Vertical reeded/fluted glass texture */}
      <div
        aria-hidden="true"
        className="book-frosted-door-fluting pointer-events-none absolute inset-0"
      />
      {/* Diagonal glass specular reflection */}
      <div
        aria-hidden="true"
        className="book-frosted-door-sheen pointer-events-none absolute inset-0"
      />

      {/* Tactile door silhouette details */}
      {isCard ? (
        <>
          <div
            aria-hidden="true"
            className="book-frosted-door-inset pointer-events-none absolute inset-[6px] rounded-[3px]"
          />
          <div
            aria-hidden="true"
            className="book-frosted-door-hinge pointer-events-none absolute inset-y-2.5 left-2 w-[2px] rounded-full"
          />
          <div
            aria-hidden="true"
            className="book-frosted-door-handle pointer-events-none absolute top-1/2 right-2 h-7 w-[3px] -translate-y-1/2 rounded-full"
          />
        </>
      ) : (
        <div
          aria-hidden="true"
          className="book-frosted-door-handle pointer-events-none absolute top-1/2 right-1 h-3.5 w-[2px] -translate-y-1/2 rounded-full"
        />
      )}
    </div>
  );
}

export interface InlineTaskProgress {
  status: TransferTask["status"];
  percent: number;
  label?: string;
}

interface BookCardProps {
  title: string;
  subtitle?: string;
  badge?: string;
  coverSrc?: string;
  authors?: string[];
  active?: boolean;
  inLibrary?: boolean;
  taskProgress?: InlineTaskProgress;
  staggerIndex?: number;
  coverLayoutId?: string;
  shelfCoverKey?: string;
  isOpenedInDrawer?: boolean;
  isCoverHidden?: boolean;
  skipEntryAnimation?: boolean;
  onSelect: () => void;
  onDoubleClick?: () => void;
  onPrimaryAction?: () => void;
  primaryLabel?: string;
  primaryKind?: "download" | "scrape" | "open";
}

export function BookCard({
  title,
  subtitle,
  badge,
  coverSrc,
  authors,
  active,
  inLibrary,
  taskProgress,
  staggerIndex,
  coverLayoutId,
  shelfCoverKey,
  isOpenedInDrawer = false,
  isCoverHidden = false,
  skipEntryAnimation = false,
  onSelect,
  onDoubleClick,
  onPrimaryAction,
  primaryLabel = "下载",
  primaryKind = "download",
}: BookCardProps) {
  const staggerStyle =
    !skipEntryAnimation && staggerIndex !== undefined
      ? { animationDelay: `${Math.min(staggerIndex * 25, 220)}ms` }
      : undefined;

  const isRunning =
    taskProgress?.status === "running" || taskProgress?.status === "queued";
  const hideCover = isOpenedInDrawer || isCoverHidden;

  return (
    <div
      onClick={onSelect}
      onDoubleClick={onDoubleClick}
      style={staggerStyle}
      className={`${
        skipEntryAnimation ? "" : "book-shelf-item"
      } group flex cursor-pointer flex-col rounded-xl p-2.5 transition-colors ${
        active
          ? "bg-[var(--bg-subtle)] ring-1 ring-[var(--border-strong)]"
          : "hover:bg-[var(--bg-subtle)]/75"
      }`}
    >
      <div
        data-shelf-cover={shelfCoverKey || undefined}
        className="book-3d-wrap relative aspect-[5/7] w-full shrink-0"
      >
        {/* Inner right page stack revealed when cover gently opens */}
        {!hideCover && <div className="book-page-edge" />}

        <div
          className={`book-3d-cover absolute inset-0 overflow-hidden rounded-[6px] ${
            hideCover ? "!transform-none !transition-none" : ""
          }`}
        >
          {coverLayoutId ? (
            <motion.div
              layoutId={coverLayoutId}
              layout="position"
              transition={COVER_FLIGHT_POINTER}
              className="relative h-full w-full"
            >
              <BookCover
                src={coverSrc}
                title={title}
                authors={authors}
                className="h-full w-full"
              />
            </motion.div>
          ) : (
            <BookCover
              src={coverSrc}
              title={title}
              authors={authors}
              className="h-full w-full"
            />
          )}

          {hideCover && (
            <BookFrostedDoorSlot
              src={coverSrc}
              title={title}
              variant="card"
              className="absolute inset-0 z-10"
            />
          )}

          {active && !hideCover && <BookmarkRibbon />}

          {!hideCover && (badge || inLibrary) && (
            <div className="pointer-events-none absolute top-2 left-2 flex flex-wrap items-center gap-1">
              {badge && (
                <span className="rounded-md bg-zinc-900/76 px-2 py-0.5 text-sm font-semibold text-stone-100 ring-1 ring-white/15 backdrop-blur-md">
                  {badge}
                </span>
              )}
              {inLibrary && (
                <span className="inline-flex items-center gap-1 rounded-md bg-zinc-900/78 px-2 py-0.5 text-sm font-medium text-stone-100 ring-1 ring-white/15 backdrop-blur-md">
                  <Check className="h-3.5 w-3.5 stroke-[2.6] text-emerald-400" />
                  已入库
                </span>
              )}
            </div>
          )}

          {isRunning ? (
            <div
              onClick={(e) => e.stopPropagation()}
              className="absolute right-2 bottom-2 left-2 flex h-9 items-center justify-center overflow-hidden rounded-lg bg-[var(--cta-bg)]/94 text-sm font-semibold text-[var(--cta-fg)] shadow-lg backdrop-blur-xs"
            >
              <div
                className="absolute inset-y-0 left-0 bg-[var(--accent)]/60 transition-all duration-200"
                style={{ width: `${Math.max(8, Math.min(100, taskProgress?.percent || 0))}%` }}
              />
              <span className="relative z-10">
                {taskProgress?.label || "传输中"} {Math.round(taskProgress?.percent || 0)}%
              </span>
            </div>
          ) : (
            !hideCover &&
            onPrimaryAction && (
              <button
                type="button"
                onClick={(e) => {
                  e.stopPropagation();
                  onPrimaryAction();
                }}
                className="absolute right-2 bottom-2 left-2 flex h-9 items-center justify-center gap-1.5 rounded-lg bg-[var(--cta-bg)]/92 text-sm font-semibold text-[var(--cta-fg)] opacity-0 shadow-lg backdrop-blur-xs transition-all duration-150 group-hover:opacity-100 hover:bg-[var(--cta-bg)]"
              >
                {primaryKind === "scrape" ? (
                  <AnimQuillIcon className="h-4 w-4" />
                ) : primaryKind === "open" ? (
                  <ExternalLink className="h-4 w-4" />
                ) : (
                  <AnimDownloadBookIcon className="h-4 w-4" />
                )}
                <span>{primaryLabel}</span>
              </button>
            )
          )}
        </div>
      </div>

      <div className="mt-2.5 min-w-0">
        <h3
          className={`truncate text-[15px] leading-[1.4] font-semibold ${
            active ? "text-[var(--accent)]" : "text-[var(--text-primary)]"
          }`}
        >
          {title}
        </h3>
        <p className="mt-0.5 truncate text-sm leading-[1.4] text-[var(--text-secondary)]">
          {subtitle || authors?.join("、") || "未知作者"}
        </p>
      </div>
    </div>
  );
}

interface ImportBookCardProps {
  onImport: () => void;
  staggerIndex?: number;
  isDragging?: boolean;
  skipEntryAnimation?: boolean;
}

/**
 * Empty-state dashed '+' book sitting on the shelf baseline.
 * Hovering or dragging files over the window swings the dashed linen cover open.
 */
export function ImportBookCard({
  onImport,
  staggerIndex = 0,
  isDragging = false,
  skipEntryAnimation = false,
}: ImportBookCardProps) {
  return (
    <button
      type="button"
      data-file-drop-target="true"
      onClick={onImport}
      style={
        skipEntryAnimation
          ? undefined
          : { animationDelay: `${Math.min(staggerIndex * 25, 220)}ms` }
      }
      className={`${skipEntryAnimation ? "" : "book-shelf-item"} group flex cursor-pointer flex-col rounded-xl p-2.5 text-left transition-colors hover:bg-[var(--bg-subtle)]/75 ${
        isDragging ? "ghost-book-welcoming bg-[var(--accent-soft)]" : ""
      }`}
    >
      <motion.div
        layoutId="local-import-book-slot"
        transition={{ duration: 0.26, ease: DESKTOP_EASE }}
        className="ghost-book-wrap relative aspect-[5/7] w-full shrink-0"
      >
        {/* Back inner paper sheets that fan out smoothly on hover/drag */}
        <div className="ghost-book-sheet-2 pointer-events-none absolute top-1.5 right-0 bottom-1.5 left-3 rounded-r-[6px] border border-[var(--border-subtle)] bg-[var(--bg-surface)]/80" />
        <div className="ghost-book-sheet-1 pointer-events-none absolute top-1 right-0.5 bottom-1 left-2 rounded-r-[6px] border border-[var(--border-subtle)] bg-[var(--bg-surface)]" />

        {/* Dashed front linen cover */}
        <div className="ghost-book-cover absolute inset-0 flex flex-col items-center justify-center rounded-[6px] border-[1.5px] border-dashed border-[var(--border-strong)] bg-[var(--bg-subtle)]/60 group-hover:border-[var(--accent)] group-hover:bg-[var(--bg-surface)] group-hover:shadow-md">
          {/* Spine hinge groove */}
          <div className="pointer-events-none absolute inset-y-2 left-2.5 w-px bg-[var(--border-strong)]/60 transition-colors group-hover:bg-[var(--accent)]/40" />

          {/* Hand-drawn ex-libris bookplate '+' */}
          <PlusBookplateIllustration />
        </div>
      </motion.div>

      <div className="mt-2.5 min-w-0">
        <div
          className={`line-clamp-1 text-[15px] font-semibold transition-colors group-hover:text-[var(--accent)] ${
            isDragging ? "text-[var(--accent)]" : "text-[var(--text-primary)]"
          }`}
        >
          {isDragging ? "松手放入书架" : "添加电子书"}
        </div>
        <div className="mt-0.5 line-clamp-1 text-sm text-[var(--text-muted)]">
          {isDragging ? "自动加入本地书库" : "点击或拖入文件"}
        </div>
      </div>
    </button>
  );
}

export function ImportBookRow({
  onImport,
  isDragging = false,
}: {
  onImport: () => void;
  isDragging?: boolean;
}) {
  return (
    <button
      type="button"
      data-file-drop-target="true"
      onClick={onImport}
      className={`group flex w-full cursor-pointer items-center justify-between gap-4 rounded-xl border border-dashed px-4 py-3 text-left transition-colors hover:border-[var(--accent)] hover:bg-[var(--bg-surface)] ${
        isDragging
          ? "border-[var(--accent)] bg-[var(--accent-soft)]"
          : "border-[var(--border-strong)] bg-[var(--bg-subtle)]/40"
      }`}
    >
      <div className="flex min-w-0 items-center gap-3.5">
        <motion.div
          layoutId="local-import-book-slot"
          transition={{ duration: 0.26, ease: DESKTOP_EASE }}
          className={`relative flex h-16 w-11 shrink-0 items-center justify-center rounded-[4px] border border-dashed bg-[var(--bg-surface)] transition-colors group-hover:border-[var(--accent)] group-hover:text-[var(--accent)] ${
            isDragging
              ? "border-[var(--accent)] text-[var(--accent)]"
              : "border-[var(--border-strong)] text-[var(--text-secondary)]"
          }`}
        >
          <Plus
            className={`h-5 w-5 transition-transform duration-300 group-hover:rotate-90 ${
              isDragging ? "rotate-90" : ""
            }`}
          />
        </motion.div>
        <div className="min-w-0">
          <div className="truncate text-[15.5px] font-semibold text-[var(--text-primary)] transition-colors group-hover:text-[var(--accent)]">
            {isDragging ? "松手放入书架" : "添加电子书"}
          </div>
          <div className="mt-0.5 truncate text-sm text-[var(--text-muted)]">
            点击或直接拖入 EPUB · PDF · MOBI · AZW3
          </div>
        </div>
      </div>
    </button>
  );
}

interface BookRowProps {
  title: string;
  subtitle?: string;
  metaTags?: string[];
  coverSrc?: string;
  authors?: string[];
  active?: boolean;
  inLibrary?: boolean;
  coverLayoutId?: string;
  shelfCoverKey?: string;
  isOpenedInDrawer?: boolean;
  isCoverHidden?: boolean;
  onSelect: () => void;
  onDoubleClick?: () => void;
  action?: React.ReactNode;
}

export function BookRow({
  title,
  subtitle,
  metaTags,
  coverSrc,
  authors,
  active,
  inLibrary,
  coverLayoutId,
  shelfCoverKey,
  isOpenedInDrawer = false,
  isCoverHidden = false,
  onSelect,
  onDoubleClick,
  action,
}: BookRowProps) {
  const hideCover = isOpenedInDrawer || isCoverHidden;

  return (
    <div
      onClick={onSelect}
      onDoubleClick={onDoubleClick}
      className={`flex cursor-pointer items-center justify-between gap-4 rounded-xl border px-4 py-3 transition-colors ${
        active
          ? "border-[var(--accent)] bg-[var(--accent-soft)]"
          : "border-[var(--border-subtle)] bg-[var(--bg-surface)] hover:bg-[var(--bg-subtle)]/65"
      }`}
    >
      <div className="flex min-w-0 flex-1 items-center gap-3.5">
        <div
          data-shelf-cover={shelfCoverKey || undefined}
          className="relative h-16 w-11 shrink-0 overflow-hidden rounded-[4px]"
        >
          {coverLayoutId ? (
            <motion.div
              layoutId={coverLayoutId}
              layout="position"
              transition={COVER_FLIGHT_POINTER}
              className="h-full w-full"
            >
              <BookCover
                src={coverSrc}
                title={title}
                authors={authors}
                className="h-full w-full rounded-[4px]"
              />
            </motion.div>
          ) : (
            <BookCover
              src={coverSrc}
              title={title}
              authors={authors}
              className="h-full w-full rounded-[4px]"
            />
          )}

          {hideCover && (
            <BookFrostedDoorSlot
              src={coverSrc}
              title={title}
              variant="row"
              className="absolute inset-0 z-10"
            />
          )}
        </div>
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-2">
            <span
              className={`truncate text-[15.5px] font-semibold ${
                active ? "text-[var(--accent)]" : "text-[var(--text-primary)]"
              }`}
            >
              {title}
            </span>
            {inLibrary && (
              <span className="inline-flex shrink-0 items-center gap-0.5 rounded-md bg-emerald-500/15 px-2 py-0.5 text-sm font-semibold text-emerald-700 dark:text-emerald-300">
                <Check className="h-3.5 w-3.5" />
                已入库
              </span>
            )}
          </div>
          <div className="mt-0.5 truncate text-sm text-[var(--text-secondary)]">
            {subtitle || authors?.join("、") || "未知作者"}
          </div>
        </div>
      </div>

      <div className="flex shrink-0 items-center gap-2">
        {metaTags?.map((tag) => (
          <span
            key={tag}
            className="hidden rounded-md bg-[var(--bg-subtle)] px-2.5 py-1 text-sm font-medium text-[var(--text-secondary)] sm:inline-block"
          >
            {tag}
          </span>
        ))}
        {action && <div onClick={(e) => e.stopPropagation()}>{action}</div>}
      </div>
    </div>
  );
}
