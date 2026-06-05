package duckdb

import (
	"strings"
	"testing"

	"etl-flow/internal/config"
)

func TestOpenReportsMissingDuckDBExecutable(t *testing.T) {
	engine := Open(t.TempDir(), t.TempDir(), config.AnalyticsConfig{DuckDBPath: "missing-duckdb.exe"})
	status := engine.Status()
	if status.Available {
		t.Fatal("Status().Available = true, want false")
	}
	if !strings.Contains(status.Error, "duckdb.exe not found") {
		t.Fatalf("Status().Error = %q, want missing duckdb message", status.Error)
	}
}
