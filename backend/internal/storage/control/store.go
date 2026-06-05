package control

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

type Store struct {
	db   *sql.DB
	path string
}

type Status struct {
	OK        bool   `json:"ok"`
	Path      string `json:"path"`
	Error     string `json:"error,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

func Open(dataDir string) (*Store, error) {
	if dataDir == "" {
		return nil, errors.New("data_dir is empty")
	}
	dbPath := filepath.Join(dataDir, "control", "etl_control.sqlite")
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	store := &Store{db: db, path: dbPath}
	if err := store.init(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) Path() string {
	if s == nil {
		return ""
	}
	return s.path
}

func (s *Store) Status() Status {
	if s == nil || s.db == nil {
		return Status{OK: false, Error: "control store not initialized"}
	}
	if err := s.db.Ping(); err != nil {
		return Status{OK: false, Path: s.path, Error: err.Error()}
	}
	return Status{OK: true, Path: s.path, UpdatedAt: time.Now().Format(time.RFC3339)}
}

func (s *Store) init() error {
	if s == nil || s.db == nil {
		return errors.New("control store not initialized")
	}
	pragmas := []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA synchronous=NORMAL",
		"PRAGMA foreign_keys=ON",
		"PRAGMA busy_timeout=5000",
	}
	for _, stmt := range pragmas {
		if _, err := s.db.Exec(stmt); err != nil {
			return err
		}
	}
	for _, stmt := range schemaStatements {
		if _, err := s.db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

var schemaStatements = []string{
	`CREATE TABLE IF NOT EXISTS control_meta (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS flow_sessions (
		session_id TEXT PRIMARY KEY,
		name TEXT NOT NULL DEFAULT '',
		total_rows INTEGER NOT NULL DEFAULT 0,
		nodes INTEGER NOT NULL DEFAULT 0,
		edges INTEGER NOT NULL DEFAULT 0,
		standard_cache_path TEXT NOT NULL DEFAULT '',
		standard_cache_key TEXT NOT NULL DEFAULT '',
		analysis_table TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT 'created',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS flow_import_files (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		session_id TEXT NOT NULL,
		file_path TEXT NOT NULL,
		file_name TEXT NOT NULL DEFAULT '',
		file_size INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL,
		FOREIGN KEY(session_id) REFERENCES flow_sessions(session_id) ON DELETE CASCADE
	)`,
	`CREATE INDEX IF NOT EXISTS idx_flow_import_files_session ON flow_import_files(session_id)`,
	`CREATE TABLE IF NOT EXISTS flow_field_values (
		session_id TEXT NOT NULL,
		column_name TEXT NOT NULL,
		value TEXT NOT NULL,
		count INTEGER NOT NULL DEFAULT 0,
		updated_at TEXT NOT NULL,
		PRIMARY KEY(session_id, column_name, value)
	)`,
	`CREATE INDEX IF NOT EXISTS idx_flow_field_values_lookup ON flow_field_values(session_id, column_name, value)`,
	`CREATE TABLE IF NOT EXISTS flow_query_cache (
		cache_key TEXT PRIMARY KEY,
		session_id TEXT NOT NULL,
		query_kind TEXT NOT NULL,
		payload_json TEXT NOT NULL,
		result_path TEXT NOT NULL DEFAULT '',
		row_count INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL,
		expires_at TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE INDEX IF NOT EXISTS idx_flow_query_cache_session ON flow_query_cache(session_id, query_kind)`,
}
