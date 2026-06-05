package app

import (
	"os"
	"path/filepath"
	"testing"

	"etl-flow/internal/flow"
)

func TestBuildFlowFromLargeFileSessionDoesNotCacheRows(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "flow.csv")
	data := "交易时间,付款方,付款账号,收款方,收款账号,金额,方向\n" +
		"2024-01-01 10:00:00,A,1001,B,2001,10.00,出\n" +
		"2024-01-02 10:00:00,B,2001,A,1001,5.00,进\n"
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatalf("write csv: %v", err)
	}

	h := &Handler{
		directionStore: flow.NewDirectionStore(filepath.Join(dir, "direction_aliases.json")),
	}
	fs := &FlowSession{
		ID:        "large-file",
		FilePaths: []string{path},
		Columns:   []string{"交易时间", "付款方", "付款账号", "收款方", "收款账号", "金额", "方向"},
		TotalRows: maxSessionRowsInMemory + 1,
	}
	mapping := []flow.FieldMapping{
		{SourceColumn: "交易时间", TargetField: "交易时间"},
		{SourceColumn: "付款方", TargetField: "付款方户名"},
		{SourceColumn: "付款账号", TargetField: "付款方账号"},
		{SourceColumn: "收款方", TargetField: "收款方户名"},
		{SourceColumn: "收款账号", TargetField: "收款方账号"},
		{SourceColumn: "金额", TargetField: "交易金额"},
		{SourceColumn: "方向", TargetField: "收支方向"},
	}

	result, warnings := h.buildFlowFromSession(fs, mapping, map[string]interface{}{"max_edges": float64(600)})
	if warnings != nil {
		t.Fatalf("warnings = %#v", warnings)
	}
	if result.Rows != 2 {
		t.Fatalf("Rows = %d, want 2", result.Rows)
	}
	if len(result.Graph.Edges) != 1 {
		t.Fatalf("edges = %d, want 1", len(result.Graph.Edges))
	}
	if result.Graph.Edges[0].TxCount != 2 {
		t.Fatalf("edge tx_count = %d, want 2", result.Graph.Edges[0].TxCount)
	}
	if len(result.Preview) != 2 {
		t.Fatalf("preview = %d, want 2", len(result.Preview))
	}
	if len(result.CacheRows) != 0 {
		t.Fatalf("CacheRows length = %d, want 0 for large sessions", len(result.CacheRows))
	}
}
