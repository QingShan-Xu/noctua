CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE books (
 id TEXT PRIMARY KEY, title TEXT NOT NULL CHECK(length(trim(title))>0),
 sort_title TEXT NOT NULL, authors_json TEXT NOT NULL, publisher TEXT NOT NULL,
 published_at TEXT NOT NULL, languages_json TEXT NOT NULL, tags_json TEXT NOT NULL,
 series TEXT NOT NULL, series_index REAL NOT NULL, isbn TEXT NOT NULL, description TEXT NOT NULL,
 rating REAL NOT NULL, status TEXT NOT NULL CHECK(status IN ('unread','reading','finished','shelved')),
 cover_hash TEXT NOT NULL, ambient_color TEXT NOT NULL, custom_meta_json TEXT NOT NULL,
 created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL, deleted_at INTEGER NOT NULL DEFAULT 0,
 isbn_key TEXT NOT NULL, title_key TEXT NOT NULL, author_key TEXT NOT NULL,
 cleared_json TEXT NOT NULL DEFAULT '{}'
);
CREATE INDEX by_isbn ON books(isbn_key) WHERE deleted_at=0;
CREATE INDEX by_identity ON books(title_key,author_key) WHERE deleted_at=0;
CREATE INDEX by_status ON books(status,updated_at DESC) WHERE deleted_at=0;

CREATE TABLE sources (
 id TEXT PRIMARY KEY, kind TEXT NOT NULL, name TEXT NOT NULL, group_name TEXT NOT NULL,
 base_url TEXT NOT NULL, config_json TEXT NOT NULL, enabled INTEGER NOT NULL,
 priority INTEGER NOT NULL, health_json TEXT NOT NULL, updated_at INTEGER NOT NULL
);
CREATE TABLE book_files (
 id TEXT PRIMARY KEY, book_id TEXT NOT NULL REFERENCES books ON DELETE CASCADE,
 format TEXT NOT NULL, sha256 TEXT NOT NULL DEFAULT '', file_size INTEGER NOT NULL,
 local_path TEXT NOT NULL, remote_key TEXT NOT NULL, source_id TEXT REFERENCES sources ON DELETE SET NULL,
 source_book_url TEXT NOT NULL, is_primary INTEGER NOT NULL, added_at INTEGER NOT NULL
);
CREATE UNIQUE INDEX by_digest ON book_files(sha256) WHERE sha256<>'';
CREATE UNIQUE INDEX primary_file ON book_files(book_id) WHERE is_primary=1;
CREATE INDEX by_book ON book_files(book_id,format);

CREATE TABLE collections (
 id TEXT PRIMARY KEY, name TEXT NOT NULL CHECK(length(trim(name))>0),
 parent_id TEXT REFERENCES collections ON DELETE SET NULL, kind TEXT NOT NULL, query_json TEXT NOT NULL,
 sort_order INTEGER NOT NULL, created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL
);
CREATE TABLE book_collections (
 book_id TEXT NOT NULL REFERENCES books ON DELETE CASCADE,
 collection_id TEXT NOT NULL REFERENCES collections ON DELETE CASCADE, PRIMARY KEY(book_id,collection_id)
);
CREATE INDEX by_collection ON book_collections(collection_id);
CREATE TABLE chapters (
 id INTEGER PRIMARY KEY,
 book_id TEXT NOT NULL REFERENCES books ON DELETE CASCADE, chapter_index INTEGER NOT NULL CHECK(chapter_index>=0),
 title TEXT NOT NULL, href TEXT NOT NULL, word_count INTEGER NOT NULL, cached_hash TEXT NOT NULL,
 level INTEGER NOT NULL, updated_at INTEGER NOT NULL, UNIQUE(book_id,chapter_index)
);
CREATE TABLE reading_progress (
 book_id TEXT PRIMARY KEY REFERENCES books ON DELETE CASCADE, device_id TEXT NOT NULL,
 locator_json TEXT NOT NULL, percent REAL NOT NULL CHECK(percent BETWEEN 0 AND 100), updated_at INTEGER NOT NULL
);
CREATE INDEX latest_progress ON reading_progress(updated_at DESC);
CREATE TABLE annotations (
 id TEXT PRIMARY KEY, book_id TEXT NOT NULL REFERENCES books ON DELETE CASCADE,
 kind TEXT NOT NULL CHECK(kind IN ('highlight','note','bookmark')), locator_json TEXT NOT NULL,
 end_locator_json TEXT NOT NULL, style_color TEXT NOT NULL, style_mode TEXT NOT NULL, selected_text TEXT NOT NULL,
 note_markdown TEXT NOT NULL, tags_json TEXT NOT NULL, created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL,
 deleted_at INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX by_annotation ON annotations(book_id,updated_at DESC) WHERE deleted_at=0;
CREATE TABLE reading_sessions (
 id TEXT PRIMARY KEY, book_id TEXT NOT NULL REFERENCES books ON DELETE CASCADE, device_id TEXT NOT NULL,
 started_at INTEGER NOT NULL, ended_at INTEGER NOT NULL, duration_sec INTEGER NOT NULL CHECK(duration_sec>=0),
 words_read INTEGER NOT NULL CHECK(words_read>=0)
);
CREATE INDEX by_session ON reading_sessions(book_id,started_at DESC);
CREATE TABLE purify_rules (
 id TEXT PRIMARY KEY, scope TEXT NOT NULL CHECK(scope IN ('global','source','book')), scope_id TEXT NOT NULL,
 name TEXT NOT NULL, pattern TEXT NOT NULL, replacement TEXT NOT NULL, is_regex INTEGER NOT NULL,
 enabled INTEGER NOT NULL, order_index INTEGER NOT NULL
);
CREATE TABLE ai_context (
 book_id TEXT NOT NULL REFERENCES books ON DELETE CASCADE, up_to_chapter INTEGER NOT NULL CHECK(up_to_chapter>=0),
 summary_json TEXT NOT NULL, characters_json TEXT NOT NULL, outline_json TEXT NOT NULL,
 updated_at INTEGER NOT NULL, PRIMARY KEY(book_id,up_to_chapter)
);
CREATE TABLE sync_oplog (
 op_id TEXT PRIMARY KEY, hlc_ts TEXT NOT NULL UNIQUE, device_id TEXT NOT NULL, entity_type TEXT NOT NULL,
 entity_id TEXT NOT NULL, op_kind TEXT NOT NULL CHECK(op_kind IN ('upsert','delete')),
 payload_json TEXT NOT NULL, synced_at INTEGER NOT NULL
);
CREATE INDEX outbox ON sync_oplog(hlc_ts) WHERE synced_at=0;

-- Trigrams match substrings inside unsegmented CJK text. Shorter terms
-- use literal substring matching over the same stored text.
CREATE VIRTUAL TABLE books_fts USING fts5(book_id UNINDEXED,title,authors,tags,series,isbn,publisher,description,tokenize='trigram');
CREATE TRIGGER books_insert AFTER INSERT ON books WHEN new.deleted_at=0 BEGIN
 INSERT INTO books_fts(rowid,book_id,title,authors,tags,series,isbn,publisher,description)
 VALUES(new.rowid,new.id,new.title,coalesce((SELECT group_concat(value, ' ') FROM json_each(new.authors_json)),''),coalesce((SELECT group_concat(value, ' ') FROM json_each(new.tags_json)),''),new.series,new.isbn,new.publisher,new.description);
END;
CREATE TRIGGER books_delete AFTER DELETE ON books BEGIN
 DELETE FROM books_fts WHERE rowid=old.rowid;
END;
CREATE TRIGGER books_update AFTER UPDATE OF title,authors_json,tags_json,series,isbn,publisher,description,deleted_at ON books BEGIN
 DELETE FROM books_fts WHERE rowid=old.rowid;
 INSERT INTO books_fts(rowid,book_id,title,authors,tags,series,isbn,publisher,description)
 SELECT new.rowid,new.id,new.title,coalesce((SELECT group_concat(value, ' ') FROM json_each(new.authors_json)),''),coalesce((SELECT group_concat(value, ' ') FROM json_each(new.tags_json)),''),new.series,new.isbn,new.publisher,new.description WHERE new.deleted_at=0;
END;
CREATE VIRTUAL TABLE annotations_fts USING fts5(selected_text,note_markdown,tags,tokenize='trigram');
CREATE TRIGGER annotations_insert AFTER INSERT ON annotations WHEN new.deleted_at=0 BEGIN
 INSERT INTO annotations_fts(rowid,selected_text,note_markdown,tags) VALUES(new.rowid,new.selected_text,new.note_markdown,coalesce((SELECT group_concat(value, ' ') FROM json_each(new.tags_json)),''));
END;
CREATE TRIGGER annotations_delete AFTER DELETE ON annotations BEGIN
 DELETE FROM annotations_fts WHERE rowid=old.rowid;
END;
CREATE TRIGGER annotations_update AFTER UPDATE ON annotations BEGIN
 DELETE FROM annotations_fts WHERE rowid=old.rowid;
 INSERT INTO annotations_fts(rowid,selected_text,note_markdown,tags)
 SELECT new.rowid,new.selected_text,new.note_markdown,coalesce((SELECT group_concat(value, ' ') FROM json_each(new.tags_json)),'') WHERE new.deleted_at=0;
END;
CREATE VIRTUAL TABLE content_fts USING fts5(book_id UNINDEXED,chapter_index UNINDEXED,title UNINDEXED,href UNINDEXED,body,tokenize='trigram');
-- Matching row IDs allow reindexing one book without scanning every passage.
CREATE TRIGGER chapters_delete AFTER DELETE ON chapters BEGIN
 DELETE FROM content_fts WHERE rowid=old.id;
END;
CREATE TRIGGER chapters_update AFTER UPDATE OF title,href ON chapters BEGIN
 UPDATE content_fts SET title=new.title,href=new.href WHERE rowid=new.id;
END;
