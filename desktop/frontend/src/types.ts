export interface ZLibBook {
  id: string;
  hash?: string;
  isbn?: string;
  isbn_10?: string;
  isbn_13?: string;
  url: string;
  cover?: string;
  name: string;
  authors?: string[];
  publisher?: string;
  year?: string;
  language?: string;
  extension?: string;
  size?: string;
  rating?: string;
  quality?: string;
  description?: string;
  categories?: string;
  edition?: string;
  pages?: string;
  download_url?: string;
}

export interface SearchResult {
  books: ZLibBook[];
  page: number;
  total_pages: number;
}

export interface HistoryItem {
  id?: string;
  hash?: string;
  name: string;
  authors?: string[];
  url: string;
  download_url?: string;
  extension?: string;
  size?: string;
  date: string;
  isbn?: string;
  isbn_10?: string;
  isbn_13?: string;
}

export interface HistoryResult {
  items: HistoryItem[];
  page: number;
  total_pages: number;
}

export interface UserProfile {
  daily_amount: number;
  daily_allowed: number;
  daily_remaining: number;
  id?: string;
  name?: string;
  email?: string;
  kindle_email?: string;
  premium?: boolean;
  confirmed?: boolean;
  donations_active?: boolean;
  donations_expire?: string;
  personal_domains?: string[];
  quota_known: boolean;
}

export interface AuthState {
  logged_in: boolean;
  domain: string;
  email: string;
  profile?: UserProfile;
}

export interface WeReadState {
  logged_in: boolean;
  vid?: string;
  name?: string;
}

export interface KindleConfig {
  to: string;
  from: string;
  smtp_host: string;
  smtp_port: number;
  smtp_security?: string;
}

export interface KindleState {
  config: KindleConfig;
  has_password: boolean;
}

export interface DesktopSettings {
  download_dir: string;
  library_dirs?: string[];
  proxy_url?: string;
  weread_proxy_url?: string;
  kindle_password?: string;
  google_books_key?: string;
  weread_api_key?: string;
  meta_sources?: string[];
  name_layout?: string;
  theme?: string;
  color_scheme?: "paper" | "graphite";
  mirror_mode?: "auto" | "manual";
  ignored_update_version?: string;
  recent_searches?: string[];
  has_kindle_pwd_hint?: boolean;
}

export interface TransferTask {
  id: string;
  kind: "download" | "weread" | "kindle" | "download_weread" | "download_kindle";
  book_ref?: string;
  source_path?: string;
  title: string;
  authors?: string;
  status: "queued" | "running" | "completed" | "failed" | "cancelled";
  stage_text: string;
  written: number;
  total: number;
  percent: number;
  file_path?: string;
  error?: string;
  created_at: number;
}

export interface MirrorHealthStatus {
  domain: string;
  status: "checking" | "healthy" | "unhealthy";
  online: boolean;
  latency_ms: number;
  detail?: string;
  checked_at: number;
}

export interface UpdateStatus {
  current_version: string;
  latest_version?: string;
  has_update: boolean;
  ignored: boolean;
  state:
    | "idle"
    | "checking"
    | "available"
    | "up_to_date"
    | "downloading"
    | "verifying"
    | "installing"
    | "ready"
    | "error";
  release_url?: string;
  release_notes?: string;
  published_at?: string;
  asset_name?: string;
  asset_url?: string;
  asset_size?: number;
  checksum_url?: string;
  downloaded?: number;
  total?: number;
  percent?: number;
  file_path?: string;
  sha256_verified?: boolean;
  checked_at?: number;
  error?: string;
}

export interface BootstrapState {
  app_version: string;
  auth: AuthState;
  weread: WeReadState;
  kindle: KindleState;
  settings: DesktopSettings;
  known_domains: string[];
  user_mirrors: string[];
  tasks: TransferTask[];
  mirror_health: MirrorHealthStatus;
  update_status: UpdateStatus;
}

export interface ProbeApplyResult {
  results: MirrorCheckResult[];
  applied_domain: string;
  auto_switched: boolean;
  bootstrap: BootstrapState;
}

export interface SearchRequest {
  query: string;
  page: number;
  count: number;
  exact: boolean;
  from_year: number;
  to_year: number;
  languages: string[];
  extensions: string[];
  order: string;
}

export interface MirrorCheckResult {
  domain: string;
  status: string;
  http_status?: number;
  final_url?: string;
  detail?: string;
  zlib_eapi: boolean;
  latency_ms: number;
  recommended: boolean;
}

export interface WeReadQRStart {
  uuid: string;
  qr_image_data: string;
}

export interface WeReadQREvent {
  uuid: string;
  state: "waiting" | "scanned" | "confirmed" | "expired" | "declined" | "error";
  name?: string;
  vid?: string;
  detail?: string;
}

export interface LocalBook {
  path: string;
  file_name: string;
  format: string;
  size: number;
  mod_time: number;
  title: string;
  authors?: string[];
  publisher?: string;
  published?: string;
  languages?: string[];
  tags?: string[];
  series?: string;
  series_index?: number;
  isbn?: string;
  zlib_id?: string;
  description?: string;
  rating?: number;
  has_cover: boolean;
}

export interface MetaChangeDTO {
  field: string;
  old: string;
  new: string;
  fill: boolean;
  default_selected: boolean;
  editable: boolean;
  note?: string;
  cover_url?: string;
}

export interface MetaCandidateDTO {
  index: number;
  sources: string[];
  match: string;
  score: number;
  title: string;
  authors?: string[];
  publisher?: string;
  published?: string;
  languages?: string[];
  tags?: string[];
  series_label?: string;
  isbn?: string;
  description?: string;
  cover_url?: string;
  diff: MetaChangeDTO[];
}

export interface MetaLookupResponse {
  query: {
    title?: string;
    authors?: string[];
    isbns?: string[];
    publisher?: string;
    year?: string;
  };
  title_from?: string;
  authors_from?: string;
  alt_title?: string;
  used_sources: string[];
  candidates: MetaCandidateDTO[];
  source_errors?: string[];
}

export interface ApplyMetaRequest {
  path: string;
  fields: Record<string, string>;
  cover_url?: string;
  custom_cover_path?: string;
  rename: boolean;
  name_layout?: string;
}

export interface DroppedBooksEvent {
  count: number;
  books: LocalBook[];
}

export interface WindowFocusResult {
  proxy_changed: boolean;
  rechecked_health: boolean;
  throttled: boolean;
  current_health_state: string;
}
