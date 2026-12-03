import {
  hydrate,
  QueryClient,
  type Query,
} from "@tanstack/react-query";
import type {
  PersistedClient,
  Persister,
} from "@tanstack/react-query-persist-client";
import { bridge } from "./bridge";
import type { BootstrapState, MirrorCheckResult } from "../types";

const STORAGE_KEY = "noctua.tanstack.cache.v1";
export const NOCTUA_CACHE_BUSTER = "noctua-rq-v1";
export const NOCTUA_PERSIST_MAX_AGE = 7 * 24 * 60 * 60 * 1000; // 7 days

const PERSISTED_ROOT_KEYS = new Set([
  "bootstrap",
  "profile",
  "feed",
  "localLibrary",
  "bookDetail",
  "search",
  "mirrorProbe",
]);

const MAX_PERSISTED_BOOK_DETAILS = 60;
const MAX_PERSISTED_SEARCHES = 20;

export interface CachedMirrorProbeState {
  results: MirrorCheckResult[];
  probeMap: Record<string, MirrorCheckResult>;
  updatedAt: number;
}

export interface SearchQueryKeyParams {
  query: string;
  page: number;
  fmt: string;
  lang: string;
  order: string;
}

export interface MetaLookupKeyParams {
  path: string;
  modTime: number;
  title: string;
  author: string;
  isbn: string;
  sourcesKey: string;
}

export const queryKeys = {
  bootstrap: ["bootstrap"] as const,
  profile: (accountKey: string) => ["profile", accountKey] as const,
  feed: (
    accountKey: string,
    kind: "popular" | "recommended" | "favorites" | "history",
  ) => ["feed", accountKey, kind] as const,
  localLibrary: (rootsKey: string) => ["localLibrary", rootsKey] as const,
  bookDetail: (ref: string) => ["bookDetail", ref] as const,
  search: (params: SearchQueryKeyParams) => ["search", params] as const,
  metaLookup: (params: MetaLookupKeyParams) => ["metaLookup", params] as const,
  mirrorProbe: ["mirrorProbe"] as const,
};

export function accountCacheKey(bootstrap: BootstrapState | null | undefined): string {
  if (!bootstrap?.auth.logged_in) return "guest";
  const email = bootstrap.auth.email?.trim().toLowerCase();
  if (email) return email;
  const uid = bootstrap.auth.profile?.id;
  if (uid) return `uid:${uid}`;
  return "logged-in";
}

export function libraryRootsCacheKey(bootstrap: BootstrapState | null | undefined): string {
  if (!bootstrap?.settings) return "default";
  const dl = bootstrap.settings.download_dir || "";
  const extra = (bootstrap.settings.library_dirs || []).join("|");
  return `${dl}::${extra}`;
}

export function shouldDehydrateNoctuaQuery(query: Query): boolean {
  if (query.state.status !== "success" || query.state.data === undefined) {
    return false;
  }
  const root = String(query.queryKey[0] ?? "");
  return PERSISTED_ROOT_KEYS.has(root);
}

function sanitizeRestoredBootstrap(client: PersistedClient): PersistedClient {
  if (!client?.clientState?.queries) return client;
  for (const q of client.clientState.queries) {
    if (Array.isArray(q.queryKey) && q.queryKey[0] === "bootstrap" && q.state?.data) {
      const data = q.state.data as BootstrapState;
      if (Array.isArray(data.tasks) && data.tasks.length > 0) {
        q.state = {
          ...q.state,
          data: {
            ...data,
            tasks: data.tasks.filter(
              (t) => t.status !== "running" && t.status !== "queued",
            ),
          },
        };
      }
    }
  }
  return client;
}

function trimPersistedClient(client: PersistedClient): PersistedClient {
  if (!client?.clientState?.queries) return client;
  const details = client.clientState.queries
    .filter((q) => Array.isArray(q.queryKey) && q.queryKey[0] === "bookDetail")
    .sort((a, b) => (b.state.dataUpdatedAt || 0) - (a.state.dataUpdatedAt || 0));
  const keepDetails = new Set(details.slice(0, MAX_PERSISTED_BOOK_DETAILS));

  const searches = client.clientState.queries
    .filter((q) => Array.isArray(q.queryKey) && q.queryKey[0] === "search")
    .sort((a, b) => (b.state.dataUpdatedAt || 0) - (a.state.dataUpdatedAt || 0));
  const keepSearches = new Set(searches.slice(0, MAX_PERSISTED_SEARCHES));

  return {
    ...client,
    clientState: {
      ...client.clientState,
      queries: client.clientState.queries.filter((q) => {
        const root = Array.isArray(q.queryKey) ? q.queryKey[0] : "";
        if (root === "bookDetail") return keepDetails.has(q);
        if (root === "search") return keepSearches.has(q);
        return true;
      }),
    },
  };
}

function parsePersistedClient(raw: string | null | undefined): PersistedClient | undefined {
  if (!raw) return undefined;
  try {
    const parsed = JSON.parse(raw) as PersistedClient;
    if (!parsed || typeof parsed !== "object" || !parsed.clientState) {
      return undefined;
    }
    if (parsed.buster !== NOCTUA_CACHE_BUSTER) {
      return undefined;
    }
    if (Date.now() - (parsed.timestamp || 0) > NOCTUA_PERSIST_MAX_AGE) {
      return undefined;
    }
    return sanitizeRestoredBootstrap(parsed);
  } catch {
    return undefined;
  }
}

function readLocalStorageSync(): string | null {
  if (typeof window === "undefined") return null;
  try {
    return window.localStorage.getItem(STORAGE_KEY);
  } catch {
    return null;
  }
}

function writeLocalStorageSafe(raw: string): void {
  if (typeof window === "undefined") return;
  try {
    window.localStorage.setItem(STORAGE_KEY, raw);
  } catch {
    try {
      window.localStorage.removeItem(STORAGE_KEY);
      window.localStorage.setItem(STORAGE_KEY, raw);
    } catch {
      // ignore storage quota errors; Go disk cache still persists
    }
  }
}

let saveTimer: ReturnType<typeof setTimeout> | null = null;

export const noctuaPersister: Persister = {
  persistClient: async (client: PersistedClient) => {
    const trimmed = trimPersistedClient(client);
    const serialized = JSON.stringify(trimmed);
    writeLocalStorageSafe(serialized);

    if (saveTimer) clearTimeout(saveTimer);
    saveTimer = setTimeout(() => {
      saveTimer = null;
      bridge.saveQueryCache(serialized).catch(() => {});
    }, 600);
  },
  restoreClient: async () => {
    const fromLocal = parsePersistedClient(readLocalStorageSync());
    if (fromLocal) {
      return fromLocal;
    }
    try {
      const fromDisk = await bridge.loadQueryCache();
      const restored = parsePersistedClient(fromDisk);
      if (restored) {
        writeLocalStorageSafe(fromDisk);
        return restored;
      }
    } catch {
      // ignore disk cache miss
    }
    return undefined;
  },
  removeClient: async () => {
    if (saveTimer) {
      clearTimeout(saveTimer);
      saveTimer = null;
    }
    if (typeof window !== "undefined") {
      try {
        window.localStorage.removeItem(STORAGE_KEY);
      } catch {
        // ignore
      }
    }
    await bridge.clearQueryCache().catch(() => {});
  },
};

export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 5 * 60 * 1000,
      gcTime: NOCTUA_PERSIST_MAX_AGE,
      refetchOnWindowFocus: false,
      refetchOnReconnect: true,
      retry: 1,
    },
  },
});

// Synchronous Frame-0 pre-hydration from localStorage so initial render has zero spinner / zero theme flash.
const initialSyncSnapshot = parsePersistedClient(readLocalStorageSync());
if (initialSyncSnapshot) {
  try {
    hydrate(queryClient, initialSyncSnapshot.clientState);
  } catch {
    // fallback to PersistQueryClientProvider async restore
  }
}

export async function clearUserScopedQueryCache(client: QueryClient): Promise<void> {
  client.removeQueries({ queryKey: ["profile"] });
  client.removeQueries({ queryKey: ["feed"] });
  client.removeQueries({ queryKey: ["search"] });
  client.removeQueries({ queryKey: ["bookDetail"] });
  await noctuaPersister.removeClient();
}
