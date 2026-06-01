package app

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
