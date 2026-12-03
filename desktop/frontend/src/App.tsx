import { useCallback, useEffect, useRef, useState } from "react";
import { bookRef, bridge, isWailsEnv, onEvent, uploadDroppedFiles } from "./lib/bridge";
import { BookMarkEmblem } from "./components/BookMotion";
import type {
  BootstrapState,
  DroppedBooksEvent,
  HistoryItem,
  HistoryResult,
  LocalBook,
  MirrorHealthStatus,
  SearchResult,
  TransferTask,
  UpdateStatus,
  ZLibBook,
} from "./types";
import { TopBar } from "./components/TopBar";
import { LibrarySidebar, type NavMode } from "./components/LibrarySidebar";
import { LoginScreen } from "./components/LoginScreen";
import {
  dedupeShelfBooks,
  type DiscoverFilter,
  historyItemToZLibBook,
  MainStage,
} from "./components/MainStage";
import { RightPanel, type RightPanelMode } from "./components/RightPanel";
import { AuthModal } from "./components/AuthModal";
import { MirrorModal } from "./components/MirrorModal";
import { WeReadQRModal } from "./components/WeReadQRModal";
import { KindleSettingsModal } from "./components/KindleSettingsModal";
import { MetadataScraperModal } from "./components/MetadataScraperModal";
import { AppSettingsModal } from "./components/AppSettingsModal";

interface Toast {
  id: number;
  msg: string;
  isError?: boolean;
}

type PendingAction =
  | { kind: "search"; query: string; page: number; fmt: string; lang: string; order: string }
  | { kind: "download"; book: ZLibBook; afterAction: "" | "weread" | "kindle" }
  | { kind: "send_weread"; path: string }
  | { kind: "send_kindle"; path: string }
  | null;

export default function App() {
  const [bootstrap, setBootstrap] = useState<BootstrapState | null>(null);
  const [mirrorHealth, setMirrorHealth] = useState<MirrorHealthStatus | null>(null);
  const [updateStatus, setUpdateStatus] = useState<UpdateStatus | null>(null);
  const [probingMirror, setProbingMirror] = useState(false);

  const [navMode, setNavMode] = useState<NavMode>("discover");
  const [viewLayout, setViewLayout] = useState<"grid" | "list">("grid");
  const [discoverFilter, setDiscoverFilter] = useState<DiscoverFilter>("all");
  const [libraryFormatFilter, setLibraryFormatFilter] = useState("");
  const [colorScheme, setColorScheme] = useState<"paper" | "graphite">("paper");
  const [recentSearches, setRecentSearches] = useState<string[]>([]);
  const [isDraggingFiles, setIsDraggingFiles] = useState(false);

  const [popular, setPopular] = useState<ZLibBook[]>([]);
  const [recommended, setRecommended] = useState<ZLibBook[]>([]);
  const [favorites, setFavorites] = useState<ZLibBook[]>([]);
  const [historyItems, setHistoryItems] = useState<HistoryItem[]>([]);
  const [feedLoading, setFeedLoading] = useState(false);

  const [query, setQuery] = useState("");
  const [formatFilter, setFormatFilter] = useState("");
  const [langFilter, setLangFilter] = useState("");
  const [orderFilter, setOrderFilter] = useState("popular");
  const [searchBooks, setSearchBooks] = useState<ZLibBook[]>([]);
  const [searchPage, setSearchPage] = useState(1);
  const [searchTotalPages, setSearchTotalPages] = useState(1);
  const [searching, setSearching] = useState(false);
  const [searchError, setSearchError] = useState("");

  const [localBooks, setLocalBooks] = useState<LocalBook[]>([]);
  const [tasks, setTasks] = useState<TransferTask[]>([]);
  const [rightMode, setRightMode] = useState<RightPanelMode>(null);

  const [authModalOpen, setAuthModalOpen] = useState(false);
  const [mirrorModalOpen, setMirrorModalOpen] = useState(false);
  const [wereadQROpen, setWeReadQROpen] = useState(false);
  const [kindleModalOpen, setKindleModalOpen] = useState(false);
  const [settingsModalOpen, setSettingsModalOpen] = useState(false);
  const [scraperBook, setScraperBook] = useState<LocalBook | null>(null);
  const [toasts, setToasts] = useState<Toast[]>([]);
  const pendingRef = useRef<PendingAction>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);

  const notify = useCallback((msg: string, isError = false) => {
    const id = Date.now() + Math.random();
    setToasts((prev) => [...prev.slice(-2), { id, msg, isError }]);
    setTimeout(() => {
      setToasts((prev) => prev.filter((t) => t.id !== id));
    }, 3200);
  }, []);

  const refreshBootstrap = useCallback(async () => {
    try {
      const state = await bridge.getBootstrapState();
      setBootstrap(state);
      if (state.mirror_health) {
        setMirrorHealth(state.mirror_health);
      }
      if (state.update_status) {
        setUpdateStatus(state.update_status);
      }
      if (state.settings?.color_scheme === "graphite" || state.settings?.color_scheme === "paper") {
        setColorScheme(state.settings.color_scheme);
      }
      if (state.settings?.recent_searches) {
        setRecentSearches(state.settings.recent_searches);
      }
      if (state.tasks) setTasks(state.tasks);
      return state;
    } catch (err) {
      notify(err instanceof Error ? err.message : String(err), true);
      return null;
    }
  }, [notify]);

  const refreshLocalLibrary = useCallback(async () => {
    try {
      const list = await bridge.scanLocalLibrary();
      setLocalBooks(list || []);
    } catch {
      // keep existing list
    }
  }, []);

  // Startup: load state, scan local books, and silently auto-select fastest healthy mirror
  useEffect(() => {
    refreshBootstrap().then((state) => {
      if (state && !state.auth.logged_in) {
        setProbingMirror(true);
        bridge
          .autoSelectMirror()
          .then((updated) => setBootstrap(updated))
          .catch(() => {})
          .finally(() => setProbingMirror(false));
      }
    });
    refreshLocalLibrary();
  }, [refreshBootstrap, refreshLocalLibrary]);

  // Load curated shelves & favorites when logged in
  useEffect(() => {
    if (!bootstrap?.auth.logged_in) {
      setPopular([]);
      setRecommended([]);
      setFavorites([]);
      setHistoryItems([]);
      return;
    }
    let active = true;
    setFeedLoading(true);
    Promise.allSettled([
      bridge.getFeed<SearchResult>("popular", 1),
      bridge.getFeed<SearchResult>("recommended", 1),
      bridge.getFeed<SearchResult>("favorites", 1),
      bridge.getFeed<HistoryResult>("history", 1),
    ])
      .then(([pop, rec, fav, hist]) => {
        if (!active) return;
        if (pop.status === "fulfilled") setPopular(pop.value.books || []);
        if (rec.status === "fulfilled") setRecommended(rec.value.books || []);
        if (fav.status === "fulfilled") setFavorites(fav.value.books || []);
        if (hist.status === "fulfilled") setHistoryItems(hist.value.items || []);
      })
      .finally(() => {
        if (active) setFeedLoading(false);
      });
    return () => {
      active = false;
    };
  }, [bootstrap?.auth.logged_in, bootstrap?.auth.domain]);

  // Live backend events (tasks, quota, library, native file drop)
  useEffect(() => {
    const unsubTask = onEvent<TransferTask>("task:update", (task) => {
      setTasks((prev) => {
        const idx = prev.findIndex((x) => x.id === task.id);
        if (idx >= 0) {
          const copy = [...prev];
          copy[idx] = task;
          return copy;
        }
        return [task, ...prev];
      });
    });
    const unsubQuota = onEvent("quota:refresh", () => {
      bridge
        .refreshProfile()
        .then((profile) => {
          setBootstrap((prev) =>
            prev ? { ...prev, auth: { ...prev.auth, profile } } : prev,
          );
        })
        .catch(() => {});
    });
    const unsubLib = onEvent("library:refresh", () => {
      refreshLocalLibrary();
    });
    const unsubDrag = onEvent<boolean>("filedrop:dragging", (dragging) => {
      setIsDraggingFiles(Boolean(dragging));
    });
    const unsubDropped = onEvent<DroppedBooksEvent>("filedrop:imported", (ev) => {
      setIsDraggingFiles(false);
      const nextBooks = ev.books || [];
      setLocalBooks(nextBooks);
      setNavMode("library");
      if (nextBooks[0]) {
        setRightMode({ kind: "local", book: nextBooks[0] });
      }
      notify(`已拖入 ${ev.count} 本书`);
    });
    const unsubDropErr = onEvent<string>("filedrop:error", (msg) => {
      setIsDraggingFiles(false);
      if (msg) notify(msg, true);
    });
    const unsubMirrorHealth = onEvent<MirrorHealthStatus>("mirror:health", (health) => {
      setMirrorHealth(health);
    });
    const unsubUpdateStatus = onEvent<UpdateStatus>("update:status", (st) => {
      setUpdateStatus(st);
    });
    return () => {
      unsubTask();
      unsubQuota();
      unsubLib();
      unsubDrag();
      unsubDropped();
      unsubDropErr();
      unsubMirrorHealth();
      unsubUpdateStatus();
    };
  }, [notify, refreshLocalLibrary]);

  const persistRecentSearches = useCallback(
    async (nextList: string[], baseState?: BootstrapState | null) => {
      setRecentSearches(nextList);
      const current = baseState || bootstrap;
      if (!current?.settings) return;
      try {
        const updated = await bridge.saveSettings({
          ...current.settings,
          recent_searches: nextList,
        });
        setBootstrap(updated);
      } catch {
        // keep in-memory recent searches
      }
    },
    [bootstrap],
  );

  const executeSearch = useCallback(
    async (
      targetQuery: string,
      targetPage = 1,
      fmt = formatFilter,
      lang = langFilter,
      order = orderFilter,
      stateOverride?: BootstrapState,
    ) => {
      const trimmed = targetQuery.trim();
      if (!trimmed) {
        setNavMode("discover");
        return;
      }
      const activeBootstrap = stateOverride || bootstrap;
      if (!activeBootstrap?.auth.logged_in) {
        pendingRef.current = {
          kind: "search",
          query: trimmed,
          page: targetPage,
          fmt,
          lang,
          order,
        };
        setAuthModalOpen(true);
        return;
      }
      if (targetPage === 1) {
        const nextRecent = [trimmed, ...recentSearches.filter((x) => x !== trimmed)].slice(0, 8);
        persistRecentSearches(nextRecent, activeBootstrap);
      }
      setNavMode("search");
      setSearching(true);
      setSearchError("");
      try {
        const res = await bridge.searchBooks({
          query: trimmed,
          page: targetPage,
          count: 25,
          exact: false,
          from_year: 0,
          to_year: 0,
          languages: lang ? [lang] : [],
          extensions: fmt ? [fmt] : [],
          order,
        });
        setSearchBooks(res.books || []);
        setSearchPage(res.page || targetPage);
        setSearchTotalPages(Math.max(1, res.total_pages || 1));
      } catch (err) {
        setSearchError(err instanceof Error ? err.message : String(err));
        setSearchBooks([]);
      } finally {
        setSearching(false);
      }
    },
    [bootstrap, formatFilter, langFilter, orderFilter, persistRecentSearches, recentSearches],
  );

  const handleImportLocal = async () => {
    if (!isWailsEnv()) {
      fileInputRef.current?.click();
      return;
    }
    try {
      const files = await bridge.pickEbookFiles();
      if (files && files.length > 0) {
        const next = await bridge.importFilesToLibrary(files);
        setLocalBooks(next);
        setNavMode("library");
        if (next[0]) setRightMode({ kind: "local", book: next[0] });
        notify(`已导入 ${files.length} 本书`);
      }
    } catch (err) {
      notify(err instanceof Error ? err.message : String(err), true);
    }
  };

  const handleBrowserFilePick = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const files = e.target.files;
    if (!files || files.length === 0) return;
    try {
      const ev = await uploadDroppedFiles(files);
      setLocalBooks(ev.books || []);
      setNavMode("library");
      if (ev.books?.[0]) {
        setRightMode({ kind: "local", book: ev.books[0] });
      }
      notify(`已导入 ${ev.count} 本书`);
    } catch (err) {
      notify(err instanceof Error ? err.message : String(err), true);
    } finally {
      e.target.value = "";
    }
  };

  const handleOpenBook = useCallback(
    async (path: string) => {
      try {
        await bridge.openBookFile(path);
      } catch (err) {
        notify(err instanceof Error ? err.message : String(err), true);
      }
    },
    [notify],
  );

  const handleDownloadOnline = useCallback(
    async (book: ZLibBook, afterAction: "" | "weread" | "kindle", stateOverride?: BootstrapState) => {
      const activeBootstrap = stateOverride || bootstrap;
      if (!activeBootstrap?.auth.logged_in) {
        pendingRef.current = { kind: "download", book, afterAction };
        setAuthModalOpen(true);
        return;
      }
      if (afterAction === "weread" && !activeBootstrap.weread.logged_in) {
        pendingRef.current = { kind: "download", book, afterAction };
        setWeReadQROpen(true);
        return;
      }
      if (afterAction === "kindle" && !activeBootstrap.kindle.config?.to) {
        pendingRef.current = { kind: "download", book, afterAction };
        setKindleModalOpen(true);
        return;
      }
      try {
        const task = await bridge.startDownload(book, afterAction);
        setTasks((prev) => [task, ...prev.filter((x) => x.id !== task.id)]);
        notify(`开始下载《${book.name}》`);
      } catch (err) {
        notify(err instanceof Error ? err.message : String(err), true);
      }
    },
    [bootstrap, notify],
  );

  const handleSendLocalWeRead = useCallback(
    async (path: string, stateOverride?: BootstrapState) => {
      const activeBootstrap = stateOverride || bootstrap;
      if (!activeBootstrap?.weread.logged_in) {
        pendingRef.current = { kind: "send_weread", path };
        setWeReadQROpen(true);
        return;
      }
      try {
        const task = await bridge.sendFileToWeRead(path);
        setTasks((prev) => [task, ...prev]);
        notify("已开始上传至微信读书");
      } catch (err) {
        notify(err instanceof Error ? err.message : String(err), true);
      }
    },
    [bootstrap, notify],
  );

  const handleSendLocalKindle = useCallback(
    async (path: string, stateOverride?: BootstrapState) => {
      const activeBootstrap = stateOverride || bootstrap;
      if (!activeBootstrap?.kindle.config?.to) {
        pendingRef.current = { kind: "send_kindle", path };
        setKindleModalOpen(true);
        return;
      }
      try {
        const task = await bridge.sendFileToKindle(path);
        setTasks((prev) => [task, ...prev]);
        notify("已开始推送至 Kindle");
      } catch (err) {
        notify(err instanceof Error ? err.message : String(err), true);
      }
    },
    [bootstrap, notify],
  );

  const resumePendingAction = useCallback(
    async (updatedState: BootstrapState | null) => {
      if (!updatedState) return;
      const pending = pendingRef.current;
      if (!pending) return;

      if (pending.kind === "search" && updatedState.auth.logged_in) {
        pendingRef.current = null;
        await executeSearch(
          pending.query,
          pending.page,
          pending.fmt,
          pending.lang,
          pending.order,
          updatedState,
        );
      } else if (pending.kind === "download" && updatedState.auth.logged_in) {
        if (pending.afterAction === "weread" && !updatedState.weread.logged_in) return;
        if (pending.afterAction === "kindle" && !updatedState.kindle.config?.to) return;
        pendingRef.current = null;
        await handleDownloadOnline(pending.book, pending.afterAction, updatedState);
      } else if (pending.kind === "send_weread" && updatedState.weread.logged_in) {
        pendingRef.current = null;
        await handleSendLocalWeRead(pending.path, updatedState);
      } else if (pending.kind === "send_kindle" && updatedState.kindle.config?.to) {
        pendingRef.current = null;
        await handleSendLocalKindle(pending.path, updatedState);
      }
    },
    [executeSearch, handleDownloadOnline, handleSendLocalKindle, handleSendLocalWeRead],
  );

  const handleDeleteLocal = async (book: LocalBook) => {
    try {
      await bridge.deleteLocalBook(book.path);
      setLocalBooks((prev) => prev.filter((x) => x.path !== book.path));
      setRightMode(null);
      notify("已删除");
    } catch (err) {
      notify(err instanceof Error ? err.message : String(err), true);
    }
  };

  const handleToggleColorScheme = async () => {
    const nextScheme: "paper" | "graphite" = colorScheme === "paper" ? "graphite" : "paper";
    setColorScheme(nextScheme);
    if (!bootstrap?.settings) return;
    try {
      const updated = await bridge.saveSettings({
        ...bootstrap.settings,
        theme: nextScheme === "graphite" ? "dark" : "light",
        color_scheme: nextScheme,
      });
      setBootstrap(updated);
    } catch {
      // keep visual toggle even if persistence fails
    }
  };

  // Global Keyboard Navigation (Esc to close modal/inspector, Arrows to browse shelf, Enter to open local book)
  const anyModalOpen =
    Boolean(scraperBook) ||
    settingsModalOpen ||
    kindleModalOpen ||
    wereadQROpen ||
    mirrorModalOpen ||
    authModalOpen;

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        if (scraperBook) {
          setScraperBook(null);
          return;
        }
        if (settingsModalOpen) {
          setSettingsModalOpen(false);
          return;
        }
        if (kindleModalOpen) {
          setKindleModalOpen(false);
          return;
        }
        if (wereadQROpen) {
          setWeReadQROpen(false);
          return;
        }
        if (mirrorModalOpen) {
          setMirrorModalOpen(false);
          return;
        }
        if (authModalOpen) {
          setAuthModalOpen(false);
          return;
        }
        if (rightMode) {
          setRightMode(null);
        }
        return;
      }

      if (anyModalOpen || !bootstrap?.auth.logged_in) return;

      const activeTag = (document.activeElement?.tagName || "").toUpperCase();
      if (activeTag === "INPUT" || activeTag === "TEXTAREA" || activeTag === "SELECT") {
        return;
      }

      if (e.key === "Enter" && activeTag !== "BUTTON" && rightMode?.kind === "local") {
        e.preventDefault();
        handleOpenBook(rightMode.book.path);
        return;
      }

      if (
        e.key !== "ArrowLeft" &&
        e.key !== "ArrowRight" &&
        e.key !== "ArrowUp" &&
        e.key !== "ArrowDown"
      ) {
        return;
      }

      const delta = e.key === "ArrowLeft" || e.key === "ArrowUp" ? -1 : 1;

      if (navMode === "library") {
        const list = libraryFormatFilter
          ? localBooks.filter((b) => b.format.toUpperCase() === libraryFormatFilter)
          : localBooks;
        if (list.length === 0) return;
        e.preventDefault();
        const curIdx =
          rightMode?.kind === "local"
            ? list.findIndex((b) => b.path === rightMode.book.path)
            : -1;
        const nextIdx =
          curIdx < 0 ? 0 : (curIdx + delta + list.length) % list.length;
        setRightMode({ kind: "local", book: list[nextIdx] });
        return;
      }

      let onlineList: ZLibBook[] = [];
      if (navMode === "search") onlineList = searchBooks;
      else if (navMode === "favorites") onlineList = favorites;
      else if (navMode === "transfers") {
        onlineList = historyItems
          .filter((x) => Boolean(x.id))
          .map(historyItemToZLibBook);
      } else {
        const recList = dedupeShelfBooks(recommended);
        if (discoverFilter === "recommended") {
          onlineList = recList;
        } else if (discoverFilter === "popular") {
          onlineList = dedupeShelfBooks(popular);
        } else {
          onlineList = [...recList, ...dedupeShelfBooks(popular, recList)];
        }
      }
      if (onlineList.length === 0) return;

      e.preventDefault();
      const curRef = rightMode?.kind === "online" ? bookRef(rightMode.book) : "";
      const curIdx = curRef
        ? onlineList.findIndex((b) => bookRef(b) === curRef)
        : -1;
      const nextIdx =
        curIdx < 0 ? 0 : (curIdx + delta + onlineList.length) % onlineList.length;
      setRightMode({ kind: "online", book: onlineList[nextIdx] });
    };

    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [
    anyModalOpen,
    authModalOpen,
    bootstrap?.auth.logged_in,
    discoverFilter,
    favorites,
    handleOpenBook,
    historyItems,
    kindleModalOpen,
    libraryFormatFilter,
    localBooks,
    mirrorModalOpen,
    navMode,
    popular,
    recommended,
    rightMode,
    scraperBook,
    searchBooks,
    settingsModalOpen,
    wereadQROpen,
  ]);

  // HTML5 Drag & Drop fallback for browser HTTP preview mode
  const handleHTMLDragOver = (e: React.DragEvent) => {
    if (isWailsEnv()) return;
    if (e.dataTransfer?.types?.includes("Files")) {
      e.preventDefault();
      setIsDraggingFiles(true);
    }
  };

  const handleHTMLDragLeave = (e: React.DragEvent) => {
    if (isWailsEnv()) return;
    if (e.currentTarget === e.target) {
      setIsDraggingFiles(false);
    }
  };

  const handleHTMLDrop = async (e: React.DragEvent) => {
    if (isWailsEnv()) return;
    e.preventDefault();
    setIsDraggingFiles(false);
    const files = e.dataTransfer?.files;
    if (!files || files.length === 0) return;
    try {
      const ev = await uploadDroppedFiles(files);
      setLocalBooks(ev.books || []);
      setNavMode("library");
      if (ev.books?.[0]) {
        setRightMode({ kind: "local", book: ev.books[0] });
      }
      notify(`已拖入 ${ev.count} 本书`);
    } catch (err) {
      notify(err instanceof Error ? err.message : String(err), true);
    }
  };

  const selectedOnlineRef = rightMode?.kind === "online" ? bookRef(rightMode.book) : undefined;
  const selectedLocalPath = rightMode?.kind === "local" ? rightMode.book.path : undefined;
  const runningTasks = tasks.filter((t) => t.status === "running" || t.status === "queued");
  const activeTask = runningTasks[0] || null;

  if (!bootstrap) {
    return (
      <div
        data-scheme={colorScheme}
        className="flex h-screen w-screen items-center justify-center bg-[var(--bg-sidebar)]"
      >
        <BookMarkEmblem spinning className="h-8 w-8 text-[var(--accent)]" />
      </div>
    );
  }

  if (!bootstrap.auth.logged_in) {
    return (
      <div data-scheme={colorScheme}>
        <LoginScreen
          bootstrap={bootstrap}
          mirrorHealth={mirrorHealth}
          probingMirror={probingMirror}
          colorScheme={colorScheme}
          onToggleColorScheme={handleToggleColorScheme}
          onOpenMirror={() => setMirrorModalOpen(true)}
          onLoggedIn={async (next) => {
            setBootstrap(next);
            if (next.mirror_health) setMirrorHealth(next.mirror_health);
            notify("已登录");
            await resumePendingAction(next);
          }}
        />

        <MirrorModal
          open={mirrorModalOpen}
          bootstrap={bootstrap}
          mirrorHealth={mirrorHealth}
          onClose={() => setMirrorModalOpen(false)}
          onBootstrapChange={setBootstrap}
          onMirrorHealthChange={setMirrorHealth}
          onNotify={notify}
        />

        <div className="pointer-events-none fixed right-6 bottom-6 z-50 flex flex-col gap-2">
          {toasts.map((t) => (
            <div
              key={t.id}
              className={`pointer-events-auto rounded-xl px-4 py-2.5 text-[15px] font-semibold shadow-lg ${
                t.isError
                  ? "bg-rose-600 text-white"
                  : "bg-[var(--cta-bg)] text-[var(--cta-fg)]"
              }`}
            >
              {t.msg}
            </div>
          ))}
        </div>
      </div>
    );
  }

  return (
    <div
      data-scheme={colorScheme}
      data-file-drop-target="true"
      onDragOver={handleHTMLDragOver}
      onDragLeave={handleHTMLDragLeave}
      onDrop={handleHTMLDrop}
      className="flex h-screen w-screen overflow-hidden bg-[var(--bg-canvas)] text-[var(--text-primary)]"
    >
      <input
        ref={fileInputRef}
        type="file"
        multiple
        accept=".epub,.pdf,.mobi,.azw,.azw3,.fb2,.docx,.txt"
        className="hidden"
        onChange={handleBrowserFilePick}
      />
      {/* Left Navigation Sidebar */}
      <LibrarySidebar
        navMode={navMode}
        onSelectNav={(nextNav) => {
          setNavMode(nextNav);
          setRightMode(null);
        }}
        localBooks={localBooks}
        favoritesCount={favorites.length}
        historyCount={historyItems.length}
        bootstrap={bootstrap}
        probingMirror={probingMirror}
        colorScheme={colorScheme}
        onToggleColorScheme={handleToggleColorScheme}
        runningTaskCount={runningTasks.length}
        hasAvailableUpdate={Boolean(updateStatus?.has_update && !updateStatus.ignored)}
        availableUpdateVersion={updateStatus?.latest_version}
        onOpenSettings={() => setSettingsModalOpen(true)}
        onOpenAuth={() => setAuthModalOpen(true)}
      />

      {/* Right Main Column: Top Toolbar + Workspace */}
      <div className="flex min-w-0 flex-1 flex-col overflow-hidden">
        <TopBar
          query={query}
          onQueryChange={setQuery}
          onSubmitSearch={(q) => executeSearch(q, 1)}
          onClearSearch={() => {
            setQuery("");
            if (navMode === "search") setNavMode("discover");
          }}
          recentSearches={recentSearches}
          onSelectRecentSearch={(q) => {
            setQuery(q);
            executeSearch(q, 1);
          }}
          onRemoveRecentSearch={(q) => {
            persistRecentSearches(recentSearches.filter((x) => x !== q));
          }}
          onClearRecentSearches={() => {
            persistRecentSearches([]);
          }}
          bootstrap={bootstrap}
          mirrorHealth={mirrorHealth}
          probingMirror={probingMirror}
          onOpenMirror={() => setMirrorModalOpen(true)}
          onOpenWeRead={() => setWeReadQROpen(true)}
          onOpenKindle={() => setKindleModalOpen(true)}
        />

        <div className="relative flex min-h-0 flex-1 overflow-hidden">
          <MainStage
            navMode={navMode}
            viewLayout={viewLayout}
            onViewLayoutChange={setViewLayout}
            discoverFilter={discoverFilter}
            onDiscoverFilterChange={setDiscoverFilter}
            libraryFormatFilter={libraryFormatFilter}
            onLibraryFormatChange={setLibraryFormatFilter}
            popular={popular}
            recommended={recommended}
            favorites={favorites}
            historyItems={historyItems}
            feedLoading={feedLoading}
            searchQuery={query}
            searchBooks={searchBooks}
            searchPage={searchPage}
            searchTotalPages={searchTotalPages}
            searching={searching}
            searchError={searchError}
            formatFilter={formatFilter}
            langFilter={langFilter}
            orderFilter={orderFilter}
            onFormatChange={(fmt) => {
              setFormatFilter(fmt);
              executeSearch(query, 1, fmt, langFilter, orderFilter);
            }}
            onLangChange={(lang) => {
              setLangFilter(lang);
              executeSearch(query, 1, formatFilter, lang, orderFilter);
            }}
            onOrderChange={(order) => {
              setOrderFilter(order);
              executeSearch(query, 1, formatFilter, langFilter, order);
            }}
            onSearchPage={(p) => executeSearch(query, p)}
            localBooks={localBooks}
            tasks={tasks}
            isDraggingFiles={isDraggingFiles}
            selectedOnlineRef={selectedOnlineRef}
            selectedLocalPath={selectedLocalPath}
            onSelectOnline={(book) => setRightMode({ kind: "online", book })}
            onSelectLocal={(book) => setRightMode({ kind: "local", book })}
            onQuickDownload={(book) => handleDownloadOnline(book, "")}
            onOpenBook={handleOpenBook}
            onImportLocal={handleImportLocal}
            onOpenScraper={setScraperBook}
            onDeleteHistory={async (item) => {
              const ref =
                item.id && item.hash && !item.id.includes(":")
                  ? `${item.id}:${item.hash}`
                  : item.id || "";
              if (!ref) return;
              await bridge.deleteHistoryItem(ref);
              setHistoryItems((prev) =>
                prev.filter((x) => x.id !== item.id || x.date !== item.date),
              );
            }}
            onClearFinishedTasks={async () => {
              const kept = await bridge.clearFinishedTasks();
              setTasks(kept);
            }}
          />

          <RightPanel
            mode={rightMode}
            localBooks={localBooks}
            tasks={tasks}
            onClose={() => setRightMode(null)}
            onSearchAuthor={(author) => {
              setQuery(author);
              executeSearch(author, 1);
            }}
            onDownloadOnline={(book, after) => handleDownloadOnline(book, after)}
            onSendLocalWeRead={(path) => handleSendLocalWeRead(path)}
            onSendLocalKindle={(path) => handleSendLocalKindle(path)}
            onOpenBook={handleOpenBook}
            onOpenScraper={setScraperBook}
            onDeleteLocal={handleDeleteLocal}
          />
        </div>
      </div>

      {/* Floating File Drop Indicator when dragging files outside Local Library view */}
      {isDraggingFiles && navMode !== "library" && (
        <div className="modal-enter pointer-events-none fixed bottom-6 left-1/2 z-50 flex -translate-x-1/2 items-center gap-2.5 rounded-2xl border border-[var(--accent)] bg-[var(--bg-surface)] px-5 py-3 shadow-2xl">
          <BookMarkEmblem spinning className="h-5 w-5 text-[var(--accent)]" />
          <span className="text-[15px] font-semibold text-[var(--text-primary)]">
            松手即可将电子书放入本地书库
          </span>
        </div>
      )}

      {/* Floating Transfer Capsule (only when transfers are active and not viewing Transfers page) */}
      {activeTask && navMode !== "transfers" && (
        <button
          type="button"
          onClick={() => {
            setRightMode(null);
            setNavMode("transfers");
          }}
          className="fixed right-6 bottom-5 z-40 flex w-72 flex-col gap-2 rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-4 py-3 text-left shadow-xl transition-transform hover:-translate-y-0.5"
        >
          <div className="flex items-center justify-between gap-2">
            <div className="flex min-w-0 items-center gap-2">
              <BookMarkEmblem spinning className="h-4 w-4 shrink-0 text-[var(--accent)]" />
              <span className="truncate text-sm font-semibold text-[var(--text-primary)]">
                {activeTask.title}
              </span>
            </div>
            <span className="shrink-0 text-sm font-bold text-[var(--accent)]">
              {activeTask.percent.toFixed(0)}%
            </span>
          </div>
          <div className="h-1.5 w-full overflow-hidden rounded-full bg-[var(--bg-subtle)]">
            <div
              className="h-full rounded-full bg-[var(--accent)] transition-all duration-200"
              style={{ width: `${Math.max(6, Math.min(100, activeTask.percent))}%` }}
            />
          </div>
        </button>
      )}

      {/* Modals */}
      <AuthModal
        open={authModalOpen}
        bootstrap={bootstrap}
        onClose={() => {
          setAuthModalOpen(false);
          if (!bootstrap?.auth.logged_in) pendingRef.current = null;
        }}
        onUpdated={async (next) => {
          setBootstrap(next);
          notify(next.auth.logged_in ? "已登录" : "已退出");
          if (next.auth.logged_in) {
            await resumePendingAction(next);
          }
        }}
      />

      <MirrorModal
        open={mirrorModalOpen}
        bootstrap={bootstrap}
        mirrorHealth={mirrorHealth}
        onClose={() => setMirrorModalOpen(false)}
        onBootstrapChange={setBootstrap}
        onMirrorHealthChange={setMirrorHealth}
        onNotify={notify}
      />

      <WeReadQRModal
        open={wereadQROpen}
        weread={bootstrap?.weread}
        onClose={() => {
          setWeReadQROpen(false);
        }}
        onConnected={async () => {
          const next = await refreshBootstrap();
          notify("微信读书状态已更新");
          await resumePendingAction(next);
        }}
      />

      <KindleSettingsModal
        open={kindleModalOpen}
        bootstrap={bootstrap}
        onClose={() => setKindleModalOpen(false)}
        onSaved={async () => {
          const next = await refreshBootstrap();
          await resumePendingAction(next);
        }}
        onNotify={notify}
      />

      <AppSettingsModal
        open={settingsModalOpen}
        bootstrap={bootstrap}
        updateStatus={updateStatus}
        onClose={() => setSettingsModalOpen(false)}
        onBootstrapChange={(next) => {
          setBootstrap(next);
          if (next.update_status) {
            setUpdateStatus(next.update_status);
          }
          if (
            next.settings?.color_scheme === "paper" ||
            next.settings?.color_scheme === "graphite"
          ) {
            setColorScheme(next.settings.color_scheme);
          }
          refreshLocalLibrary();
        }}
        onUpdateStatusChange={setUpdateStatus}
        onNotify={notify}
      />

      <MetadataScraperModal
        book={scraperBook}
        defaultNameLayout={bootstrap?.settings.name_layout || "title-author"}
        onClose={() => setScraperBook(null)}
        onApplied={(updated) => {
          refreshLocalLibrary();
          setRightMode({ kind: "local", book: updated });
          notify(`已更新《${updated.title}》`);
        }}
      />

      {/* Toast stack */}
      <div className="pointer-events-none fixed right-6 bottom-20 z-50 flex flex-col gap-2">
        {toasts.map((t) => (
          <div
            key={t.id}
            className={`pointer-events-auto rounded-xl px-4 py-2.5 text-[15px] font-semibold shadow-lg ${
              t.isError
                ? "bg-rose-600 text-white"
                : "bg-[var(--cta-bg)] text-[var(--cta-fg)]"
            }`}
          >
            {t.msg}
          </div>
        ))}
      </div>
    </div>
  );
}
