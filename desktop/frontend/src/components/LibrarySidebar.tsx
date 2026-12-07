import { Loader2, User } from "lucide-react";
import { LayoutGroup, motion } from "motion/react";
import { PILL_SPRING } from "../lib/motion";
import type { BootstrapState, LocalBook } from "../types";
import {
  AnimBookmarkIcon,
  AnimBookshelfIcon,
  AnimCompassIcon,
  AnimDownloadBookIcon,
  AnimSettingsGearIcon,
  AnimSunMoonIcon,
} from "./AnimatedBookIcons";
import { BookMarkEmblem } from "./BookMotion";

export type NavMode = "discover" | "favorites" | "transfers" | "search" | "library";

interface LibrarySidebarProps {
  navMode: NavMode;
  onSelectNav: (nav: NavMode) => void;
  localBooks: LocalBook[];
  favoritesCount: number;
  historyCount: number;
  runningTaskCount: number;
  bootstrap: BootstrapState | null;
  probingMirror: boolean;
  colorScheme: "paper" | "graphite";
  onToggleColorScheme: () => void;
  hasAvailableUpdate?: boolean;
  availableUpdateVersion?: string;
  onOpenSettings: () => void;
  onOpenAuth: () => void;
}

export function LibrarySidebar({
  navMode,
  onSelectNav,
  localBooks,
  favoritesCount,
  historyCount,
  runningTaskCount,
  bootstrap,
  probingMirror,
  colorScheme,
  onToggleColorScheme,
  hasAvailableUpdate,
  availableUpdateVersion,
  onOpenSettings,
  onOpenAuth,
}: LibrarySidebarProps) {
  const auth = bootstrap?.auth;
  const profile = auth?.profile;
  const remaining = profile?.quota_known
    ? `${profile.daily_remaining}/${profile.daily_allowed}`
    : "";

  return (
    <aside className="flex h-full w-[256px] shrink-0 flex-col border-r border-[var(--border-subtle)] bg-[var(--bg-sidebar)] select-none">
      {/* Top macOS traffic-light draggable bar */}
      <div
        className="group flex h-[52px] shrink-0 items-center gap-2.5 pr-4 pl-[92px]"
        style={{ WebkitAppRegion: "drag" } as React.CSSProperties}
      >
        <BookMarkEmblem spinning={probingMirror} className="h-6 w-6 shrink-0" />
        <span className="font-editorial text-lg font-bold text-[var(--text-primary)]">
          Noctua
        </span>
      </div>

      {/* Navigation Sections */}
      <LayoutGroup id="sidebar-nav">
        <div className="scroll-pane flex-1 space-y-6 py-3 pl-3 pr-1">
          {/* Online Catalog */}
          <div>
            <div className="mb-2 border-b border-[var(--border-subtle)] px-2.5 pb-1.5 text-xs font-semibold tracking-wider text-[var(--text-muted)]">
              在线书城
            </div>
            <nav className="space-y-0.5">
              <SidebarNavItem
                icon={<AnimCompassIcon className="h-4 w-4" />}
                label="精选书架"
                active={navMode === "discover"}
                onClick={() => onSelectNav("discover")}
              />
              <SidebarNavItem
                icon={<AnimBookmarkIcon className="h-4 w-4" />}
                label="云端收藏"
                count={favoritesCount > 0 ? favoritesCount : undefined}
                active={navMode === "favorites"}
                onClick={() => onSelectNav("favorites")}
              />
              <SidebarNavItem
                icon={
                  runningTaskCount > 0 ? (
                    <Loader2 className="h-4 w-4 animate-spin text-[var(--accent)]" />
                  ) : (
                    <AnimDownloadBookIcon className="h-4 w-4" />
                  )
                }
                label="下载记录"
                count={runningTaskCount > 0 ? undefined : historyCount > 0 ? historyCount : undefined}
                activeBadge={runningTaskCount > 0 ? `进行中 ${runningTaskCount}` : undefined}
                active={navMode === "transfers"}
                onClick={() => onSelectNav("transfers")}
              />
            </nav>
          </div>

          {/* Local Library */}
          <div>
            <div className="mb-2 border-b border-[var(--border-subtle)] px-2.5 pb-1.5 text-xs font-semibold tracking-wider text-[var(--text-muted)]">
              本地书库
            </div>
            <nav className="space-y-0.5">
              <SidebarNavItem
                icon={<AnimBookshelfIcon className="h-4 w-4" />}
                label="全部藏书"
                count={localBooks.length}
                active={navMode === "library"}
                onClick={() => onSelectNav("library")}
              />
            </nav>
          </div>
        </div>
      </LayoutGroup>

      {/* Footer: Account + Theme & Settings */}
      <div className="space-y-2 border-t border-[var(--border-subtle)] p-3">
        {auth?.logged_in ? (
          <button
            type="button"
            onClick={onOpenAuth}
            className="flex w-full items-center justify-between gap-2 rounded-[6px] bg-[var(--bg-surface)] px-2.5 py-2 text-left ring-1 ring-[var(--border-subtle)] transition-colors hover:bg-[var(--bg-hover)]"
          >
            <span className="flex min-w-0 items-center gap-2">
              <span className="font-editorial flex h-6 w-6 shrink-0 items-center justify-center rounded-[4px] bg-[var(--cta-bg)] text-sm font-bold text-[var(--cta-fg)]">
                {(profile?.name || auth.email || "U").slice(0, 1).toUpperCase()}
              </span>
              <span className="truncate text-sm font-semibold text-[var(--text-primary)]">
                {profile?.name || auth.email || "已登录"}
              </span>
            </span>
            {remaining && (
              <span className="font-ledger shrink-0 rounded-[4px] bg-[var(--bg-subtle)] px-1.5 py-0.5 text-xs font-medium text-[var(--text-secondary)] ring-1 ring-[var(--border-subtle)]">
                余 {remaining}
              </span>
            )}
          </button>
        ) : (
          <button
            type="button"
            onClick={onOpenAuth}
            className="flex h-10 w-full items-center justify-center gap-2 rounded-[6px] bg-[var(--cta-bg)] text-[15px] font-semibold text-[var(--cta-fg)] transition-colors hover:bg-[var(--cta-hover)]"
          >
            <User className="h-4 w-4" />
            登录 Z-Library
          </button>
        )}

        <div className="grid grid-cols-2 gap-1.5 pt-0.5">
          <button
            type="button"
            title={colorScheme === "paper" ? "切换深色书斋" : "切换浅色绵纸"}
            aria-label={colorScheme === "paper" ? "切换深色书斋" : "切换浅色绵纸"}
            onClick={onToggleColorScheme}
            className="inline-flex h-9 items-center justify-center gap-1.5 rounded-[6px] border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 text-sm font-medium whitespace-nowrap text-[var(--text-primary)] transition-colors hover:bg-[var(--bg-hover)]"
          >
            <AnimSunMoonIcon
              scheme={colorScheme}
              className="h-4 w-4 shrink-0 text-[var(--text-secondary)]"
            />
            <span>{colorScheme === "paper" ? "夜读" : "白昼"}</span>
          </button>

          <button
            type="button"
            title={
              hasAvailableUpdate && availableUpdateVersion
                ? `设置（发现新版本 ${availableUpdateVersion}）`
                : "设置"
            }
            aria-label={hasAvailableUpdate ? "设置，发现新版本" : "设置"}
            onClick={onOpenSettings}
            className="relative inline-flex h-9 items-center justify-center gap-1.5 rounded-[6px] border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 text-sm font-medium whitespace-nowrap text-[var(--text-primary)] transition-colors hover:bg-[var(--bg-hover)]"
          >
            <AnimSettingsGearIcon className="h-4 w-4 shrink-0 text-[var(--text-secondary)]" />
            <span>设置</span>
            {hasAvailableUpdate && (
              <span
                className="h-2 w-2 shrink-0 rounded-full bg-[var(--accent)]"
                aria-hidden="true"
              />
            )}
          </button>
        </div>
      </div>
    </aside>
  );
}

function SidebarNavItem({
  icon,
  label,
  count,
  activeBadge,
  active,
  onClick,
}: {
  icon: React.ReactNode;
  label: string;
  count?: number;
  activeBadge?: string;
  active: boolean;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={`group relative z-10 flex w-full cursor-pointer items-center justify-between gap-2 rounded-[5px] px-2.5 py-2 text-left text-[15px] font-medium transition-colors ${
        active
          ? "font-semibold text-[var(--text-primary)]"
          : "text-[var(--text-secondary)] hover:bg-[var(--bg-hover)]/75 hover:text-[var(--text-primary)]"
      }`}
    >
      {active && (
        <motion.span
          layoutId="sidebar-nav-pill"
          transition={PILL_SPRING}
          aria-hidden="true"
          className="pointer-events-none absolute inset-0 -z-10 overflow-hidden rounded-[5px] bg-[var(--bg-surface)] shadow-2xs ring-1 ring-[var(--border-subtle)]"
        >
          <span className="absolute inset-y-1.5 left-0 w-[2.5px] rounded-r-full bg-[var(--accent)]" />
        </motion.span>
      )}
      <span className="flex min-w-0 items-center gap-2.5 pl-1">
        <span className={active ? "text-[var(--accent)]" : "text-[var(--text-muted)]"}>{icon}</span>
        <span className="truncate">{label}</span>
      </span>
      {activeBadge ? (
        <span className="font-ledger shrink-0 rounded-[4px] bg-[var(--accent-soft)] px-1.5 py-0.5 text-xs font-semibold text-[var(--accent)]">
          {activeBadge}
        </span>
      ) : count !== undefined ? (
        <span className="font-ledger shrink-0 text-xs font-medium text-[var(--text-muted)]">
          {count}
        </span>
      ) : null}
    </button>
  );
}
