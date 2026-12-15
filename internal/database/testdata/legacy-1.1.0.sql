-- Minimal 1.1.0 schema used by the legacy migration tests. It mirrors
-- src-tauri/migrations/0001_init.sql closely enough to exercise every column
-- the importer reads, including the extra columns that do not exist in 2.0.
CREATE TABLE clipboard_groups (
    id          TEXT    PRIMARY KEY,
    name        TEXT    NOT NULL,
    icon        TEXT    NOT NULL,
    is_hidden   INTEGER NOT NULL DEFAULT 0,
    sort_order  INTEGER NOT NULL DEFAULT 0,
    created_at  TEXT    NOT NULL,
    updated_at  TEXT    NOT NULL
);

CREATE TABLE clipboard_apps (
    id          TEXT    PRIMARY KEY,
    name        TEXT    NOT NULL,
    icon_file   TEXT,
    platform    TEXT    NOT NULL,
    created_at  TEXT    NOT NULL,
    updated_at  TEXT    NOT NULL
);

CREATE TABLE clipboard_items (
    id            TEXT    PRIMARY KEY,
    kind          TEXT    NOT NULL,
    sub_kind      TEXT,
    group_id      TEXT    REFERENCES clipboard_groups(id) ON DELETE SET NULL,
    source_app_id TEXT    REFERENCES clipboard_apps(id)   ON DELETE SET NULL,
    content       TEXT    NOT NULL,
    content_hash  TEXT    NOT NULL,
    search_text   TEXT,
    summary       TEXT,
    file_types    TEXT,
    size          INTEGER,
    width         INTEGER,
    height        INTEGER,
    use_count     INTEGER NOT NULL DEFAULT 1,
    is_favorite   INTEGER NOT NULL DEFAULT 0,
    is_pinned     INTEGER NOT NULL DEFAULT 0,
    is_sensitive  INTEGER NOT NULL DEFAULT 0,
    platform      TEXT    NOT NULL,
    note          TEXT,
    created_at    TEXT    NOT NULL,
    updated_at    TEXT    NOT NULL,
    CHECK (kind <> 'files' OR trim(content) <> '')
);

CREATE TABLE file_type_icons (
    cache_key   TEXT NOT NULL,
    platform    TEXT NOT NULL,
    icon_file   TEXT NOT NULL,
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL,
    PRIMARY KEY (cache_key, platform)
);

CREATE TABLE _sqlx_migrations (
    version        BIGINT PRIMARY KEY,
    description    TEXT NOT NULL,
    installed_on   TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    success        BOOLEAN NOT NULL,
    checksum       BLOB NOT NULL,
    execution_time BIGINT NOT NULL
);

INSERT INTO _sqlx_migrations (version, description, success, checksum, execution_time)
VALUES (1, 'init', 1, X'00', 0);

INSERT INTO clipboard_groups (id, name, icon, is_hidden, sort_order, created_at, updated_at)
VALUES ('group-a', 'Work', 'folder', 0, 0, '2025-01-01T00:00:00+00:00', '2025-01-02T00:00:00+00:00');

INSERT INTO clipboard_apps (id, name, icon_file, platform, created_at, updated_at)
VALUES ('com.apple.finder', 'Finder', 'finder.png', 'macos', '2025-01-01T00:00:00+00:00', '2025-01-02T00:00:00+00:00');
INSERT INTO clipboard_apps (id, name, icon_file, platform, created_at, updated_at)
VALUES ('com.example.editor', 'Editor', NULL, 'macos', '2025-01-03T00:00:00+00:00', '2025-01-04T00:00:00+00:00');

INSERT INTO clipboard_items (id, kind, sub_kind, group_id, source_app_id, content, content_hash,
    search_text, summary, file_types, size, width, height, use_count, is_favorite, is_pinned,
    is_sensitive, platform, note, created_at, updated_at)
VALUES ('item-url', 'text', 'url', 'group-a', 'com.apple.finder', 'https://example.com',
    'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
    'https://example.com example', 'Example site', NULL, 13, NULL, NULL, 1, 1, 0, 0, 'macos',
    'favorite link', '2026-12-12T13:46:11.300023+00:00', '2026-12-12T13:46:11.300023+00:00');

INSERT INTO clipboard_items (id, kind, sub_kind, group_id, source_app_id, content, content_hash,
    search_text, summary, file_types, size, width, height, use_count, is_favorite, is_pinned,
    is_sensitive, platform, note, created_at, updated_at)
VALUES ('item-image', 'image', NULL, NULL, 'com.example.editor', 'image.png',
    'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',
    NULL, NULL, NULL, 1024, 100, 80, 2, 0, 1, 0, 'macos', NULL,
    '2026-12-12T13:47:11.000000+00:00', '2026-12-12T13:47:12.000000+00:00');

INSERT INTO clipboard_items (id, kind, sub_kind, group_id, source_app_id, content, content_hash,
    search_text, summary, file_types, size, width, height, use_count, is_favorite, is_pinned,
    is_sensitive, platform, note, created_at, updated_at)
VALUES ('item-files', 'files', NULL, NULL, 'com.apple.finder', '/Users/ayang/report.pdf',
    'cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc',
    'report.pdf', NULL, '["pdf"]', 2048, NULL, NULL, 1, 0, 0, 0, 'macos', NULL,
    '2026-12-12T13:48:11+00:00', '2026-12-12T13:48:11+00:00');

INSERT INTO clipboard_items (id, kind, sub_kind, group_id, source_app_id, content, content_hash,
    search_text, summary, file_types, size, width, height, use_count, is_favorite, is_pinned,
    is_sensitive, platform, note, created_at, updated_at)
VALUES ('item-text', 'text', NULL, 'group-a', NULL, 'hello migration',
    'dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd',
    'hello migration', NULL, NULL, 15, NULL, NULL, 1, 0, 0, 1, 'macos', 'secret',
    '2025-01-01T00:00:00+00:00', '2025-01-02T00:00:00+00:00');

INSERT INTO file_type_icons (cache_key, platform, icon_file, created_at, updated_at)
VALUES ('<dir>', 'macos', 'folder.png', '2025-01-01T00:00:00+00:00', '2025-01-01T00:00:00+00:00');
INSERT INTO file_type_icons (cache_key, platform, icon_file, created_at, updated_at)
VALUES ('<dir>', 'windows', 'folder.ico', '2025-01-01T00:00:00+00:00', '2025-01-01T00:00:00+00:00');
INSERT INTO file_type_icons (cache_key, platform, icon_file, created_at, updated_at)
VALUES ('.txt', 'macos', 'txt.png', '2025-01-01T00:00:00+00:00', '2025-01-01T00:00:00+00:00');
