import { useEffect, useRef, useState } from "react";
import { ChevronDown, ChevronRight, Clock, Mail, Smartphone, X } from "lucide-react";
import type { BootstrapState, MirrorHealthStatus } from "../types";
import { AnimGlobeOrbitIcon, AnimLoupeIcon, AnimPaperPlaneIcon } from "./AnimatedBookIcons";

interface TopBarProps {
  query: string;
  onQueryChange: (q: string) => void;
  onSubmitSearch: (q: string) => void;
  onClearSearch: () => void;
  recentSearches: string[];
  onSelectRecentSearch: (q: string) => void;
  onRemoveRecentSearch: (q: string) => void;
  onClearRecentSearches: () => void;
  bootstrap: BootstrapState | null;
  mirrorHealth: MirrorHealthStatus | null;
  probingMirror: boolean;
  onOpenMirror: () => void;
  onOpenWeRead: () => void;
  onOpenKindle: () => void;
}

export function TopBar({
  query,
  onQueryChange,
  onSubmitSearch,
  onClearSearch,
  recentSearches,
  onSelectRecentSearch,
  onRemoveRecentSearch,
  onClearRecentSearches,
  bootstrap,
  mirrorHealth,
  probingMirror,
  onOpenMirror,
  onOpenWeRead,
  onOpenKindle,
}: TopBarProps) {
  const inputRef = useRef<HTMLInputElement>(null);
  const deliveryRef = useRef<HTMLDivElement>(null);
  const [focused, setFocused] = useState(false);
  const [deliveryOpen, setDeliveryOpen] = useState(false);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setDeliveryOpen(false);
        inputRef.current?.focus();
        inputRef.current?.select();
      } else if (e.key === "Escape" && deliveryOpen) {
        e.stopPropagation();
        setDeliveryOpen(false);
      }
    };
    window.addEventListener("keydown", onKeyDown, true);
    return () => window.removeEventListener("keydown", onKeyDown, true);
  }, [deliveryOpen]);

  useEffect(() => {
    if (!deliveryOpen) return;
    const onMouseDown = (e: MouseEvent) => {
      if (deliveryRef.current && !deliveryRef.current.contains(e.target as Node)) {
        setDeliveryOpen(false);
      }
    };
    window.addEventListener("mousedown", onMouseDown);
    return () => window.removeEventListener("mousedown", onMouseDown);
  }, [deliveryOpen]);

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    setFocused(false);
    inputRef.current?.blur();
    onSubmitSearch(query);
  };

  const showRecentDropdown = focused && !query.trim() && recentSearches.length > 0;
  const domainLabel = (bootstrap?.auth.domain || "https://z-lib.gd").replace(/^https?:\/\//, "");
  const effectiveHealth = mirrorHealth || bootstrap?.mirror_health || null;
  const isChecking = probingMirror || !effectiveHealth || effectiveHealth.status === "checking";
  const isUnhealthy = !isChecking && effectiveHealth.status === "unhealthy";
  const latencyLabel = isChecking
    ? "检测中"
    : isUnhealthy
      ? "不可用"
      : `${effectiveHealth.latency_ms} ms`;
  const wereadConnected = Boolean(bootstrap?.weread.logged_in);
  const kindleConnected = Boolean(bootstrap?.kindle.config?.to);
  const connectedCount = Number(wereadConnected) + Number(kindleConnected);

  return (
    <header
      className="relative z-30 flex h-[52px] shrink-0 items-center justify-between gap-4 border-b border-[var(--border-subtle)] bg-[var(--bg-canvas)] px-5 select-none"
      style={{ WebkitAppRegion: "drag" } as React.CSSProperties}
    >
      {/* Clean Search Input + Recent Search Pills Popover */}
      <div
        className="relative flex max-w-lg flex-1 items-center"
        style={{ WebkitAppRegion: "no-drag" } as React.CSSProperties}
      >
        <form onSubmit={handleSubmit} className="w-full">
          <div className="group flex h-9 w-full items-center gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] pr-2.5 pl-3 transition-colors focus-within:border-[var(--accent)]">
            <AnimLoupeIcon className="h-4 w-4 shrink-0 text-[var(--text-muted)] group-focus-within:text-[var(--accent)]" />
            <input
              ref={inputRef}
              type="text"
              value={query}
              onFocus={() => {
                setDeliveryOpen(false);
                setFocused(true);
              }}
              onBlur={() => setFocused(false)}
              onKeyDown={(e) => {
                if (e.key === "Escape") {
                  e.stopPropagation();
                  setFocused(false);
                  inputRef.current?.blur();
                }
              }}
              onChange={(e) => onQueryChange(e.target.value)}
              placeholder="搜索书名、作者、ISBN…"
              className="min-w-0 flex-1 bg-transparent text-[15px] text-[var(--text-primary)] placeholder-[var(--text-muted)] outline-none"
            />
            {query ? (
              <button
                type="button"
                aria-label="清空搜索"
                onClick={onClearSearch}
                className="rounded-md p-1 text-[var(--text-muted)] hover:bg-[var(--bg-subtle)] hover:text-[var(--text-primary)]"
              >
                <X className="h-4 w-4" />
              </button>
            ) : (
              <kbd className="hidden rounded-md bg-[var(--bg-subtle)] px-1.5 py-0.5 text-sm font-medium text-[var(--text-muted)] sm:inline-block">
                ⌘K
              </kbd>
            )}
          </div>
        </form>

        {showRecentDropdown && (
          <div
            onMouseDown={(e) => e.preventDefault()}
            className="modal-enter absolute top-11 right-0 left-0 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3 shadow-xl"
          >
            <div className="mb-2 flex items-center justify-between">
              <span className="inline-flex items-center gap-1.5 text-sm font-semibold text-[var(--text-muted)]">
                <Clock className="h-3.5 w-3.5" />
                最近搜索
              </span>
              <button
                type="button"
                onClick={onClearRecentSearches}
                className="text-sm font-medium text-[var(--text-muted)] hover:text-[var(--text-primary)]"
              >
                清空
              </button>
            </div>
            <div className="flex flex-wrap gap-2">
              {recentSearches.map((item) => (
                <div
                  key={item}
                  className="inline-flex items-center rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)] text-sm text-[var(--text-primary)] transition-colors hover:border-[var(--accent)]/50 hover:bg-[var(--bg-subtle)]"
                >
                  <button
                    type="button"
                    onClick={() => {
                      setFocused(false);
                      inputRef.current?.blur();
                      onSelectRecentSearch(item);
                    }}
                    className="max-w-[200px] truncate py-1 pr-1.5 pl-2.5 font-medium"
                  >
                    {item}
                  </button>
                  <button
                    type="button"
                    title="移除"
                    aria-label={`移除 ${item}`}
                    onClick={() => onRemoveRecentSearch(item)}
                    className="pr-2 pl-1 text-[var(--text-muted)] hover:text-rose-500"
                  >
                    <X className="h-3.5 w-3.5" />
                  </button>
                </div>
              ))}
            </div>
          </div>
        )}
      </div>

      {/* Right Toolbar: Grouped Delivery Popover + Far-Right Source Latency Pill */}
      <div
        className="flex shrink-0 items-center gap-2"
        style={{ WebkitAppRegion: "no-drag" } as React.CSSProperties}
      >
        <div ref={deliveryRef} className="relative">
          <button
            type="button"
            aria-expanded={deliveryOpen}
            aria-haspopup="dialog"
            onClick={() => setDeliveryOpen((v) => !v)}
            className={`group inline-flex h-8 items-center gap-1.5 rounded-lg border px-3 text-sm font-medium whitespace-nowrap transition-colors ${
              deliveryOpen
                ? "border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--accent)]"
                : "border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-primary)] hover:bg-[var(--bg-hover)]"
            }`}
          >
            <AnimPaperPlaneIcon className="h-4 w-4 shrink-0 text-[var(--text-muted)]" />
            <span>传书</span>
            <span
              className={`rounded-md px-1.5 py-0.5 text-sm leading-none font-semibold ${
                connectedCount > 0
                  ? "bg-emerald-500/15 text-emerald-700 dark:text-emerald-300"
                  : "bg-[var(--bg-subtle)] text-[var(--text-muted)]"
              }`}
            >
              {connectedCount}/2
            </span>
            <ChevronDown
              className={`h-3.5 w-3.5 text-[var(--text-muted)] transition-transform duration-150 ${
                deliveryOpen ? "rotate-180" : ""
              }`}
            />
          </button>

          {deliveryOpen && (
            <div
              role="dialog"
              aria-label="传书设备"
              className="modal-enter absolute top-10 right-0 z-40 w-80 rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-2 shadow-xl"
            >
              <div className="flex items-center justify-between px-2.5 pt-1.5 pb-2">
                <span className="text-sm font-semibold text-[var(--text-primary)]">传书设备</span>
                <span className="text-sm text-[var(--text-muted)]">{connectedCount}/2 已连接</span>
              </div>

              <div className="space-y-1">
                <button
                  type="button"
                  onClick={() => {
                    setDeliveryOpen(false);
                    onOpenWeRead();
                  }}
                  className="flex w-full items-center justify-between gap-3 rounded-xl px-2.5 py-2.5 text-left transition-colors hover:bg-[var(--bg-subtle)]"
                >
                  <div className="flex min-w-0 items-center gap-3">
                    <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-[var(--bg-canvas)] text-[var(--text-secondary)] ring-1 ring-[var(--border-subtle)]">
                      <Smartphone className="h-4 w-4" />
                    </div>
                    <div className="min-w-0">
                      <div className="flex items-center gap-2">
                        <span className="text-[15px] font-semibold text-[var(--text-primary)]">
                          微信读书
                        </span>
                        <span
                          className={`inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-sm font-medium ${
                            wereadConnected
                              ? "bg-emerald-500/15 text-emerald-700 dark:text-emerald-300"
                              : "bg-[var(--bg-subtle)] text-[var(--text-muted)]"
                          }`}
                        >
                          <span
                            className={`h-1.5 w-1.5 rounded-full ${
                              wereadConnected ? "bg-emerald-500" : "bg-[var(--border-strong)]"
                            }`}
                          />
                          {wereadConnected ? "已连接" : "未连接"}
                        </span>
                      </div>
                      <div className="mt-0.5 truncate text-sm text-[var(--text-secondary)]">
                        {wereadConnected
                          ? bootstrap?.weread.name || "已绑定账号"
                          : "微信扫码后一键导入书架"}
                      </div>
                    </div>
                  </div>
                  <ChevronRight className="h-4 w-4 shrink-0 text-[var(--text-muted)]" />
                </button>

                <button
                  type="button"
                  onClick={() => {
                    setDeliveryOpen(false);
                    onOpenKindle();
                  }}
                  className="flex w-full items-center justify-between gap-3 rounded-xl px-2.5 py-2.5 text-left transition-colors hover:bg-[var(--bg-subtle)]"
                >
                  <div className="flex min-w-0 items-center gap-3">
                    <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-[var(--bg-canvas)] text-[var(--text-secondary)] ring-1 ring-[var(--border-subtle)]">
                      <Mail className="h-4 w-4" />
                    </div>
                    <div className="min-w-0">
                      <div className="flex items-center gap-2">
                        <span className="text-[15px] font-semibold text-[var(--text-primary)]">
                          Kindle
                        </span>
                        <span
                          className={`inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-sm font-medium ${
                            kindleConnected
                              ? "bg-emerald-500/15 text-emerald-700 dark:text-emerald-300"
                              : "bg-[var(--bg-subtle)] text-[var(--text-muted)]"
                          }`}
                        >
                          <span
                            className={`h-1.5 w-1.5 rounded-full ${
                              kindleConnected ? "bg-emerald-500" : "bg-[var(--border-strong)]"
                            }`}
                          />
                          {kindleConnected ? "已配置" : "未配置"}
                        </span>
                      </div>
                      <div className="mt-0.5 truncate text-sm text-[var(--text-secondary)]">
                        {kindleConnected
                          ? bootstrap?.kindle.config?.to
                          : "填写接收邮箱即可邮件推送"}
                      </div>
                    </div>
                  </div>
                  <ChevronRight className="h-4 w-4 shrink-0 text-[var(--text-muted)]" />
                </button>
              </div>
            </div>
          )}
        </div>

        <button
          type="button"
          title={`当前原站：${domainLabel} · ${latencyLabel}`}
          aria-label={`线路状态 ${latencyLabel}`}
          onClick={() => {
            setDeliveryOpen(false);
            onOpenMirror();
          }}
          className={`group inline-flex h-8 items-center gap-1.5 rounded-lg border px-2.5 text-sm font-semibold whitespace-nowrap transition-colors ${
            isUnhealthy
              ? "border-rose-500/35 bg-rose-500/12 text-rose-700 hover:bg-rose-500/18 dark:border-rose-500/35 dark:bg-rose-500/15 dark:text-rose-300"
              : "border-emerald-500/35 bg-emerald-500/12 text-emerald-700 hover:bg-emerald-500/18 dark:border-emerald-500/30 dark:bg-emerald-500/15 dark:text-emerald-300"
          }`}
        >
          <AnimGlobeOrbitIcon
            probing={isChecking}
            className={`h-4 w-4 shrink-0 ${
              isUnhealthy
                ? "text-rose-600 dark:text-rose-400"
                : "text-emerald-600 dark:text-emerald-400"
            }`}
          />
          <span className="tabular-nums">{latencyLabel}</span>
        </button>
      </div>
    </header>
  );
}
