import { useEffect, useMemo, useState } from "react";
import type {
  ChartResponse,
  Platform,
  UnifiedResponse,
  WallBoard,
  WallResponse,
} from "../shared/types";
import {
  api,
  bookId,
  nativeBook,
  parseRoute,
  rankingFrom,
  rankingPath,
  routeURL,
  withRecords,
  type Navigate,
  type Route,
} from "./model";

function useJSON<T>(path: string, revision: number) {
  const [state, set] = useState<{ path: string; data?: T }>({ path: "" });
  useEffect(() => {
    if (!path) return;
    const controller = new AbortController();
    const { signal } = controller;
    async function load() {
      try {
        const response = await fetch(path, { redirect: "error", signal });
        if (!response.ok) throw new Error();
        const data: T = await response.json();
        if (!signal.aborted) set({ path, data });
      } catch {
        // A failed refresh should not displace a readable chart.
        if (!signal.aborted) set((prev) => (prev.path === path ? prev : { path }));
      }
    }
    void load();
    return () => controller.abort();
  }, [path, revision]);
  return {
    data: state.path === path ? state.data : undefined,
    previous: state.data,
    pending: !!path && state.path !== path,
  };
}

function useNavigation(
  search: string,
  setSearch: (value: string) => void,
  route: Route,
  ready: boolean,
) {
  const canonical = routeURL(route);
  useEffect(() => {
    const sync = () => setSearch(location.search);
    window.addEventListener("popstate", sync);
    return () => window.removeEventListener("popstate", sync);
  }, [setSearch]);
  useEffect(() => {
    if (ready && location.search === search && location.pathname + search !== canonical) {
      history.replaceState(null, "", canonical);
      setSearch(location.search);
    }
  }, [canonical, search, ready, setSearch]);
  const navigate: Navigate = (patch, replace = false) => {
    const next = { ...route, ...patch };
    const url = routeURL(next);
    if (location.pathname + location.search === url) return;
    if (replace) history.replaceState(null, "", url);
    else history.pushState(null, "", url);
    if (
      route.source !== next.source ||
      route.chart !== next.chart ||
      route.channel !== next.channel ||
      route.q !== next.q ||
      (route.source && (route.category !== next.category || route.region !== next.region))
    )
      window.scrollTo(0, 0);
    setSearch(location.search);
  };
  return navigate;
}

// A local switch replaces only its own panel. The default wall makes no per-source requests.
function useVariant(
  boards: WallBoard[],
  r: Route,
  source: string,
  variant: string,
  revision: number,
) {
  const original = boards.find((b) => b.platform.id === source);
  const path =
    original && variant && variant !== original.variant
      ? rankingPath(
          {
            ...r,
            source,
            category: source === "qidian" ? variant : "",
            region: source === "apple-books" ? r.store : "",
          },
          10,
        )
      : "";
  const result = useJSON<ChartResponse>(path, revision);
  if (!original || !path) return;
  if (!result.data) return { ...original, error: !result.pending, pending: result.pending };
  const { items, item_count, fetched_at } = result.data;
  return { ...original, items, item_count, fetched_at, variant, pending: false, error: false };
}

export function useCharts() {
  const [search, setSearch] = useState(location.search);
  const [revision, refresh] = useState(0);
  useEffect(() => {
    const tick = setInterval(() => {
      if (!document.hidden) refresh((i) => i + 1);
    }, 60000);
    return () => clearInterval(tick);
  }, []);

  const requested = parseRoute(search);
  const { source } = requested;
  const wall = useJSON<WallResponse>(source ? "" : rankingPath(requested), revision);
  // Only a direct platform link may need a catalog. A panel already carries its platform.
  const fromWall = wall.previous?.boards.find((b) => b.platform.id === source)?.platform;
  const needCatalog = source && source !== "unified" && !fromWall;
  const catalog = useJSON<{ platforms: Platform[] }>(
    needCatalog ? api + "/platforms" : "",
    revision,
  );
  const selected = fromWall ?? catalog.data?.platforms.find((p) => p.id === source);
  const route = selected ? parseRoute(search, selected) : requested;
  const navigate = useNavigation(search, setSearch, route, !catalog.pending);

  const full = useJSON<ChartResponse | UnifiedResponse>(
    selected || source === "unified" ? rankingPath(route) : "",
    revision,
  );
  const ranking = useMemo(() => rankingFrom(full.data), [full.data]);
  const base = wall.data?.boards ?? [];
  const sales = useVariant(base, route, "qidian", route.sales ? "hotsales" : "", revision);
  const store = useVariant(base, route, "apple-books", route.store, revision);
  const boards = base.map((board) =>
    board.platform.id === "qidian" && sales
      ? sales
      : board.platform.id === "apple-books" && store
        ? store
        : board,
  );
  const pending = wall.pending || full.pending || catalog.pending;
  const failed = !pending && !(source ? full.data : wall.data);
  const find = (b: { key: string }) => bookId(b) === route.book;
  const fused = route.book && wall.data?.unified.find(find);
  const book = !route.book
    ? undefined
    : fused ||
      (source
        ? ranking.books.find(find)
        : boards.flatMap((board) => board.items.map(nativeBook)).find(find));
  const enriched =
    book && !fused && source !== "unified" ? withRecords(book, wall.data?.unified ?? []) : book;
  const records = useJSON<UnifiedResponse>(
    book && !fused && source !== "unified" && enriched === book
      ? rankingPath(
          {
            ...route,
            source: "unified",
            channel: "",
            category: "",
            region: book.primary.source_id === "apple-books" ? book.primary.region : "",
          },
          100,
        )
      : "",
    revision,
  );
  return {
    route,
    navigate,
    selected,
    ranking,
    boards,
    wall: wall.data,
    pending,
    failed,
    book: book && records.data ? withRecords(book, records.data.items) : enriched,
    switching: sales?.pending || store?.pending,
    switchFailed: sales?.error || store?.error,
  };
}
