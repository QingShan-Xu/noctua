import { useEffect, useRef, useState } from "react";
import { ChevronDown, ChevronRight, Clock, Mail, Smartphone, X } from "lucide-react";
import type { BootstrapState, MirrorHealthStatus } from "../types";
import { AnimLoupeIcon, AnimPaperPlaneIcon } from "./AnimatedBookIcons";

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

interface QuietMirrorStatusButtonProps {
  domain: string;
  mirrorHealth: MirrorHealthStatus | null;
  probingMirror: boolean;
  onClick: () => void;
}

export function QuietMirrorStatusButton({
  domain,
  mirrorHealth,
  probingMirror,
  onClick,
}: QuietMirrorStatusButtonProps) {
  const domainLabel = (domain || "https://z-lib.gd").replace(/^https?:\/\//, "");
  const isChecking = probingMirror || !mirrorHealth || mirrorHealth.status === "checking";
  const isUnhealthy = !isChecking && mirrorHealth.status === "unhealthy";
  const detailText = isChecking
    ? `${domainLabel} · 连接中`
    : isUnhealthy
      ? `${domainLabel} · 不可用`
      : `${domainLabel} · ${mirrorHealth.latency_ms} ms`;

  return (
    <div className="group relative">
      <button
        type="button"
        aria-label={`线路状态：${detailText}`}
        onClick={onClick}
        className={`inline-flex h-8 items-center gap-2 rounded-[6px] border px-2.5 text-xs font-medium whitespace-nowrap transition-colors ${
          isUnhealthy
            ? "border-[var(--status-err)]/40 bg-[var(--status-err-soft)] text-[var(--status-err)] hover:opacity-90"
            : "border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
        }`}
      >
        <span
          className={`h-2 w-2 shrink-0 rounded-full ${
            isUnhealthy
              ? "bg-[var(--status-err)]"
              : isChecking
                ? "animate-pulse bg-[var(--cat-amber)]"
                : "bg-[var(--status-ok)]"
          }`}
        />
        <span>{isUnhealthy ? "线路异常" : isChecking ? "连接中" : "线路"}</span>
      </button>

      <div
        role="tooltip"
        className="font-ledger pointer-events-none invisible absolute top-9.5 right-0 z-50 rounded-[6px] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-2.5 py-1.5 text-xs whitespace-nowrap text-[var(--text-primary)] opacity-0 shadow-md transition-opacity duration-150 group-hover:visible group-hover:opacity-100"
      >
        {detailText}
      </div>
    </div>
  );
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
  const activeDomain = bootstrap?.auth.domain || "https://z-lib.gd";
  const effectiveHealth = mirrorHealth || bootstrap?.mirror_health || null;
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
          <div className="group flex h-9 w-full items-center gap-2 rounded-[6px] border border-[var(--border-subtle)] bg-[var(--bg-surface)] pr-2.5 pl-3 transition-colors focus-within:border-[var(--accent)]">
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
                className="rounded-[4px] p-1 text-[var(--text-muted)] hover:bg-[var(--bg-subtle)] hover:text-[var(--text-primary)]"
              >
                <X className="h-4 w-4" />
              </button>
            ) : (
              <kbd className="font-ledger hidden rounded-[4px] bg-[var(--bg-subtle)] px-1.5 py-0.5 text-xs font-medium text-[var(--text-muted)] sm:inline-block">
                ⌘K
              </kbd>
            )}
          </div>
        </form>

        {showRecentDropdown && (
          <div
            onMouseDown={(e) => e.preventDefault()}
            className="modal-enter absolute top-11 right-0 left-0 rounded-[8px] border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3 shadow-xl"
          >
            <div className="mb-2 flex items-center justify-between">
              <span className="inline-flex items-center gap-1.5 text-xs font-semibold text-[var(--text-muted)]">
                <Clock className="h-3.5 w-3.5" />
                最近搜索
              </span>
              <button
                type="button"
                onClick={onClearRecentSearches}
                className="text-xs font-medium text-[var(--text-muted)] hover:text-[var(--text-primary)]"
              >
                清空
              </button>
            </div>
            <div className="flex flex-wrap gap-2">
              {recentSearches.map((item) => (
                <div
                  key={item}
                  className="inline-flex items-center rounded-[5px] border border-[var(--border-subtle)] bg-[var(--bg-canvas)] text-sm text-[var(--text-primary)] transition-colors hover:border-[var(--accent)]/50 hover:bg-[var(--bg-subtle)]"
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
                    className="pr-2 pl-1 text-[var(--text-muted)] hover:text-[var(--status-err)]"
                  >
                    <X className="h-3.5 w-3.5" />
                  </button>
                </div>
              ))}
            </div>
          </div>
        )}
      </div>

      {/* Right Toolbar: Grouped Delivery Popover + Quiet Mirror Status */}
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
            className={`group inline-flex h-8 items-center gap-1.5 rounded-[6px] border px-2.5 text-xs font-medium whitespace-nowrap transition-colors ${
              deliveryOpen
                ? "border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--accent)]"
                : "border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
            }`}
          >
            <AnimPaperPlaneIcon className="h-3.5 w-3.5 shrink-0 text-[var(--text-muted)]" />
            <span>传书</span>
            {connectedCount > 0 && (
              <span className="font-ledger inline-flex items-center gap-1 rounded-[4px] bg-[var(--bg-subtle)] px-1.5 py-0.5 text-[11px] leading-none font-semibold text-[var(--text-primary)]">
                <span className="h-1.5 w-1.5 rounded-full bg-[var(--status-ok)]" />
                {connectedCount}/2
              </span>
            )}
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
              className="modal-enter absolute top-10 right-0 z-40 w-80 rounded-[8px] border border-[var(--border-strong)] bg-[var(--bg-surface)] p-2 shadow-xl"
            >
              <div className="flex items-center justify-between border-b border-[var(--border-subtle)] px-2.5 pt-1.5 pb-2">
                <span className="text-sm font-semibold text-[var(--text-primary)]">传书设备</span>
                <span className="font-ledger text-xs text-[var(--text-muted)]">
                  {connectedCount}/2 已连接
                </span>
              </div>

              <div className="mt-1 space-y-1">
                <button
                  type="button"
                  onClick={() => {
                    setDeliveryOpen(false);
                    onOpenWeRead();
                  }}
                  className="flex w-full items-center justify-between gap-3 rounded-[6px] px-2.5 py-2.5 text-left transition-colors hover:bg-[var(--bg-subtle)]"
                >
                  <div className="flex min-w-0 items-center gap-3">
                    <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-[6px] bg-[var(--bg-canvas)] text-[var(--text-secondary)] ring-1 ring-[var(--border-subtle)]">
                      <Smartphone className="h-4 w-4" />
                    </div>
                    <div className="min-w-0">
                      <div className="flex items-center gap-2">
                        <span className="text-[15px] font-semibold text-[var(--text-primary)]">
                          微信读书
                        </span>
                        <span
                          className={`inline-flex items-center gap-1 rounded-[4px] px-2 py-0.5 text-xs font-medium ${
                            wereadConnected
                              ? "bg-[var(--status-ok-soft)] text-[var(--status-ok)]"
                              : "bg-[var(--bg-subtle)] text-[var(--text-muted)]"
                          }`}
                        >
                          <span
                            className={`h-1.5 w-1.5 rounded-full ${
                              wereadConnected ? "bg-[var(--status-ok)]" : "bg-[var(--border-strong)]"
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
                  className="flex w-full items-center justify-between gap-3 rounded-[6px] px-2.5 py-2.5 text-left transition-colors hover:bg-[var(--bg-subtle)]"
                >
                  <div className="flex min-w-0 items-center gap-3">
                    <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-[6px] bg-[var(--bg-canvas)] text-[var(--text-secondary)] ring-1 ring-[var(--border-subtle)]">
                      <Mail className="h-4 w-4" />
                    </div>
                    <div className="min-w-0">
                      <div className="flex items-center gap-2">
                        <span className="text-[15px] font-semibold text-[var(--text-primary)]">
                          Kindle
                        </span>
                        <span
                          className={`inline-flex items-center gap-1 rounded-[4px] px-2 py-0.5 text-xs font-medium ${
                            kindleConnected
                              ? "bg-[var(--status-ok-soft)] text-[var(--status-ok)]"
                              : "bg-[var(--bg-subtle)] text-[var(--text-muted)]"
                          }`}
                        >
                          <span
                            className={`h-1.5 w-1.5 rounded-full ${
                              kindleConnected ? "bg-[var(--status-ok)]" : "bg-[var(--border-strong)]"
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

        <QuietMirrorStatusButton
          domain={activeDomain}
          mirrorHealth={effectiveHealth}
          probingMirror={probingMirror}
          onClick={() => {
            setDeliveryOpen(false);
            onOpenMirror();
          }}
        />
      </div>
    </header>
  );
}
