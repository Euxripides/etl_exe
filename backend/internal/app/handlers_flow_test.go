package app

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"etl-flow/internal/flow"

	"github.com/gin-gonic/gin"
)

func TestHandleFlowDirectionCheckUsesCachedColumnValues(t *testing.T) {
	gin.SetMode(gin.TestMode)

	sessionID := "cached-direction-values"
	h := &Handler{
		store: &SessionStore{sessions: map[string]*FlowSession{
			sessionID: {
				ID:        sessionID,
				FilePaths: []string{filepath.Join(t.TempDir(), "missing.xlsx")},
				ColumnValues: map[string][]string{
					"收付标志": {"进", "出", "未知方向"},
				},
			},
		}},
		directionStore: flow.NewDirectionStore(filepath.Join(t.TempDir(), "direction_aliases.json")),
	}

	router := gin.New()
	router.POST("/direction-check", h.HandleFlowDirectionCheck)

	body := bytes.NewBufferString(`{"session_id":"cached-direction-values","column":"收付标志"}`)
	req := httptest.NewRequest(http.MethodPost, "/direction-check", body)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}

	var payload struct {
		UnknownValues []string `json:"unknown_values"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got, want := payload.UnknownValues, []string{"未知方向"}; len(got) != len(want) || got[0] != want[0] {
		t.Fatalf("unknown_values = %#v, want %#v", got, want)
	}
}

func TestHandleFlowValuesPrefersCachedColumnValues(t *testing.T) {
	gin.SetMode(gin.TestMode)

	sessionID := "cached-column-values"
	h := &Handler{
		store: &SessionStore{sessions: map[string]*FlowSession{
			sessionID: {
				ID: sessionID,
				RawRows: []flow.RawRow{
					{"交易方户名": "样本值"},
				},
				ColumnValues: map[string][]string{
					"交易方户名": {"完整值A", "完整值B"},
				},
			},
		}},
	}

	router := gin.New()
	router.POST("/values", h.HandleFlowValues)

	body := bytes.NewBufferString(`{"session_id":"cached-column-values","column":"交易方户名","limit":300}`)
	req := httptest.NewRequest(http.MethodPost, "/values", body)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}

	var payload struct {
		Values []string `json:"values"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got, want := payload.Values, []string{"完整值A", "完整值B"}; len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("values = %#v, want %#v", got, want)
	}
}

func TestHandleFlowValuesFallsBackToSampleRows(t *testing.T) {
	gin.SetMode(gin.TestMode)

	sessionID := "sample-fallback-values"
	h := &Handler{
		store: &SessionStore{sessions: map[string]*FlowSession{
			sessionID: {
				ID:        sessionID,
				FilePaths: []string{filepath.Join(t.TempDir(), "missing.csv")},
				RawRows: []flow.RawRow{
					{"交易方户名": "样本值"},
				},
			},
		}},
	}

	router := gin.New()
	router.POST("/values", h.HandleFlowValues)

	body := bytes.NewBufferString(`{"session_id":"sample-fallback-values","column":"交易方户名","limit":300}`)
	req := httptest.NewRequest(http.MethodPost, "/values", body)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	var payload struct {
		Values []string `json:"values"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got, want := payload.Values, []string{"样本值"}; len(got) != len(want) || got[0] != want[0] {
		t.Fatalf("values = %#v, want %#v", got, want)
	}
}

func TestHandleFlowValuesMatchesNormalizedColumnName(t *testing.T) {
	gin.SetMode(gin.TestMode)

	sessionID := "normalized-column-values"
	h := &Handler{
		store: &SessionStore{sessions: map[string]*FlowSession{
			sessionID: {
				ID: sessionID,
				RawRows: []flow.RawRow{
					{"\ufeff交易方户名 ": "样本值"},
				},
			},
		}},
	}

	router := gin.New()
	router.POST("/values", h.HandleFlowValues)

	body := bytes.NewBufferString(`{"session_id":"normalized-column-values","column":"交易方户名","limit":300}`)
	req := httptest.NewRequest(http.MethodPost, "/values", body)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	var payload struct {
		Values []string `json:"values"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got, want := payload.Values, []string{"样本值"}; len(got) != len(want) || got[0] != want[0] {
		t.Fatalf("values = %#v, want %#v", got, want)
	}
}

func TestCollectColumnValuesForColumnStopsAtMaxRows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "values.csv")
	if err := os.WriteFile(path, []byte("姓名\nA\nB\nC\n"), 0644); err != nil {
		t.Fatalf("write csv: %v", err)
	}

	values := collectColumnValuesForColumn([]string{path}, "姓名", "", 300, 2)

	if got, want := values, []string{"A", "B"}; len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("values = %#v, want %#v", got, want)
	}
}

func TestHandleFlowValuesDoesNotCacheSearchResultsAsFullColumn(t *testing.T) {
	gin.SetMode(gin.TestMode)

	path := filepath.Join(t.TempDir(), "values.csv")
	if err := os.WriteFile(path, []byte("姓名\nAlice\nBob\n"), 0644); err != nil {
		t.Fatalf("write csv: %v", err)
	}

	sessionID := "search-cache-values"
	fs := &FlowSession{ID: sessionID, FilePaths: []string{path}}
	h := &Handler{
		store: &SessionStore{sessions: map[string]*FlowSession{
			sessionID: fs,
		}},
	}

	router := gin.New()
	router.POST("/values", h.HandleFlowValues)

	body := bytes.NewBufferString(`{"session_id":"search-cache-values","column":"姓名","search":"Ali","limit":300}`)
	req := httptest.NewRequest(http.MethodPost, "/values", body)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if len(fs.ColumnValues) != 0 {
		t.Fatalf("search result should not populate full-column cache: %#v", fs.ColumnValues)
	}
}

func TestExtractEdgeDetailColumnsFollowsSourceOrder(t *testing.T) {
	rows := []map[string]interface{}{
		{
			"交易金额":    100.0,
			"交易方户名":   "张三",
			"交易对手账卡号": "6222",
			"流向源":     "张三",
			"流向目标":    "李四",
			"备注":      "测试",
		},
	}

	columns := extractEdgeDetailColumns(rows, []string{"交易方户名", "交易对手账卡号", "交易金额", "备注"})

	want := []string{"交易方户名", "交易对手账卡号", "交易金额", "备注", "流向源", "流向目标"}
	if len(columns) != len(want) {
		t.Fatalf("columns = %#v, want %#v", columns, want)
	}
	for i := range want {
		if columns[i] != want[i] {
			t.Fatalf("columns = %#v, want %#v", columns, want)
		}
	}
}
