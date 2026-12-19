PRAGMA foreign_keys=ON;
BEGIN;
CREATE TABLE IF NOT EXISTS schema_migrations(version INTEGER PRIMARY KEY, applied_at TEXT DEFAULT CURRENT_TIMESTAMP);
CREATE TABLE IF NOT EXISTS imports(
 id INTEGER PRIMARY KEY AUTOINCREMENT, filename TEXT, path TEXT UNIQUE, sha256 TEXT UNIQUE, size INTEGER,
 parser_version TEXT, start TEXT, end TEXT, opening INTEGER, closing INTEGER, diff INTEGER,
 status TEXT, created_at TEXT DEFAULT CURRENT_TIMESTAMP);
CREATE TABLE IF NOT EXISTS operations(
 id INTEGER PRIMARY KEY AUTOINCREMENT, import_id INTEGER REFERENCES imports ON DELETE CASCADE,
 source_sequence INTEGER, transaction_date TEXT, processed TEXT, source_description TEXT,
 amount_kopecks INTEGER, balance_kopecks INTEGER, page_number INTEGER, UNIQUE(import_id,source_sequence));
CREATE TABLE IF NOT EXISTS categories(id INTEGER PRIMARY KEY AUTOINCREMENT,name TEXT, normalized TEXT UNIQUE,created_at TEXT DEFAULT CURRENT_TIMESTAMP);
CREATE TABLE IF NOT EXISTS operation_edits(operation_id INTEGER PRIMARY KEY REFERENCES operations ON DELETE CASCADE,
 description TEXT,category_id INTEGER REFERENCES categories ON DELETE SET NULL,note TEXT,updated_at TEXT DEFAULT CURRENT_TIMESTAMP);
CREATE TABLE IF NOT EXISTS file_deletion_queue(import_id INTEGER PRIMARY KEY,path TEXT,requested_at TEXT DEFAULT CURRENT_TIMESTAMP);
INSERT OR IGNORE INTO schema_migrations(version) VALUES(1);
CREATE TABLE IF NOT EXISTS import_accounts(
 import_id INTEGER PRIMARY KEY REFERENCES imports ON DELETE CASCADE,
 account_key TEXT NOT NULL, label TEXT NOT NULL, fee_difference INTEGER NOT NULL);
INSERT OR IGNORE INTO schema_migrations(version) VALUES(2);
COMMIT;
