import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  Check,
  ChevronDown,
  ChevronUp,
  Image as ImageIcon,
  Loader2,
  X,
} from "lucide-react";
import { bridge, coverProxyUrl } from "../lib/bridge";
import { queryKeys } from "../lib/queryClient";
import type { LocalBook, MetaCandidateDTO, MetaLookupResponse } from "../types";
import { AnimLoupeIcon, AnimQuillIcon } from "./AnimatedBookIcons";
import { PageTurnLoader, ScanningLoupeBooksVignette } from "./BookMotion";

interface MetadataScraperModalProps {
  book: LocalBook | null;
  defaultNameLayout: string;
  onClose: () => void;
  onApplied: (updated: LocalBook) => void;
}

interface ActiveLookupParams {
  path: string;
  modTime: number;
  title: string;
  author: string;
  isbn: string;
  sources: string[];
}

const SOURCE_OPTIONS = [
  { id: "douban", label: "豆瓣" },
  { id: "openlibrary", label: "Open Library" },
  { id: "goodreads", label: "Goodreads" },
  { id: "google", label: "Google" },
  { id: "weread", label: "微信读书" },
];

const FIELD_LABELS: Record<string, string> = {
  title: "书名",
  authors: "作者",
  publisher: "出版社",
  published: "出版日期",
  languages: "语言",
  tags: "标签",
  "identifier:isbn": "ISBN",
  "identifier:douban": "豆瓣编号",
  "identifier:goodreads": "Goodreads 编号",
  "identifier:openlibrary": "Open Library 编号",
  "identifier:google": "Google Books 编号",
  "identifier:weread": "微信读书编号",
  series: "丛书系列",
  series_index: "丛书序号",
  rating: "评分",
  description: "简介",
};

function formatFieldLabel(field: string): string {
  if (FIELD_LABELS[field]) return FIELD_LABELS[field];
  if (field.startsWith("identifier:")) {
    return `${field.slice("identifier:".length).toUpperCase()} 编号`;
  }
  return field;
}

export function MetadataScraperModal({
  book,
  defaultNameLayout,
  onClose,
  onApplied,
}: MetadataScraperModalProps) {
  const [titleInput, setTitleInput] = useState("");
  const [authorInput, setAuthorInput] = useState("");
  const [isbnInput, setIsbnInput] = useState("");
  const [selectedSources, setSelectedSources] = useState<string[]>([]);
  const [activeLookup, setActiveLookup] = useState<ActiveLookupParams | null>(null);

  const [selectedIdx, setSelectedIdx] = useState<number>(0);
  const [checkedFields, setCheckedFields] = useState<Record<string, boolean>>({});
  const [editedValues, setEditedValues] = useState<Record<string, string>>({});
  const [includeCover, setIncludeCover] = useState(true);
  const [renameFile, setRenameFile] = useState(true);
  const [showAdvanced, setShowAdvanced] = useState(false);
  const [applying, setApplying] = useState(false);
  const [applyErr, setApplyErr] = useState("");

  const initCandidateDiff = (cand: MetaCandidateDTO) => {
    const checks: Record<string, boolean> = {};
    const vals: Record<string, string> = {};
    for (const d of cand.diff || []) {
      if (d.field === "cover") continue;
      checks[d.field] =
        d.default_selected || d.fill || d.field === "title" || d.field === "authors";
      vals[d.field] = d.new;
    }
    setCheckedFields(checks);
    setEditedValues(vals);
    setIncludeCover(Boolean(cand.cover_url));
  };

  useEffect(() => {
    if (!book) {
      setActiveLookup(null);
      return;
    }
    setTitleInput(book.title || "");
    setAuthorInput(book.authors?.join(" & ") || "");
    setIsbnInput(book.isbn || "");
    setSelectedSources([]);
    setShowAdvanced(false);
    setApplyErr("");
    setActiveLookup({
      path: book.path,
      modTime: book.mod_time,
      title: "",
      author: "",
      isbn: "",
      sources: [],
    });
  }, [book?.path, book?.mod_time]);

  const sourcesKey = activeLookup
    ? [...activeLookup.sources].sort().join(",")
    : "";

  const lookupQuery = useQuery<MetaLookupResponse>({
    queryKey: queryKeys.metaLookup({
      path: activeLookup?.path || "",
      modTime: activeLookup?.modTime || 0,
      title: activeLookup?.title || "",
      author: activeLookup?.author || "",
      isbn: activeLookup?.isbn || "",
      sourcesKey,
    }),
    queryFn: () =>
      bridge.lookupBookMetadata(
        activeLookup!.path,
        activeLookup!.title,
        activeLookup!.author,
        activeLookup!.isbn,
        activeLookup!.sources,
      ),
    enabled: Boolean(book && activeLookup?.path),
    staleTime: 15 * 60 * 1000, // 15 minutes
  });

  const lookup = lookupQuery.data ?? null;
  const searching = lookupQuery.isFetching && !lookup;
  const refreshingLookup = lookupQuery.isFetching;
  const searchErr = lookupQuery.error
    ? lookupQuery.error instanceof Error
      ? lookupQuery.error.message
      : String(lookupQuery.error)
    : "";

  useEffect(() => {
    if (!lookup || !activeLookup) return;
    if (lookup.used_sources && activeLookup.sources.length === 0) {
      setSelectedSources(lookup.used_sources);
    }
    if (!activeLookup.title && lookup.query?.title) {
      setTitleInput(lookup.query.title);
    }
    if (!activeLookup.author && lookup.query?.authors?.length) {
      setAuthorInput(lookup.query.authors.join(" & "));
    }
    if (!activeLookup.isbn && lookup.query?.isbns?.length) {
      setIsbnInput(lookup.query.isbns[0]);
    }
    setSelectedIdx(0);
    if (lookup.candidates?.length > 0) {
      initCandidateDiff(lookup.candidates[0]);
    }
  }, [lookup, activeLookup]);

  if (!book) return null;

  const activeCand = lookup?.candidates?.[selectedIdx] || null;

  const handleSubmitLookup = (e: React.FormEvent) => {
    e.preventDefault();
    const nextParams: ActiveLookupParams = {
      path: book.path,
      modTime: book.mod_time,
      title: titleInput.trim(),
      author: authorInput.trim(),
      isbn: isbnInput.trim(),
      sources: selectedSources,
    };
    const nextSourcesKey = [...nextParams.sources].sort().join(",");
    const isSame =
      activeLookup &&
      activeLookup.path === nextParams.path &&
      activeLookup.modTime === nextParams.modTime &&
      activeLookup.title === nextParams.title &&
      activeLookup.author === nextParams.author &&
      activeLookup.isbn === nextParams.isbn &&
      sourcesKey === nextSourcesKey;

    if (isSame) {
      void lookupQuery.refetch();
    } else {
      setActiveLookup(nextParams);
    }
  };

  const handleApply = async () => {
    setApplying(true);
    setApplyErr("");
    try {
      const fields: Record<string, string> = {};
      for (const [k, enabled] of Object.entries(checkedFields)) {
        if (enabled && editedValues[k] !== undefined && editedValues[k].trim() !== "") {
          fields[k] = editedValues[k];
        }
      }
      const coverURL = includeCover && activeCand?.cover_url ? activeCand.cover_url : "";
      const updated = await bridge.applyBookMetadata({
        path: book.path,
        fields,
        cover_url: coverURL,
        rename: renameFile,
        name_layout: defaultNameLayout || "title-author",
      });
      onApplied(updated);
      onClose();
    } catch (err) {
      setApplyErr(err instanceof Error ? err.message : String(err));
    } finally {
      setApplying(false);
    }
  };

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4 backdrop-blur-xs"
      onClick={onClose}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label="匹配封面与书籍信息"
        className="modal-enter flex max-h-[88vh] w-full max-w-3xl flex-col overflow-hidden rounded-[8px] border border-[var(--border-subtle)] bg-[var(--bg-surface)] shadow-2xl"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between border-b border-[var(--border-subtle)] px-6 py-4">
          <div className="flex items-center gap-2.5">
            <AnimQuillIcon className="h-5 w-5 text-[var(--accent)]" />
            <h3 className="font-editorial text-xl font-bold text-[var(--text-primary)]">匹配封面与书籍信息</h3>
          </div>
          <button
            type="button"
            aria-label="关闭"
            onClick={onClose}
            className="flex h-8 w-8 items-center justify-center rounded-[6px] text-[var(--text-muted)] hover:bg-[var(--bg-subtle)] hover:text-[var(--text-primary)]"
          >
            <X className="h-5 w-5" />
          </button>
        </div>

        <form
          onSubmit={handleSubmitLookup}
          className="space-y-3 border-b border-[var(--border-subtle)] bg-[var(--bg-canvas)] px-6 py-4"
        >
          <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-12">
            <input
              type="text"
              value={titleInput}
              onChange={(e) => setTitleInput(e.target.value)}
              placeholder="书名"
              className="h-10 rounded-[6px] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3.5 text-sm text-[var(--text-primary)] outline-none focus:border-[var(--accent)] sm:col-span-5"
            />
            <input
              type="text"
              value={authorInput}
              onChange={(e) => setAuthorInput(e.target.value)}
              placeholder="作者"
              className="h-10 rounded-[6px] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3.5 text-sm text-[var(--text-primary)] outline-none focus:border-[var(--accent)] sm:col-span-4"
            />
            <button
              type="submit"
              disabled={refreshingLookup}
              className="inline-flex h-10 items-center justify-center gap-1.5 rounded-[6px] bg-[var(--cta-bg)] px-4 text-sm font-semibold text-[var(--cta-fg)] hover:bg-[var(--cta-hover)] disabled:opacity-60 sm:col-span-3"
            >
              {refreshingLookup ? (
                <Loader2 className="h-4 w-4 animate-spin" />
              ) : (
                <AnimLoupeIcon className="h-4 w-4" />
              )}
              检索
            </button>
          </div>

          <div className="flex flex-wrap gap-2">
            {SOURCE_OPTIONS.map((s) => {
              const active = selectedSources.includes(s.id);
              return (
                <button
                  key={s.id}
                  type="button"
                  onClick={() =>
                    setSelectedSources((prev) =>
                      prev.includes(s.id) ? prev.filter((x) => x !== s.id) : [...prev, s.id],
                    )
                  }
                  className={`rounded-[5px] px-3.5 py-1 text-sm font-semibold transition-colors ${
                    active
                      ? "bg-[var(--cta-bg)] text-[var(--cta-fg)]"
                      : "bg-[var(--bg-subtle)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
                  }`}
                >
                  {s.label}
                </button>
              );
            })}
          </div>
        </form>

        <div className="scroll-pane flex-1 space-y-3 py-6 pl-6 pr-4">
          {searching ? (
            <PageTurnLoader label="检索书目信息…" />
          ) : searchErr ? (
            <div className="rounded-[6px] border border-[var(--status-err)]/35 bg-[var(--status-err-soft)] px-4 py-3 text-sm text-[var(--status-err)]">
              {searchErr}
            </div>
          ) : !lookup?.candidates?.length ? (
            <ScanningLoupeBooksVignette label="未找到匹配记录" />
          ) : (
            <div className="space-y-2.5">
              {lookup.candidates.map((cand, idx) => {
                const active = idx === selectedIdx;
                return (
                  <button
                    key={`${cand.sources.join(",")}-${idx}`}
                    type="button"
                    onClick={() => {
                      setSelectedIdx(idx);
                      initCandidateDiff(cand);
                    }}
                    className={`flex w-full items-center gap-4 rounded-[6px] border p-3.5 text-left transition-colors ${
                      active
                        ? "border-[var(--accent)] bg-[var(--accent-soft)]"
                        : "border-[var(--border-subtle)] bg-[var(--bg-canvas)] hover:bg-[var(--bg-subtle)]"
                    }`}
                  >
                    <div className="book-cover-frame h-24 w-16 shrink-0 overflow-hidden rounded-[3px] bg-[var(--bg-subtle)]">
                      {cand.cover_url ? (
                        <img
                          src={coverProxyUrl(cand.cover_url, "meta")}
                          alt={cand.title}
                          className="h-full w-full object-cover"
                        />
                      ) : (
                        <div className="flex h-full w-full items-center justify-center text-[var(--text-muted)]">
                          <ImageIcon className="h-5 w-5" />
                        </div>
                      )}
                    </div>

                    <div className="min-w-0 flex-1">
                      <div className="flex items-center gap-2">
                        <span className="font-ledger rounded-[4px] bg-[var(--accent-soft)] px-2 py-0.5 text-xs font-semibold text-[var(--accent)]">
                          {cand.sources.join(" + ")}
                        </span>
                        <span className="text-sm text-[var(--text-secondary)]">
                          {cand.match === "isbn" ? "ISBN 精确匹配" : "书名匹配"}
                        </span>
                      </div>
                      <div className="font-editorial mt-1 truncate text-base font-bold text-[var(--text-primary)]">
                        {cand.title}
                      </div>
                      <div className="mt-0.5 truncate text-sm text-[var(--text-secondary)]">
                        {[cand.authors?.join("、"), cand.publisher, cand.published, cand.isbn]
                          .filter(Boolean)
                          .join(" · ")}
                      </div>
                    </div>

                    {active && (
                      <div className="flex h-7 w-7 shrink-0 items-center justify-center rounded-[5px] bg-[var(--cta-bg)] text-[var(--cta-fg)]">
                        <Check className="h-4 w-4 stroke-[2.5]" />
                      </div>
                    )}
                  </button>
                );
              })}
            </div>
          )}

          {activeCand && (
            <div className="pt-2">
              <button
                type="button"
                onClick={() => setShowAdvanced((v) => !v)}
                className="inline-flex items-center gap-1.5 text-sm font-semibold text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
              >
                {showAdvanced ? (
                  <ChevronUp className="h-4 w-4" />
                ) : (
                  <ChevronDown className="h-4 w-4" />
                )}
                调整写入字段 ({Object.values(checkedFields).filter(Boolean).length})
              </button>

              {showAdvanced && (
                <div className="mt-3 space-y-2.5 rounded-[6px] border border-[var(--border-subtle)] bg-[var(--bg-canvas)] p-4">
                  {activeCand.diff
                    .filter((d) => d.field !== "cover")
                    .map((d) => {
                      const checked = Boolean(checkedFields[d.field]);
                      const val = editedValues[d.field] ?? d.new;
                      return (
                        <div key={d.field} className="space-y-1.5">
                          <label className="inline-flex cursor-pointer items-center gap-2 text-sm font-semibold text-[var(--text-primary)]">
                            <input
                              type="checkbox"
                              checked={checked}
                              onChange={(e) =>
                                setCheckedFields((prev) => ({
                                  ...prev,
                                  [d.field]: e.target.checked,
                                }))
                              }
                              className="h-4 w-4 accent-[var(--accent)]"
                            />
                            {formatFieldLabel(d.field)}
                          </label>
                          {d.editable && (
                            <input
                              type="text"
                              value={val}
                              onChange={(e) =>
                                setEditedValues((prev) => ({
                                  ...prev,
                                  [d.field]: e.target.value,
                                }))
                              }
                              className="h-9.5 w-full rounded-[6px] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3 text-sm text-[var(--text-primary)] outline-none focus:border-[var(--accent)]"
                            />
                          )}
                        </div>
                      );
                    })}
                </div>
              )}
            </div>
          )}
        </div>

        <div className="flex flex-wrap items-center justify-between gap-3 border-t border-[var(--border-subtle)] bg-[var(--bg-canvas)] px-6 py-4">
          <div className="flex flex-wrap items-center gap-4 text-sm font-medium text-[var(--text-primary)]">
            {activeCand?.cover_url && (
              <label className="inline-flex cursor-pointer items-center gap-2">
                <input
                  type="checkbox"
                  checked={includeCover}
                  onChange={(e) => setIncludeCover(e.target.checked)}
                  className="h-4 w-4 accent-[var(--accent)]"
                />
                更新封面
              </label>
            )}
            <label className="inline-flex cursor-pointer items-center gap-2">
              <input
                type="checkbox"
                checked={renameFile}
                onChange={(e) => setRenameFile(e.target.checked)}
                className="h-4 w-4 accent-[var(--accent)]"
              />
              规范重命名文件
            </label>
            {applyErr && <span className="text-[var(--status-err)]">{applyErr}</span>}
          </div>

          <button
            type="button"
            disabled={applying || !activeCand}
            onClick={handleApply}
            className="inline-flex h-10 items-center gap-2 rounded-[6px] bg-[var(--cta-bg)] px-5 text-[15px] font-semibold text-[var(--cta-fg)] hover:bg-[var(--cta-hover)] disabled:opacity-50"
          >
            {applying && <Loader2 className="h-4 w-4 animate-spin" />}
            应用封面与信息
          </button>
        </div>
      </div>
    </div>
  );
}
