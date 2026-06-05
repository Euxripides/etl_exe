package duckdb

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"etl-flow/internal/config"
)

type Engine struct {
	exePath string
	dbPath  string
	version string
	errText string
}

type Status struct {
	Available bool   `json:"available"`
	Mode      string `json:"mode"`
	ExePath   string `json:"exe_path,omitempty"`
	Database  string `json:"database,omitempty"`
	Version   string `json:"version,omitempty"`
	Error     string `json:"error,omitempty"`
}

func Open(rootDir, dataDir string, cfg config.AnalyticsConfig) *Engine {
	dbPath := resolveDatabasePath(dataDir, cfg.DuckDBDatabase)
	engine := &Engine{dbPath: dbPath}
	exePath, err := resolveExecutablePath(rootDir, cfg.DuckDBPath)
	if err != nil {
		engine.errText = err.Error()
		return engine
	}
	engine.exePath = exePath
	version, err := readVersion(exePath)
	if err != nil {
		engine.errText = err.Error()
		return engine
	}
	engine.version = version
	return engine
}

func (e *Engine) Status() Status {
	if e == nil {
		return Status{Available: false, Mode: "duckdb-cli", Error: "analysis engine not initialized"}
	}
	status := Status{
		Available: e.errText == "",
		Mode:      "duckdb-cli",
		ExePath:   e.exePath,
		Database:  e.dbPath,
		Version:   e.version,
	}
	if e.errText != "" {
		status.Error = e.errText
	}
	return status
}

func (e *Engine) Available() bool {
	return e != nil && e.errText == "" && e.exePath != "" && e.dbPath != ""
}

func (e *Engine) ExecSQL(ctx context.Context, sqlText string) ([]byte, error) {
	if !e.Available() {
		return nil, errors.New("duckdb analysis engine is not available")
	}
	if err := os.MkdirAll(filepath.Dir(e.dbPath), 0755); err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, e.exePath, e.dbPath, "-c", sqlText)
	return cmd.CombinedOutput()
}

func resolveExecutablePath(rootDir, configured string) (string, error) {
	var candidates []string
	add := func(path string) {
		path = strings.TrimSpace(path)
		if path == "" {
			return
		}
		if filepath.IsAbs(path) {
			candidates = append(candidates, path)
			return
		}
		candidates = append(candidates, filepath.Join(rootDir, path))
	}
	add(configured)
	add("tools/duckdb/duckdb.exe")
	add("duckdb.exe")
	for _, candidate := range candidates {
		info, err := os.Stat(candidate)
		if err == nil && !info.IsDir() {
			return candidate, nil
		}
	}
	return "", errors.New("duckdb.exe not found; place it under tools/duckdb for offline analysis")
}

func resolveDatabasePath(dataDir, configured string) string {
	if strings.TrimSpace(configured) != "" {
		if filepath.IsAbs(configured) {
			return configured
		}
		return filepath.Join(dataDir, configured)
	}
	return filepath.Join(dataDir, "analysis", "flow.duckdb")
}

func readVersion(exePath string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, exePath, "--version").CombinedOutput()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}
