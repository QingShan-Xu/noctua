CREATE TABLE IF NOT EXISTS chart_current (
  source_id TEXT NOT NULL,
  chart_id TEXT NOT NULL CHECK(chart_id IN ('popular','recommended','newest','rating')),
  category TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'never_run' CHECK(status IN
    ('ok','cover_degraded','empty','no_items','obfuscated','challenge','auth_required','error','never_run')),
  ingest_mode TEXT NOT NULL CHECK(ingest_mode IN ('direct','relay','external_feed','push')),
  items_json TEXT NOT NULL DEFAULT '[]' CHECK(json_valid(items_json)),
  item_count INTEGER NOT NULL DEFAULT 0,
  content_hash TEXT,
  fetched_at TEXT,
  last_attempt_at TEXT,
  last_success_at TEXT,
  consecutive_failures INTEGER NOT NULL DEFAULT 0,
  backoff_until TEXT,
  http_status INTEGER,
  duration_ms INTEGER,
  error_message TEXT,
  meta_json TEXT NOT NULL DEFAULT '{}',
  PRIMARY KEY (source_id, chart_id, category)
);

CREATE TABLE IF NOT EXISTS chart_snapshots (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  source_id TEXT NOT NULL,
  chart_id TEXT NOT NULL,
  category TEXT NOT NULL,
  ingest_mode TEXT NOT NULL,
  items_json TEXT NOT NULL,
  item_count INTEGER NOT NULL,
  content_hash TEXT NOT NULL,
  fetched_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS snapshots_recent
  ON chart_snapshots(source_id, chart_id, fetched_at DESC);

CREATE TRIGGER IF NOT EXISTS snapshot_first AFTER INSERT ON chart_current
WHEN NEW.content_hash IS NOT NULL
BEGIN
  INSERT INTO chart_snapshots(source_id,chart_id,category,ingest_mode,items_json,item_count,content_hash,fetched_at)
  VALUES(NEW.source_id,NEW.chart_id,NEW.category,NEW.ingest_mode,NEW.items_json,NEW.item_count,NEW.content_hash,NEW.fetched_at);
END;

CREATE TRIGGER IF NOT EXISTS snapshot_changed AFTER UPDATE OF content_hash ON chart_current
WHEN NEW.content_hash IS NOT NULL AND NEW.content_hash IS NOT OLD.content_hash
BEGIN
  INSERT INTO chart_snapshots(source_id,chart_id,category,ingest_mode,items_json,item_count,content_hash,fetched_at)
  VALUES(NEW.source_id,NEW.chart_id,NEW.category,NEW.ingest_mode,NEW.items_json,NEW.item_count,NEW.content_hash,NEW.fetched_at);
END;

CREATE TABLE IF NOT EXISTS external_sources (
  id TEXT PRIMARY KEY,
  kind TEXT NOT NULL CHECK(kind IN ('external_feed','relay','push')),
  name TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  target_source_id TEXT,
  channel TEXT NOT NULL CHECK(channel IN ('publish','webnovel')),
  region TEXT NOT NULL CHECK(region IN ('cn','tw','jp','global')),
  weight REAL NOT NULL CHECK(weight BETWEEN 0.1 AND 3.0),
  enabled INTEGER NOT NULL DEFAULT 1 CHECK(enabled IN (0,1)),
  base_url TEXT,
  feed_url TEXT,
  charts_json TEXT NOT NULL DEFAULT '{}',
  field_map_json TEXT NOT NULL DEFAULT '{}',
  headers_json TEXT NOT NULL DEFAULT '{}',
  created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS scrape_runs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  source_id TEXT NOT NULL,
  chart_id TEXT NOT NULL,
  category TEXT NOT NULL DEFAULT '',
  ingest_mode TEXT NOT NULL,
  status TEXT NOT NULL,
  item_count INTEGER NOT NULL,
  http_status INTEGER,
  duration_ms INTEGER NOT NULL,
  error_message TEXT,
  started_at TEXT NOT NULL,
  finished_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS runs_recent ON scrape_runs(source_id, chart_id, id DESC);
