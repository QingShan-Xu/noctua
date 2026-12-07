import { Call, Events } from "@wailsio/runtime";
import type {
  ApplyMetaRequest,
  BootstrapState,
  DroppedBooksEvent,
  KindleConfig,
  LocalBook,
  MetaLookupResponse,
  MirrorCheckResult,
  MirrorHealthStatus,
  ProbeApplyResult,
  SearchRequest,
  SearchResult,
  TransferTask,
  UpdateStatus,
  UserProfile,
  WeReadQRStart,
  WindowFocusResult,
  ZLibBook,
  DesktopSettings,
} from "../types";

const SERVICE_PREFIX = "main.DesktopService.";

export function isWailsEnv(): boolean {
  if (typeof window === "undefined") return false;
  if ((window as unknown as { __ZLIB_HTTP_PREVIEW__?: boolean }).__ZLIB_HTTP_PREVIEW__) {
    return false;
  }
  return Boolean((window as unknown as { _wails?: unknown })._wails);
}

async function rpc<T>(method: string, ...args: unknown[]): Promise<T> {
  if (isWailsEnv()) {
    return (await Call.ByName(`${SERVICE_PREFIX}${method}`, ...args)) as T;
  }
  const resp = await fetch(`/api/rpc/${method}`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(args),
  });
  const payload = await resp.json().catch(() => ({}));
  if (!resp.ok || payload.error) {
    throw new Error(payload.error || `请求失败 (${resp.status})`);
  }
  return payload.result as T;
}

let previewSSE: EventSource | null = null;
function getPreviewSSE(): EventSource {
  if (!previewSSE) {
    previewSSE = new EventSource("/api/events");
  }
  return previewSSE;
}

export function onEvent<T>(name: string, handler: (data: T) => void): () => void {
  if (isWailsEnv()) {
    return Events.On(name, (ev) => {
      handler(ev.data as T);
    });
  }
  const sse = getPreviewSSE();
  const listener = (e: MessageEvent) => {
    try {
      handler(JSON.parse(e.data) as T);
    } catch {
      // ignore malformed payload
    }
  };
  sse.addEventListener(name, listener as EventListener);
  return () => sse.removeEventListener(name, listener as EventListener);
}

export function coverProxyUrl(rawUrl?: string, mode: "zlib" | "meta" = "zlib"): string {
  if (!rawUrl) return "";
  return `/api/cover?mode=${mode}&url=${encodeURIComponent(rawUrl)}`;
}

export function localCoverUrl(path: string, modTime: number): string {
  return `/api/local-cover?path=${encodeURIComponent(path)}&t=${modTime}`;
}

export const bridge = {
  getBootstrapState: () => rpc<BootstrapState>("GetBootstrapState"),
  saveSettings: (next: DesktopSettings) => rpc<BootstrapState>("SaveSettings", next),
  addUserMirror: (rawUrl: string) => rpc<string[]>("AddUserMirror", rawUrl),
  removeUserMirror: (rawUrl: string) => rpc<string[]>("RemoveUserMirror", rawUrl),
  pickDirectory: (defaultDir: string) => rpc<string>("PickDirectory", defaultDir),
  pickEbookFiles: () => rpc<string[]>("PickEbookFiles"),

  probeMirrors: () => rpc<MirrorCheckResult[]>("ProbeMirrors"),
  probeAndApplyMirrors: (autoSelect: boolean) =>
    rpc<ProbeApplyResult>("ProbeAndApplyMirrors", autoSelect),
  setMirrorMode: (mode: "auto" | "manual") => rpc<BootstrapState>("SetMirrorMode", mode),
  checkActiveMirrorNow: () => rpc<MirrorHealthStatus>("CheckActiveMirrorNow"),
  autoSelectMirror: () => rpc<BootstrapState>("AutoSelectMirror"),
  switchDomain: (domain: string) => rpc<BootstrapState>("SwitchDomain", domain),
  loginZLib: (domain: string, email: string, password: string) =>
    rpc<BootstrapState>("LoginZLib", domain, email, password),
  importCookiesZLib: (domain: string, rawCookies: string) =>
    rpc<BootstrapState>("ImportCookiesZLib", domain, rawCookies),
  logoutZLib: () => rpc<BootstrapState>("LogoutZLib"),
  refreshProfile: () => rpc<UserProfile>("RefreshProfile"),

  searchBooks: (req: SearchRequest) => rpc<SearchResult>("SearchBooks", req),
  getFeed: <T = SearchResult>(kind: "popular" | "recommended" | "favorites" | "history", page = 1) =>
    rpc<T>("GetFeed", kind, page),
  getBookDetail: (ref: string) => rpc<ZLibBook>("GetBookDetail", ref),
  deleteHistoryItem: (ref: string) => rpc<void>("DeleteHistoryItem", ref),

  startDownload: (book: ZLibBook, afterAction: "" | "weread" | "kindle" = "") =>
    rpc<TransferTask>("StartDownload", book, afterAction),
  cancelTask: (taskId: string) => rpc<void>("CancelTask", taskId),
  clearFinishedTasks: () => rpc<TransferTask[]>("ClearFinishedTasks"),

  startWeReadQRLogin: () => rpc<WeReadQRStart>("StartWeReadQRLogin"),
  cancelWeReadQRLogin: () => rpc<void>("CancelWeReadQRLogin"),
  logoutWeRead: () => rpc<void>("LogoutWeRead"),
  sendFileToWeRead: (filePath: string) => rpc<TransferTask>("SendFileToWeRead", filePath),

  saveKindleConfig: (cfg: KindleConfig, password: string) =>
    rpc<void>("SaveKindleConfig", cfg, password),
  sendFileToKindle: (filePath: string) => rpc<TransferTask>("SendFileToKindle", filePath),

  scanLocalLibrary: () => rpc<LocalBook[]>("ScanLocalLibrary"),
  importFilesToLibrary: (paths: string[]) => rpc<LocalBook[]>("ImportFilesToLibrary", paths),
  lookupBookMetadata: (
    path: string,
    customTitle: string,
    customAuthor: string,
    customISBN: string,
    sources: string[],
  ) => rpc<MetaLookupResponse>("LookupBookMetadata", path, customTitle, customAuthor, customISBN, sources),
  applyBookMetadata: (req: ApplyMetaRequest) => rpc<LocalBook>("ApplyBookMetadata", req),
  revealInFinder: (path: string) => rpc<void>("RevealInFinder", path),
  openBookFile: (path: string) => rpc<void>("OpenBookFile", path),
  deleteLocalBook: (path: string) => rpc<void>("DeleteLocalBook", path),

  checkForUpdate: () => rpc<UpdateStatus>("CheckForUpdate"),
  downloadAndPrepareUpdate: () => rpc<UpdateStatus>("DownloadAndPrepareUpdate"),
  downloadAndInstallUpdate: () => rpc<UpdateStatus>("DownloadAndInstallUpdate"),
  cancelUpdateDownload: () => rpc<UpdateStatus>("CancelUpdateDownload"),
  installDownloadedUpdate: () => rpc<string>("InstallDownloadedUpdate"),
  revealUpdateFile: () => rpc<void>("RevealUpdateFile"),
  ignoreUpdateVersion: (version: string) =>
    rpc<BootstrapState>("IgnoreUpdateVersion", version),
  openExternalURL: (url: string) => rpc<void>("OpenExternalURL", url),
  openRegistrationPage: (preferredDomain = "") =>
    rpc<string>("OpenRegistrationPage", preferredDomain),
  onWindowFocus: () => rpc<WindowFocusResult>("OnWindowFocus"),

  loadQueryCache: () => rpc<string>("LoadQueryCache"),
  saveQueryCache: (raw: string) => rpc<void>("SaveQueryCache", raw),
  clearQueryCache: () => rpc<void>("ClearQueryCache"),
};

export function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB"];
  let idx = 0;
  let val = bytes;
  while (val >= 1024 && idx < units.length - 1) {
    val /= 1024;
    idx++;
  }
  return `${val >= 10 || idx === 0 ? val.toFixed(0) : val.toFixed(1)} ${units[idx]}`;
}

export function bookRef(book: Pick<ZLibBook, "id" | "hash">): string {
  if (!book.id) return "";
  if (book.id.includes(":") || !book.hash) return book.id;
  return `${book.id}:${book.hash}`;
}

export function normalizeISBN(raw?: string): string {
  if (!raw) return "";
  return raw.replace(/[^0-9xX]/g, "").toUpperCase();
}

export function findMatchingLocalBook(
  onlineBook: ZLibBook | null | undefined,
  localBooks: LocalBook[],
  tasks: TransferTask[],
): LocalBook | undefined {
  if (!onlineBook || localBooks.length === 0) return undefined;

  const ref = bookRef(onlineBook);
  const bareId = (onlineBook.id || "").split(":")[0].trim();

  // 1. Match embedded zlib-id identifier
  if (ref || bareId) {
    const byId = localBooks.find((lb) => {
      if (!lb.zlib_id) return false;
      if (ref && lb.zlib_id === ref) return true;
      const lbBare = lb.zlib_id.split(":")[0].trim();
      return Boolean(bareId && lbBare === bareId);
    });
    if (byId) return byId;
  }

  // 2. Match normalized ISBN-13 / ISBN-10 / ISBN
  const candidateISBNs = [
    normalizeISBN(onlineBook.isbn_13),
    normalizeISBN(onlineBook.isbn_10),
    normalizeISBN(onlineBook.isbn),
  ].filter((x) => x.length >= 10);

  if (candidateISBNs.length > 0) {
    const byISBN = localBooks.find((lb) => {
      const lbISBN = normalizeISBN(lb.isbn);
      return lbISBN.length >= 10 && candidateISBNs.includes(lbISBN);
    });
    if (byISBN) return byISBN;
  }

  // 3. Match completed session download task file_path
  if (ref) {
    const doneTask = tasks.find(
      (t) => t.status === "completed" && t.book_ref === ref && Boolean(t.file_path),
    );
    if (doneTask?.file_path) {
      const byPath = localBooks.find((lb) => lb.path === doneTask.file_path);
      if (byPath) return byPath;
    }
  }

  return undefined;
}

export async function uploadDroppedFiles(files: FileList | File[]): Promise<DroppedBooksEvent> {
  const form = new FormData();
  Array.from(files).forEach((f) => {
    form.append("files", f, f.name);
  });
  const resp = await fetch("/api/import-upload", {
    method: "POST",
    body: form,
  });
  const payload = await resp.json().catch(() => ({}));
  if (!resp.ok || payload.error) {
    throw new Error(payload.error || `导入失败 (${resp.status})`);
  }
  return payload.result as DroppedBooksEvent;
}
