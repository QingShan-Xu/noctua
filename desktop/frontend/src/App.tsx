import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  useQueries,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import {
  bookRef,
  bridge,
  coverProxyUrl,
  isWailsEnv,
  localCoverUrl,
  onEvent,
  uploadDroppedFiles,
} from "./lib/bridge";
import {
  CoverFlightOverlay,
  type CoverFlightState,
  measureCoverRect,
} from "./components/CoverFlightOverlay";
import {
  accountCacheKey,
  clearUserScopedQueryCache,
  libraryRootsCacheKey,
  queryKeys,
  type SearchQueryKeyParams,
} from "./lib/queryClient";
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
  UserProfile,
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

const EMPTY_ZLIB_BOOKS: ZLibBook[] = [];
const EMPTY_HISTORY_ITEMS: HistoryItem[] = [];
const EMPTY_LOCAL_BOOKS: LocalBook[] = [];
const EMPTY_SEARCH_PARAMS: SearchQueryKeyParams = {
  query: "",
  page: 1,
  fmt: "",
  lang: "",
  order: "popular",
};

function prefersReducedMotion(): boolean {
  return (
    typeof window !== "undefined" &&
    window.matchMedia("(prefers-reduced-motion: reduce)").matches
  );
}

function coverMetaForMode(mode: RightPanelMode): {
  coverKey: string;
  coverSrc?: string;
  title: string;
  authors?: string[];
} {
  if (!mode) return { coverKey: "", title: "" };
  if (mode.kind === "online") {
    const ref = bookRef(mode.book);
    return {
      coverKey: ref ? `online:${ref}` : "",
      coverSrc: coverProxyUrl(mode.book.cover, "zlib"),
      title: mode.book.name,
      authors: mode.book.authors,
    };
  }
  return {
    coverKey: `local:${mode.book.path}`,
    coverSrc: mode.book.has_cover
      ? localCoverUrl(mode.book.path, mode.book.mod_time)
      : undefined,
    title: mode.book.title,
    authors: mode.book.authors,
  };
}

export default function App() {
  const queryClient = useQueryClient();
  const initialCachedBootstrap =
    queryClient.getQueryData<BootstrapState>(queryKeys.bootstrap) ?? null;

  const [mirrorHealth, setMirrorHealth] = useState<MirrorHealthStatus | null>(
    () => initialCachedBootstrap?.mirror_health ?? null,
  );
  const [updateStatus, setUpdateStatus] = useState<UpdateStatus | null>(
    () => initialCachedBootstrap?.update_status ?? null,
  );
  const [probingMirror, setProbingMirror] = useState(false);

  const [navMode, setNavMode] = useState<NavMode>("discover");
  const [viewLayout, setViewLayout] = useState<"grid" | "list">("grid");
  const [discoverFilter, setDiscoverFilter] = useState<DiscoverFilter>("all");
  const [libraryFormatFilter, setLibraryFormatFilter] = useState("");
  const [colorScheme, setColorScheme] = useState<"paper" | "graphite">(() =>
    initialCachedBootstrap?.settings?.color_scheme === "graphite" ? "graphite" : "paper",
  );
  const [recentSearches, setRecentSearches] = useState<string[]>(
    () => initialCachedBootstrap?.settings?.recent_searches ?? [],
  );
  const [isDraggingFiles, setIsDraggingFiles] = useState(false);

  const [query, setQuery] = useState("");
  const [formatFilter, setFormatFilter] = useState("");
  const [langFilter, setLangFilter] = useState("");
  const [orderFilter, setOrderFilter] = useState("popular");
  const [activeSearch, setActiveSearch] = useState<SearchQueryKeyParams | null>(null);

  const [tasks, setTasks] = useState<TransferTask[]>(
    () => initialCachedBootstrap?.tasks ?? [],
  );
  const [rightMode, setRightMode] = useState<RightPanelMode>(null);
  const [coverFlight, setCoverFlight] = useState<CoverFlightState | null>(null);
  const lastDrawerTriggerRef = useRef<HTMLElement | null>(null);
  const flightSeqRef = useRef(0);
  const flightElRef = useRef<HTMLDivElement | null>(null);

  const handleCoverFlightComplete = useCallback((flightId: number) => {
    setCoverFlight((cur) => (cur?.id === flightId ? null : cur));
  }, []);

  const openRightDrawer = useCallback(
    (next: Exclude<RightPanelMode, null>, source: "pointer" | "keyboard" = "pointer") => {
      if (!rightMode && typeof document !== "undefined") {
        lastDrawerTriggerRef.current =
          document.activeElement instanceof HTMLElement ? document.activeElement : null;
      }
      const meta = coverMetaForMode(next);
      if (!prefersReducedMotion() && meta.coverKey) {
        let fromRect = null;
        if (coverFlight?.coverKey === meta.coverKey && flightElRef.current) {
          const r = flightElRef.current.getBoundingClientRect();
          if (r.width > 0 && r.height > 0) {
            fromRect = { left: r.left, top: r.top, width: r.width, height: r.height };
          }
        } else {
          fromRect = measureCoverRect("data-shelf-cover", meta.coverKey);
        }
        if (fromRect) {
          setCoverFlight({
            id: ++flightSeqRef.current,
            direction: "open",
            coverKey: meta.coverKey,
            coverSrc: meta.coverSrc,
            title: meta.title,
            authors: meta.authors,
            fromRect,
            duration: source === "keyboard" ? 0.2 : 0.28,
          });
        } else {
          setCoverFlight(null);
        }
      } else {
        setCoverFlight(null);
      }
      setRightMode(next);
    },
    [coverFlight?.coverKey, rightMode],
  );

  const closeRightDrawer = useCallback(
    (source: "pointer" | "keyboard" = "pointer") => {
      if (rightMode && !prefersReducedMotion()) {
        const meta = coverMetaForMode(rightMode);
        if (meta.coverKey) {
          let fromRect = null;
          if (coverFlight?.coverKey === meta.coverKey && flightElRef.current) {
            const r = flightElRef.current.getBoundingClientRect();
            if (r.width > 0 && r.height > 0) {
              fromRect = { left: r.left, top: r.top, width: r.width, height: r.height };
            }
          } else {
            fromRect = measureCoverRect("data-drawer-cover", meta.coverKey);
          }
          const toRect = measureCoverRect("data-shelf-cover", meta.coverKey);
          if (fromRect && toRect) {
            setCoverFlight({
              id: ++flightSeqRef.current,
              direction: "close",
              coverKey: meta.coverKey,
              coverSrc: meta.coverSrc,
              title: meta.title,
              authors: meta.authors,
              fromRect,
              toRect,
              duration: source === "keyboard" ? 0.2 : 0.26,
            });
          } else {
            setCoverFlight(null);
          }
        } else {
          setCoverFlight(null);
        }
      } else {
        setCoverFlight(null);
      }
      setRightMode(null);
      const trigger = lastDrawerTriggerRef.current;
      lastDrawerTriggerRef.current = null;
      if (trigger && trigger.isConnected) {
        requestAnimationFrame(() => {
          trigger.focus({ preventScroll: true });
        });
      }
    },
    [coverFlight?.coverKey, rightMode],
  );

  const [authModalOpen, setAuthModalOpen] = useState(false);
  const [mirrorModalOpen, setMirrorModalOpen] = useState(false);
  const [wereadQROpen, setWeReadQROpen] = useState(false);
  const [kindleModalOpen, setKindleModalOpen] = useState(false);
  const [settingsModalOpen, setSettingsModalOpen] = useState(false);
  const [scraperBook, setScraperBook] = useState<LocalBook | null>(null);
  const [toasts, setToasts] = useState<Toast[]>([]);
  const pendingRef = useRef<PendingAction>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);
  const didInitialProbeRef = useRef(false);
  const mountTimestampRef = useRef(Date.now());

  const notify = useCallback((msg: string, isError = false) => {
    const id = Date.now() + Math.random();
    setToasts((prev) => [...prev.slice(-2), { id, msg, isError }]);
    setTimeout(() => {
      setToasts((prev) => prev.filter((t) => t.id !== id));
    }, 3200);
  }, []);

  const applyBootstrapSideState = useCallback((state: BootstrapState) => {
    if (state.mirror_health) {
      setMirrorHealth(state.mirror_health);
    }
    if (state.update_status) {
      setUpdateStatus(state.update_status);
    }
    if (
      state.settings?.color_scheme === "graphite" ||
      state.settings?.color_scheme === "paper"
    ) {
      setColorScheme(state.settings.color_scheme);
    }
    if (state.settings?.recent_searches) {
      setRecentSearches(state.settings.recent_searches);
    }
    if (state.tasks) {
      setTasks(state.tasks);
    }
  }, []);

  const setBootstrap = useCallback(
    (
      updater:
        | BootstrapState
        | ((prev: BootstrapState | null) => BootstrapState | null),
    ) => {
      queryClient.setQueryData<BootstrapState | undefined>(
        queryKeys.bootstrap,
        (prev) => {
          const next =
            typeof updater === "function" ? updater(prev ?? null) : updater;
          return next ?? undefined;
        },
      );
    },
    [queryClient],
  );

  // 1. Bootstrap State Query (hydrated at 0ms from persisted cache, silently verified on mount)
  const bootstrapQuery = useQuery({
    queryKey: queryKeys.bootstrap,
    queryFn: () => bridge.getBootstrapState(),
    staleTime: 0,
    refetchOnMount: "always",
  });

  const rawBootstrap = bootstrapQuery.data ?? null;
  const acctKey = accountCacheKey(rawBootstrap);
  const rootsKey = libraryRootsCacheKey(rawBootstrap);

  // Sync side state when fresh GetBootstrapState arrives from Go backend
  useEffect(() => {
    const state = bootstrapQuery.data;
    if (!state || bootstrapQuery.dataUpdatedAt < mountTimestampRef.current) {
      return;
    }
    applyBootstrapSideState(state);

    if (!state.auth.logged_in) {
      void clearUserScopedQueryCache(queryClient);
      if (!didInitialProbeRef.current) {
        didInitialProbeRef.current = true;
        setProbingMirror(true);
        bridge
          .autoSelectMirror()
          .then((updated) => {
            setBootstrap(updated);
            applyBootstrapSideState(updated);
          })
          .catch(() => {})
          .finally(() => setProbingMirror(false));
      }
    }
  }, [
    applyBootstrapSideState,
    bootstrapQuery.data,
    bootstrapQuery.dataUpdatedAt,
    queryClient,
    setBootstrap,
  ]);

  // 2. Background Profile / Quota Query (non-blocking 5m staleTime)
  const profileQuery = useQuery({
    queryKey: queryKeys.profile(acctKey),
    queryFn: () => bridge.refreshProfile(),
    enabled: Boolean(rawBootstrap?.auth.logged_in),
    staleTime: 5 * 60 * 1000,
  });

  const bootstrap = useMemo<BootstrapState | null>(() => {
    if (!rawBootstrap) return null;
    const latestProfile: UserProfile | undefined =
      profileQuery.data ?? rawBootstrap.auth.profile;
    if (latestProfile === rawBootstrap.auth.profile) {
      return rawBootstrap;
    }
    return {
      ...rawBootstrap,
      auth: {
        ...rawBootstrap.auth,
        profile: latestProfile,
      },
    };
  }, [profileQuery.data, rawBootstrap]);

  const refreshBootstrap = useCallback(async () => {
    try {
      const state = await queryClient.fetchQuery({
        queryKey: queryKeys.bootstrap,
        queryFn: () => bridge.getBootstrapState(),
        staleTime: 0,
      });
      applyBootstrapSideState(state);
      return state;
    } catch (err) {
      notify(err instanceof Error ? err.message : String(err), true);
      return null;
    }
  }, [applyBootstrapSideState, notify, queryClient]);

  // 3. Local Library Query (0ms cached shelf + silent background disk scan)
  const localLibraryQuery = useQuery({
    queryKey: queryKeys.localLibrary(rootsKey),
    queryFn: () => bridge.scanLocalLibrary(),
    staleTime: 60 * 1000,
    refetchOnMount: "always",
  });
  const localBooks = localLibraryQuery.data ?? EMPTY_LOCAL_BOOKS;

  const setLocalBooksCache = useCallback(
    (updater: LocalBook[] | ((prev: LocalBook[]) => LocalBook[])) => {
      queryClient.setQueryData<LocalBook[]>(
        queryKeys.localLibrary(rootsKey),
        (prev) => {
          const base = prev ?? EMPTY_LOCAL_BOOKS;
          return typeof updater === "function" ? updater(base) : updater;
        },
      );
    },
    [queryClient, rootsKey],
  );

  const refreshLocalLibrary = useCallback(async () => {
    try {
      await queryClient.invalidateQueries({
        queryKey: queryKeys.localLibrary(rootsKey),
      });
    } catch {
      // keep cached local list
    }
  }, [queryClient, rootsKey]);

  // 4. Curated Shelves & Cloud Feeds (keyed by account, NOT mirror domain -> zero wipe on mirror switch!)
  const [popQuery, recQuery, favQuery, histQuery] = useQueries({
    queries: [
      {
        queryKey: queryKeys.feed(acctKey, "popular"),
        queryFn: () => bridge.getFeed<SearchResult>("popular", 1),
        enabled: Boolean(bootstrap?.auth.logged_in),
        staleTime: 30 * 60 * 1000, // 30 minutes
      },
      {
        queryKey: queryKeys.feed(acctKey, "recommended"),
        queryFn: () => bridge.getFeed<SearchResult>("recommended", 1),
        enabled: Boolean(bootstrap?.auth.logged_in),
        staleTime: 30 * 60 * 1000, // 30 minutes
      },
      {
        queryKey: queryKeys.feed(acctKey, "favorites"),
        queryFn: () => bridge.getFeed<SearchResult>("favorites", 1),
        enabled: Boolean(bootstrap?.auth.logged_in),
        staleTime: 5 * 60 * 1000, // 5 minutes
      },
      {
        queryKey: queryKeys.feed(acctKey, "history"),
        queryFn: () => bridge.getFeed<HistoryResult>("history", 1),
        enabled: Boolean(bootstrap?.auth.logged_in),
        staleTime: 5 * 60 * 1000, // 5 minutes
      },
    ],
  });

  const popular = bootstrap?.auth.logged_in
    ? popQuery.data?.books ?? EMPTY_ZLIB_BOOKS
    : EMPTY_ZLIB_BOOKS;
  const recommended = bootstrap?.auth.logged_in
    ? recQuery.data?.books ?? EMPTY_ZLIB_BOOKS
    : EMPTY_ZLIB_BOOKS;
  const favorites = bootstrap?.auth.logged_in
    ? favQuery.data?.books ?? EMPTY_ZLIB_BOOKS
    : EMPTY_ZLIB_BOOKS;
  const historyItems = bootstrap?.auth.logged_in
    ? histQuery.data?.items ?? EMPTY_HISTORY_ITEMS
    : EMPTY_HISTORY_ITEMS;

  const discoverFetching = popQuery.isFetching || recQuery.isFetching;
  const favoritesFetching = favQuery.isFetching;
  const historyFetching = histQuery.isFetching;

  // When active mirror changes, automatically retry any previously failed queries without wiping cached shelves
  useEffect(() => {
    if (!bootstrap?.auth.logged_in || !bootstrap?.auth.domain) return;
    void queryClient.invalidateQueries({
      predicate: (q) => q.state.status === "error",
    });
  }, [bootstrap?.auth.domain, bootstrap?.auth.logged_in, queryClient]);

  // 5. Search Books Query (cached 10m + smooth same-query pagination)
  const searchQueryObj = useQuery({
    queryKey: queryKeys.search(activeSearch ?? EMPTY_SEARCH_PARAMS),
    queryFn: () =>
      bridge.searchBooks({
        query: activeSearch!.query,
        page: activeSearch!.page,
        count: 25,
        exact: false,
        from_year: 0,
        to_year: 0,
        languages: activeSearch!.lang ? [activeSearch!.lang] : [],
        extensions: activeSearch!.fmt ? [activeSearch!.fmt] : [],
        order: activeSearch!.order,
      }),
    enabled: Boolean(activeSearch?.query && bootstrap?.auth.logged_in),
    staleTime: 10 * 60 * 1000,
    placeholderData: (previousData, previousQuery) => {
      const prevParams = previousQuery?.queryKey?.[1] as
        | SearchQueryKeyParams
        | undefined;
      if (prevParams && activeSearch && prevParams.query === activeSearch.query) {
        return previousData;
      }
      return undefined;
    },
  });

  const searchBooks = activeSearch
    ? searchQueryObj.data?.books ?? EMPTY_ZLIB_BOOKS
    : EMPTY_ZLIB_BOOKS;
  const searchPage = activeSearch
    ? searchQueryObj.data?.page || activeSearch.page
    : 1;
  const searchTotalPages = activeSearch
    ? Math.max(1, searchQueryObj.data?.total_pages || 1)
    : 1;
  const searchingInitial = Boolean(
    activeSearch && searchQueryObj.isFetching && searchBooks.length === 0,
  );
  const searchFetching = Boolean(activeSearch && searchQueryObj.isFetching);
  const searchError =
    activeSearch && searchQueryObj.error
      ? searchQueryObj.error instanceof Error
        ? searchQueryObj.error.message
        : String(searchQueryObj.error)
      : "";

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
      void queryClient.invalidateQueries({ queryKey: queryKeys.profile(acctKey) });
      void queryClient.invalidateQueries({
        queryKey: queryKeys.feed(acctKey, "history"),
      });
    });
    const unsubLib = onEvent("library:refresh", () => {
      void refreshLocalLibrary();
    });
    const unsubDrag = onEvent<boolean>("filedrop:dragging", (dragging) => {
      setIsDraggingFiles(Boolean(dragging));
    });
    const unsubDropped = onEvent<DroppedBooksEvent>("filedrop:imported", (ev) => {
      setIsDraggingFiles(false);
      const nextBooks = ev.books || [];
      setLocalBooksCache(nextBooks);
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
  }, [acctKey, notify, queryClient, refreshLocalLibrary, setLocalBooksCache]);

  const lastWindowFocusRef = useRef(0);
  const windowFocusCtxRef = useRef({
    navMode,
    loggedIn: Boolean(bootstrap?.auth.logged_in),
    localFetching: localLibraryQuery.isFetching,
    localUpdatedAt: localLibraryQuery.dataUpdatedAt || 0,
    refetchLocal: localLibraryQuery.refetch,
  });
  windowFocusCtxRef.current = {
    navMode,
    loggedIn: Boolean(bootstrap?.auth.logged_in),
    localFetching: localLibraryQuery.isFetching,
    localUpdatedAt: localLibraryQuery.dataUpdatedAt || 0,
    refetchLocal: localLibraryQuery.refetch,
  };

  useEffect(() => {
    const handleFocusRecovery = () => {
      if (document.visibilityState === "hidden") return;
      const now = Date.now();
      if (now - lastWindowFocusRef.current < 3000) return;
      lastWindowFocusRef.current = now;

      const cur = windowFocusCtxRef.current;
      if (
        cur.navMode === "library" &&
        !cur.localFetching &&
        now - cur.localUpdatedAt >= 15_000
      ) {
        void cur.refetchLocal();
      }

      bridge
        .onWindowFocus()
        .then((res) => {
          if (res?.proxy_changed && windowFocusCtxRef.current.loggedIn) {
            void queryClient.invalidateQueries({
              predicate: (q) => q.state.status === "error",
            });
          }
        })
        .catch(() => {
          // ignore transient RPC errors on focus
        });
    };

    window.addEventListener("focus", handleFocusRecovery);
    document.addEventListener("visibilitychange", handleFocusRecovery);
    return () => {
      window.removeEventListener("focus", handleFocusRecovery);
      document.removeEventListener("visibilitychange", handleFocusRecovery);
    };
  }, [queryClient]);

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
    [bootstrap, setBootstrap],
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
        const nextRecent = [
          trimmed,
          ...recentSearches.filter((x) => x !== trimmed),
        ].slice(0, 8);
        void persistRecentSearches(nextRecent, activeBootstrap);
      }
      setNavMode("search");
      setActiveSearch({
        query: trimmed,
        page: targetPage,
        fmt,
        lang,
        order,
      });
    },
    [
      bootstrap,
      formatFilter,
      langFilter,
      orderFilter,
      persistRecentSearches,
      recentSearches,
    ],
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
        setLocalBooksCache(next);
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
      setLocalBooksCache(ev.books || []);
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
    async (
      book: ZLibBook,
      afterAction: "" | "weread" | "kindle",
      stateOverride?: BootstrapState,
    ) => {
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
      setLocalBooksCache((prev) => prev.filter((x) => x.path !== book.path));
      setRightMode(null);
      notify("已删除");
    } catch (err) {
      notify(err instanceof Error ? err.message : String(err), true);
    }
  };

  const handleToggleColorScheme = async () => {
    const nextScheme: "paper" | "graphite" =
      colorScheme === "paper" ? "graphite" : "paper";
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

  const handleRefreshDiscover = useCallback(() => {
    void Promise.all([popQuery.refetch(), recQuery.refetch()]);
  }, [popQuery, recQuery]);

  const handleRefreshFavorites = useCallback(() => {
    void favQuery.refetch();
  }, [favQuery]);

  const handleRefreshHistory = useCallback(() => {
    void histQuery.refetch();
  }, [histQuery]);

  const handleRefreshSearch = useCallback(() => {
    if (activeSearch) {
      void searchQueryObj.refetch();
    }
  }, [activeSearch, searchQueryObj]);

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
          closeRightDrawer("keyboard");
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
        void handleOpenBook(rightMode.book.path);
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
        openRightDrawer({ kind: "local", book: list[nextIdx] }, "keyboard");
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
      openRightDrawer({ kind: "online", book: onlineList[nextIdx] }, "keyboard");
    };

    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [
    anyModalOpen,
    authModalOpen,
    bootstrap?.auth.logged_in,
    closeRightDrawer,
    discoverFilter,
    favorites,
    handleOpenBook,
    historyItems,
    kindleModalOpen,
    libraryFormatFilter,
    localBooks,
    mirrorModalOpen,
    navMode,
    openRightDrawer,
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
      setLocalBooksCache(ev.books || []);
      setNavMode("library");
      if (ev.books?.[0]) {
        setRightMode({ kind: "local", book: ev.books[0] });
      }
      notify(`已拖入 ${ev.count} 本书`);
    } catch (err) {
      notify(err instanceof Error ? err.message : String(err), true);
    }
  };

  const selectedOnlineRef =
    rightMode?.kind === "online" ? bookRef(rightMode.book) : undefined;
  const selectedLocalPath =
    rightMode?.kind === "local" ? rightMode.book.path : undefined;
  const runningTasks = tasks.filter(
    (t) => t.status === "running" || t.status === "queued",
  );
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
            applyBootstrapSideState(next);
            notify("已登录");
            await resumePendingAction(next);
          }}
        />

        <MirrorModal
          open={mirrorModalOpen}
          bootstrap={bootstrap}
          mirrorHealth={mirrorHealth}
          onClose={() => setMirrorModalOpen(false)}
          onBootstrapChange={(next) => {
            setBootstrap(next);
            applyBootstrapSideState(next);
          }}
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
          setCoverFlight(null);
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
          onSubmitSearch={(q) => void executeSearch(q, 1)}
          onClearSearch={() => {
            setQuery("");
            if (navMode === "search") setNavMode("discover");
          }}
          recentSearches={recentSearches}
          onSelectRecentSearch={(q) => {
            setQuery(q);
            void executeSearch(q, 1);
          }}
          onRemoveRecentSearch={(q) => {
            void persistRecentSearches(recentSearches.filter((x) => x !== q));
          }}
          onClearRecentSearches={() => {
            void persistRecentSearches([]);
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
            feedLoading={discoverFetching}
            favoritesLoading={favoritesFetching}
            historyLoading={historyFetching}
            libraryRefreshing={localLibraryQuery.isFetching}
            searchQuery={activeSearch?.query || query}
            searchBooks={searchBooks}
            searchPage={searchPage}
            searchTotalPages={searchTotalPages}
            searching={searchingInitial}
            searchFetching={searchFetching}
            searchError={searchError}
            formatFilter={formatFilter}
            langFilter={langFilter}
            orderFilter={orderFilter}
            onFormatChange={(fmt) => {
              setFormatFilter(fmt);
              void executeSearch(activeSearch?.query || query, 1, fmt, langFilter, orderFilter);
            }}
            onLangChange={(lang) => {
              setLangFilter(lang);
              void executeSearch(activeSearch?.query || query, 1, formatFilter, lang, orderFilter);
            }}
            onOrderChange={(order) => {
              setOrderFilter(order);
              void executeSearch(activeSearch?.query || query, 1, formatFilter, langFilter, order);
            }}
            onSearchPage={(p) => void executeSearch(activeSearch?.query || query, p)}
            onRefreshDiscover={handleRefreshDiscover}
            onRefreshFavorites={handleRefreshFavorites}
            onRefreshHistory={handleRefreshHistory}
            onRefreshLibrary={() => void refreshLocalLibrary()}
            onRefreshSearch={handleRefreshSearch}
            localBooks={localBooks}
            tasks={tasks}
            isDraggingFiles={isDraggingFiles}
            selectedOnlineRef={selectedOnlineRef}
            selectedLocalPath={selectedLocalPath}
            flyingCoverKey={coverFlight?.coverKey}
            onSelectOnline={(book) => openRightDrawer({ kind: "online", book }, "pointer")}
            onSelectLocal={(book) => openRightDrawer({ kind: "local", book }, "pointer")}
            onQuickDownload={(book) => void handleDownloadOnline(book, "")}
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
              queryClient.setQueryData<HistoryResult>(
                queryKeys.feed(acctKey, "history"),
                (prev) =>
                  prev
                    ? {
                        ...prev,
                        items: (prev.items || []).filter(
                          (x) => x.id !== item.id || x.date !== item.date,
                        ),
                      }
                    : prev,
              );
            }}
            onClearFinishedTasks={async () => {
              const kept = await bridge.clearFinishedTasks();
              setTasks(kept);
            }}
          />

          <RightPanel
            mode={rightMode}
            hiddenCoverKey={coverFlight?.coverKey}
            localBooks={localBooks}
            tasks={tasks}
            onClose={() => closeRightDrawer("pointer")}
            onSearchAuthor={(author) => {
              setQuery(author);
              void executeSearch(author, 1);
            }}
            onDownloadOnline={(book, after) => void handleDownloadOnline(book, after)}
            onSendLocalWeRead={(path) => void handleSendLocalWeRead(path)}
            onSendLocalKindle={(path) => void handleSendLocalKindle(path)}
            onOpenBook={handleOpenBook}
            onOpenScraper={setScraperBook}
            onDeleteLocal={handleDeleteLocal}
          />
        </div>
      </div>

      <CoverFlightOverlay
        flight={coverFlight}
        flightElRef={flightElRef}
        onComplete={handleCoverFlightComplete}
      />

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
            setCoverFlight(null);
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
          if (!next.auth.logged_in) {
            await clearUserScopedQueryCache(queryClient);
            setActiveSearch(null);
          }
          setBootstrap(next);
          applyBootstrapSideState(next);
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
        onBootstrapChange={(next) => {
          setBootstrap(next);
          applyBootstrapSideState(next);
        }}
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
          applyBootstrapSideState(next);
          void queryClient.invalidateQueries({
            queryKey: ["localLibrary"],
          });
        }}
        onUpdateStatusChange={setUpdateStatus}
        onNotify={notify}
      />

      <MetadataScraperModal
        book={scraperBook}
        defaultNameLayout={bootstrap?.settings.name_layout || "title-author"}
        onClose={() => setScraperBook(null)}
        onApplied={(updated) => {
          setLocalBooksCache((prev) => {
            const oldPath = scraperBook?.path;
            const filtered = prev.filter(
              (x) => x.path !== updated.path && (!oldPath || x.path !== oldPath),
            );
            return [updated, ...filtered];
          });
          void refreshLocalLibrary();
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
