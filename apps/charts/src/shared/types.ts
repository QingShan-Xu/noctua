import type { ChartKinds, Channels, Regions, StandardCategories } from "./taxonomy";
export type ChartKind = (typeof ChartKinds)[number];
export type Channel = (typeof Channels)[number];
export type Region = (typeof Regions)[number];
export type Category = (typeof StandardCategories)[number];
export type Status =
  | "ok"
  | "cover_degraded"
  | "empty"
  | "no_items"
  | "obfuscated"
  | "challenge"
  | "auth_required"
  | "error"
  | "never_run";
export type IngestMode = "direct" | "relay" | "external_feed" | "push";
export interface ChartItem {
  source_id: string;
  source_name: string;
  book_url: string;
  title: string;
  authors: string[];
  isbn?: string;
  channel: Channel;
  cover_url?: string;
  description?: string;
  tags: string[];
  latest_chapter?: string;
  word_count?: string;
  toc_url?: string;
  download_url?: string;
  format?: string;
  rank: number;
  rank_delta?: number;
  score?: number;
  metric_label?: string;
  publisher?: string;
  publish_date?: string;
  platform_url?: string;
  region: Region;
  cover_degraded?: boolean;
  group_name?: string;
  price?: string;
  comment_count?: number;
}
export interface FusedBook {
  key: string;
  rank: number;
  primary: ChartItem;
  sources: ChartItem[];
  fusion_score: number;
  chart_sources: {
    source_id: string;
    source_name: string;
    rank: number;
    weight: number;
    region: Region;
  }[];
}
export interface Platform {
  id: string;
  name: string;
  description: string;
  channels: Channel[];
  region: Region;
  weight: number;
  charts: ChartKind[];
  categories: string[];
  ingest_mode: IngestMode;
}
export interface ExternalSource {
  id: string;
  name: string;
  kind: Exclude<IngestMode, "direct">;
  target_source_id?: string;
  description?: string;
  enabled?: boolean;
  channel: Channel;
  region: Region;
  weight: number;
  base_url?: string;
  feed_url?: string;
  charts: Partial<Record<ChartKind, string>>;
  field_map?: Record<string, string>;
  headers?: Record<string, string>;
}
export interface ChartResult {
  status: Status;
  items: ChartItem[];
  http_status?: number;
  error_message?: string;
}
export interface ChartResponse extends ChartResult {
  source_id: string;
  chart_id: ChartKind;
  category: string;
  ingest_mode: IngestMode;
  fetched_at: string | null;
  last_success_at: string | null;
  last_attempt_at: string | null;
  item_count: number;
  stale: boolean;
}
export interface UnifiedResponse {
  chart_id: ChartKind;
  items: FusedBook[];
  item_count: number;
  fetched_at: string | null;
  sources: string[];
}

export interface WallBoard {
  platform: Platform;
  chart_id: ChartKind;
  variant?: string;
  fetched_at: string | null;
  item_count: number;
  items: ChartItem[];
}
export interface WallResponse {
  chart_id: ChartKind;
  fetched_at: string | null;
  unified: FusedBook[];
  unified_total: number;
  boards: WallBoard[];
}
