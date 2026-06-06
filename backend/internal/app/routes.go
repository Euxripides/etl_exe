package app

import (
	"encoding/json"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"etl-flow/internal/analysis/duckdb"
	"etl-flow/internal/config"
	"etl-flow/internal/flow"
	"etl-flow/internal/license"
	"etl-flow/internal/storage/control"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/rs/zerolog"
)

type FlowSession struct {
	ID                string              `json:"id"`
	Files             []string            `json:"files"`
	FilePaths         []string            `json:"file_paths,omitempty"`
	Filename          string              `json:"filename"`
	Columns           []string            `json:"columns"`
	TotalRows         int                 `json:"rows"`
	Rows              []flow.StandardRow  `json:"-"`
	RawRows           []flow.RawRow       `json:"-"`
	ColumnValues      map[string][]string `json:"column_values,omitempty"`
	StandardCachePath string              `json:"standard_cache_path,omitempty"`
	StandardCacheKey  string              `json:"standard_cache_key,omitempty"`
	AnalysisTable     string              `json:"analysis_table,omitempty"`
	Mapping           []flow.FieldMapping `json:"mapping,omitempty"`
	CreatedAt         time.Time           `json:"created_at"`
	Nodes             int                 `json:"nodes,omitempty"`
	Edges             int                 `json:"edges,omitempty"`
	buildMu           sync.Mutex          `json:"-"`
	preloadMu         sync.RWMutex
	Preload           *FlowPreloadCache `json:"-"`
}

type SessionStore struct {
	mu          sync.RWMutex
	sessions    map[string]*FlowSession
	persistPath string
}

func NewSessionStore(persistPath string) *SessionStore {
	s := &SessionStore{
		sessions:    make(map[string]*FlowSession),
		persistPath: persistPath,
	}
	s.load()
	return s
}

func (s *SessionStore) load() {
	data, err := os.ReadFile(s.persistPath)
	if err != nil {
		return
	}
	var sessions map[string]*FlowSession
	if err := json.Unmarshal(data, &sessions); err != nil {
		return
	}
	s.sessions = sessions
	for _, fs := range s.sessions {
		fs.Rows = nil // Rows are not persisted
	}
}

func (s *SessionStore) save() {
	s.mu.RLock()
	data, err := json.Marshal(s.sessions)
	s.mu.RUnlock()
	if err != nil {
		return
	}
	os.MkdirAll(filepath.Dir(s.persistPath), 0755)
	os.WriteFile(s.persistPath, data, 0644)
}

func (s *SessionStore) Get(id string) (*FlowSession, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fs, ok := s.sessions[id]
	return fs, ok
}

func (s *SessionStore) Set(id string, fs *FlowSession) {
	s.mu.Lock()
	s.sessions[id] = fs
	s.mu.Unlock()
	s.save()
}

func (s *SessionStore) Delete(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, id)
	s.save()
}

func (s *SessionStore) List() []*FlowSession {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]*FlowSession, 0, len(s.sessions))
	for _, fs := range s.sessions {
		result = append(result, fs)
	}
	return result
}

type Handler struct {
	cfg            *config.Config
	ls             *license.Store
	lic            *license.LocalLicense
	licErr         error
	log            zerolog.Logger
	mapping        *flow.MappingStore
	store          *SessionStore
	directionStore *flow.DirectionStore
	controlStore   *control.Store
	analysisEngine *duckdb.Engine
	importProgress map[string]*ImportProgress
	importProgMu   sync.Mutex
}

func RegisterRoutes(r *gin.Engine, cfg *config.Config, ls *license.Store, lic *license.LocalLicense, licErr error, log zerolog.Logger, rootDir string) {
	controlStore, controlErr := control.Open(cfg.DataDir)
	if controlErr != nil {
		log.Warn().Err(controlErr).Msg("SQLite 控制面初始化失败")
	} else {
		log.Info().Str("path", controlStore.Path()).Msg("SQLite 控制面已初始化")
	}
	analysisEngine := duckdb.Open(rootDir, cfg.DataDir, cfg.Analytics)
	if status := analysisEngine.Status(); status.Available {
		log.Info().Str("path", status.ExePath).Str("database", status.Database).Str("version", status.Version).Msg("DuckDB 分析面已就绪")
	} else {
		log.Warn().Str("error", status.Error).Msg("DuckDB 分析面未就绪")
	}
	h := &Handler{
		cfg:            cfg,
		ls:             ls,
		lic:            lic,
		licErr:         licErr,
		log:            log,
		mapping:        flow.NewMappingStore(filepath.Join(cfg.DataDir, "mapping_rules.json")),
		store:          NewSessionStore(filepath.Join(cfg.DataDir, "sessions.json")),
		directionStore: flow.NewDirectionStore(filepath.Join(cfg.DataDir, "direction_aliases.json")),
		controlStore:   controlStore,
		analysisEngine: analysisEngine,
		importProgress: make(map[string]*ImportProgress),
	}

	if licErr != nil {
		log.Warn().Err(licErr).Msg("授权加载失败")
	} else if lic == nil {
		log.Warn().Msg("未激活，将使用限制模式")
	} else {
		status := ls.Status(lic)
		if !status.Licensed {
			log.Warn().Str("reason", status.Reason).Msg("授权不可用")
		} else {
			log.Info().Str("customer", status.Customer).Msg("授权正常")
		}
	}

	api := r.Group("/api")
	{
		api.GET("/health", h.Health)

		api.GET("/license/status", h.GetLicenseStatus)
		api.POST("/license/activate", h.ActivateLicense)
		api.POST("/license/import-activation", h.ImportActivationFile)

		api.GET("/flow/import-progress/:sessionId", h.HandleFlowImportProgress)

		protected := api.Group("")
		protected.Use(h.LicenseRequired())
		{
			protected.POST("/files/upload", h.UploadFile)
			protected.POST("/files/import", h.ImportFile)
			protected.GET("/files/preview", h.GetPreview)

			protected.POST("/mapping/auto", h.AutoMapping)
			protected.POST("/mapping/confirm", h.ConfirmMapping)
			protected.GET("/mapping/rules", h.GetMappingRules)
			protected.POST("/mapping/rules", h.SaveMappingRule)

			protected.POST("/graph/build", h.BuildGraph)
			protected.POST("/graph/filter", h.FilterGraph)

			protected.GET("/export/csv", h.ExportCSV)
			protected.GET("/export/graph", h.ExportGraphCSV)

			protected.GET("/summary", h.GetSummary)
			protected.GET("/subject/search", h.SearchSubject)

			// Flow-specific routes
			protected.POST("/flow/import", h.HandleFlowImport)
			protected.POST("/flow/import-paths", h.HandleFlowImportPaths)
			protected.POST("/flow/build", h.HandleFlowBuild)
			protected.POST("/flow/edge-detail/imported", h.HandleFlowEdgeDetail)
			protected.GET("/flow/edge-detail", h.HandleFlowEdgeDetailGet)
			protected.POST("/flow/values", h.HandleFlowValues)
			protected.POST("/flow/direction-rules", h.HandleFlowDirectionRules)
			protected.POST("/flow/direction-check", h.HandleFlowDirectionCheck)
			protected.POST("/flow/mapping-rules", h.HandleFlowMappingRules)

			protected.GET("/flow/history", h.HandleFlowHistoryList)
			protected.GET("/flow/history/:jobId", h.HandleFlowHistoryJob)
			protected.POST("/license/deactivate", h.DeactivateLicense)
		}
	}
}

func (h *Handler) Health(c *gin.Context) {
	resp := gin.H{"status": "ok"}
	if h.controlStore != nil {
		resp["control_plane"] = h.controlStore.Status()
	} else {
		resp["control_plane"] = control.Status{OK: false, Error: "control store not initialized"}
	}
	if h.analysisEngine != nil {
		resp["analysis_plane"] = h.analysisEngine.Status()
	} else {
		resp["analysis_plane"] = duckdb.Status{Available: false, Mode: "duckdb-cli", Error: "analysis engine not initialized"}
	}
	c.JSON(http.StatusOK, resp)
}

func (h *Handler) GetLicenseStatus(c *gin.Context) {
	status := h.ls.Status(h.lic)
	c.JSON(http.StatusOK, status)
}

func (h *Handler) ActivateLicense(c *gin.Context) {
	var req license.ActivationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, license.ActivateResponse{OK: false, Message: "请求格式错误"})
		return
	}

	actCode, err := license.ParseActivationCode(req.ActivationCode)
	if err != nil {
		c.JSON(http.StatusBadRequest, license.ActivateResponse{OK: false, Message: license.ErrInvalidFormat.Message})
		return
	}

	newLic, err := h.ls.Activate(actCode)
	if err != nil {
		if err == license.ErrAlreadyActivated {
			status := h.ls.Status(h.lic)
			if status.Licensed {
				c.JSON(http.StatusOK, license.ActivateResponse{OK: true, Message: "激活成功"})
				return
			}
		}
		if licErr, ok := err.(*license.LicenseError); ok {
			c.JSON(http.StatusBadRequest, license.ActivateResponse{OK: false, Message: licErr.Message})
		} else {
			c.JSON(http.StatusBadRequest, license.ActivateResponse{OK: false, Message: err.Error()})
		}
		return
	}

	h.lic = newLic
	h.licErr = nil
	h.log.Info().Str("customer", newLic.Customer).Msg("激活成功")

	c.JSON(http.StatusOK, license.ActivateResponse{OK: true, Message: "激活成功"})
}

func (h *Handler) ImportActivationFile(c *gin.Context) {
	file, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "请选择激活文件"})
		return
	}

	f, err := file.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "无法读取激活文件"})
		return
	}
	defer f.Close()

	data, err := io.ReadAll(f)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "读取激活文件失败"})
		return
	}

	actCode, err := license.ParseActivationCode(string(data))
	if err != nil {
		var code license.ActivationCode
		if jsonErr := json.Unmarshal(data, &code); jsonErr != nil {
			c.JSON(http.StatusBadRequest, gin.H{"detail": license.ErrInvalidFormat.Message})
			return
		}
		actCode = &code
	}

	newLic, err := h.ls.Activate(actCode)
	if err != nil {
		if licErr, ok := err.(*license.LicenseError); ok {
			c.JSON(http.StatusBadRequest, gin.H{"detail": licErr.Message})
		} else {
			c.JSON(http.StatusBadRequest, gin.H{"detail": err.Error()})
		}
		return
	}

	h.lic = newLic
	h.licErr = nil
	h.log.Info().Str("customer", newLic.Customer).Msg("通过文件激活成功")

	c.JSON(http.StatusOK, gin.H{"ok": true, "message": "激活成功"})
}

func (h *Handler) DeactivateLicense(c *gin.Context) {
	var req struct {
		Confirm string `json:"confirm"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Confirm != "deactivate" {
		c.JSON(http.StatusBadRequest, gin.H{"ok": false, "detail": "请提交确认参数"})
		return
	}
	if err := h.ls.Delete(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"ok": false, "detail": "删除授权文件失败: " + err.Error()})
		return
	}
	h.lic = nil
	h.licErr = nil
	h.log.Info().Msg("授权已注销")
	c.JSON(http.StatusOK, gin.H{"ok": true, "message": "已注销"})
}

func (h *Handler) LicenseRequired() gin.HandlerFunc {
	return func(c *gin.Context) {
		if h.lic == nil {
			c.JSON(http.StatusForbidden, gin.H{
				"detail":         "当前设备未授权，请先激活",
				"reason":         "LICENSE_REQUIRED",
				"machineMatched": false,
			})
			c.Abort()
			return
		}
		status := h.ls.Status(h.lic)
		if !status.Licensed {
			c.JSON(http.StatusForbidden, gin.H{
				"detail":         "授权不可用: " + status.Reason,
				"reason":         status.Reason,
				"machineMatched": status.MachineMatched,
			})
			c.Abort()
			return
		}
		c.Next()
	}
}

func (h *Handler) UploadFile(c *gin.Context) {
	file, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "请选择文件"})
		return
	}

	sessionID := uuid.New().String()
	savePath := filepath.Join(h.cfg.DataDir, "uploads", sessionID, file.Filename)
	if err := c.SaveUploadedFile(file, savePath); err != nil {
		h.log.Error().Err(err).Msg("保存上传文件失败")
		c.JSON(http.StatusInternalServerError, gin.H{"detail": "保存文件失败"})
		return
	}

	session := &FlowSession{
		ID:        sessionID,
		Filename:  file.Filename,
		FilePaths: []string{savePath},
		CreatedAt: time.Now(),
	}

	h.store.Set(sessionID, session)

	c.JSON(http.StatusOK, gin.H{
		"session_id": sessionID,
		"filename":   file.Filename,
		"size":       file.Size,
	})
}

func (h *Handler) ImportFile(c *gin.Context) {
	var req struct {
		SessionID string `json:"session_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.SessionID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "缺少session_id"})
		return
	}

	session, ok := h.store.Get(req.SessionID)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"detail": "会话不存在"})
		return
	}

	var rows []flow.RawRow
	if len(session.FilePaths) > 0 {
		var err error
		rows, _, err = flow.ReadFile(session.FilePaths[0])
		if err != nil {
			h.log.Error().Err(err).Msg("读取文件失败")
			c.JSON(http.StatusBadRequest, gin.H{"detail": err.Error()})
			return
		}
	}

	if len(rows) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "文件无有效数据"})
		return
	}

	var columns []string
	for col := range rows[0] {
		columns = append(columns, col)
	}

	session.Columns = columns
	session.Rows = nil
	h.store.Set(session.ID, session)

	mapping := flow.AutoMapping(columns)

	_, savedMapping := h.mapping.FindForColumns(columns)
	if savedMapping != nil {
		mapping = savedMapping
	}

	result := &flow.ImportResult{
		SessionID:   session.ID,
		TotalRows:   len(rows),
		SuccessRows: 0,
		FailedRows:  0,
		Columns:     columns,
		Preview:     rows[:int(math.Min(float64(len(rows)), 100))],
		FlowGraph:   nil,
	}

	if flow.MustHaveRequired(mapping) {
		success, failed, standardRows := h.standardizeRows(rows, mapping, session.Filename)
		result.SuccessRows = success
		result.FailedRows = failed
		session.Rows = standardRows
		session.Mapping = mapping
		h.store.Set(session.ID, session)

		if len(standardRows) > 0 {
			result.FlowGraph = flow.BuildFlowGraph(standardRows, h.cfg.MaxEdges)
			session.Nodes = len(result.FlowGraph.Nodes)
			session.Edges = len(result.FlowGraph.Edges)
		}
	}

	c.JSON(http.StatusOK, result)
}

func (h *Handler) AutoMapping(c *gin.Context) {
	var req struct {
		Columns []string `json:"columns"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "请求格式错误"})
		return
	}

	mapping := flow.AutoMapping(req.Columns)
	c.JSON(http.StatusOK, gin.H{"mapping": mapping})
}

func (h *Handler) ConfirmMapping(c *gin.Context) {
	var req struct {
		SessionID string              `json:"session_id"`
		Mapping   []flow.FieldMapping `json:"mapping"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "请求格式错误"})
		return
	}

	session, ok := h.store.Get(req.SessionID)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"detail": "会话不存在"})
		return
	}

	if !flow.MustHaveRequired(req.Mapping) {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "映射缺少必填字段（交易时间、交易金额、收支方向）"})
		return
	}

	if len(session.Rows) == 0 && len(session.FilePaths) > 0 && (session.TotalRows == 0 || session.TotalRows > maxSessionRowsInMemory) {
		payload := map[string]interface{}{"max_edges": float64(h.cfg.MaxEdges)}
		buildResult, warnings := h.buildFlowFromSession(session, req.Mapping, payload)
		if warnings != nil {
			c.JSON(http.StatusBadRequest, gin.H{"detail": "数据格式不标准"})
			return
		}
		session.Rows = buildResult.CacheRows
		session.Mapping = req.Mapping
		session.Nodes = len(buildResult.Graph.Nodes)
		session.Edges = len(buildResult.Graph.Edges)
		if session.TotalRows == 0 {
			session.TotalRows = buildResult.Rows
		}
		h.store.Set(session.ID, session)
		c.JSON(http.StatusOK, &flow.ImportResult{
			SessionID:   session.ID,
			TotalRows:   maxInt(session.TotalRows, buildResult.Rows),
			SuccessRows: buildResult.Rows,
			FailedRows:  0,
			Columns:     session.Columns,
			Preview:     buildResult.Preview,
			FlowGraph:   buildResult.Graph,
		})
		return
	}

	var rows []flow.RawRow
	if len(session.FilePaths) > 0 {
		var err error
		rows, _, err = flow.ReadFile(session.FilePaths[0])
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"detail": err.Error()})
			return
		}
	}

	success, failed, standardRows := h.standardizeRows(rows, req.Mapping, session.Filename)
	session.Rows = standardRows
	session.Mapping = req.Mapping
	h.store.Set(session.ID, session)

	result := &flow.ImportResult{
		SessionID:   session.ID,
		TotalRows:   len(rows),
		SuccessRows: success,
		FailedRows:  failed,
		Columns:     session.Columns,
		Preview:     rows[:int(math.Min(float64(len(rows)), 100))],
	}

	if len(standardRows) > 0 {
		result.FlowGraph = flow.BuildFlowGraph(standardRows, h.cfg.MaxEdges)
	}

	c.JSON(http.StatusOK, result)
}

func (h *Handler) GetPreview(c *gin.Context) {
	sessionID := c.Query("session_id")
	offset := 0
	limit := 100

	session, ok := h.store.Get(sessionID)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"detail": "会话不存在"})
		return
	}

	preview, total := flow.BuildPreview(session.Rows, offset, limit)
	c.JSON(http.StatusOK, gin.H{
		"rows":   preview,
		"total":  total,
		"offset": offset,
		"limit":  limit,
	})
}

func (h *Handler) GetMappingRules(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"rules": h.mapping.Rules})
}

func (h *Handler) SaveMappingRule(c *gin.Context) {
	var req struct {
		Name    string              `json:"name"`
		Columns []string            `json:"columns"`
		Mapping []flow.FieldMapping `json:"mapping"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "请求格式错误"})
		return
	}

	sig := flow.ColumnSignature(req.Columns)
	if err := h.mapping.AddRule(req.Name, sig, req.Mapping); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) BuildGraph(c *gin.Context) {
	var req struct {
		SessionID string `json:"session_id"`
		MaxEdges  int    `json:"max_edges"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "请求格式错误"})
		return
	}

	session, ok := h.store.Get(req.SessionID)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"detail": "会话不存在"})
		return
	}

	maxEdges := h.cfg.MaxEdges
	if req.MaxEdges > 0 {
		maxEdges = req.MaxEdges
	}

	if len(session.Rows) == 0 && len(session.FilePaths) > 0 {
		payload := map[string]interface{}{"max_edges": float64(maxEdges)}
		buildResult, warnings := h.buildFlowFromSession(session, session.Mapping, payload)
		if warnings != nil {
			c.JSON(http.StatusBadRequest, gin.H{"detail": "数据格式不标准"})
			return
		}
		graph := buildResult.Graph
		c.JSON(http.StatusOK, graph)
		return
	}

	graph := flow.BuildFlowGraph(session.Rows, maxEdges)
	c.JSON(http.StatusOK, graph)
}

func (h *Handler) FilterGraph(c *gin.Context) {
	var req struct {
		SessionID string          `json:"session_id"`
		Filter    flow.FlowFilter `json:"filter"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "请求格式错误"})
		return
	}

	session, ok := h.store.Get(req.SessionID)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"detail": "会话不存在"})
		return
	}

	if len(session.Rows) == 0 && len(session.FilePaths) > 0 {
		payload := legacyPayloadFromFilter(req.Filter)
		payload["max_edges"] = float64(h.cfg.MaxEdges)
		buildResult, warnings := h.buildFlowFromSession(session, session.Mapping, payload)
		if warnings != nil {
			c.JSON(http.StatusBadRequest, gin.H{"detail": "数据格式不标准"})
			return
		}
		c.JSON(http.StatusOK, buildResult.Graph)
		return
	}

	filtered := flow.ApplyFilter(session.Rows, req.Filter)
	graph := flow.BuildFlowGraph(filtered, h.cfg.MaxEdges)
	c.JSON(http.StatusOK, graph)
}

func (h *Handler) ExportCSV(c *gin.Context) {
	sessionID := c.Query("session_id")
	session, ok := h.store.Get(sessionID)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"detail": "会话不存在"})
		return
	}

	exportPath := filepath.Join(h.cfg.DataDir, "exports", sessionID+"_export.csv")
	var err error
	if len(session.Rows) == 0 && len(session.FilePaths) > 0 {
		err = h.exportSessionRowsCSV(session, session.Mapping, exportPath)
	} else {
		err = flow.ExportToCSV(session.Rows, exportPath)
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}

	c.FileAttachment(exportPath, session.Filename+"_标准化.csv")
}

func (h *Handler) ExportGraphCSV(c *gin.Context) {
	sessionID := c.Query("session_id")
	session, ok := h.store.Get(sessionID)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"detail": "会话不存在"})
		return
	}

	var graph *flow.FlowGraph
	if len(session.Rows) == 0 && len(session.FilePaths) > 0 {
		buildResult, warnings := h.buildFlowFromSession(session, session.Mapping, map[string]interface{}{"max_edges": float64(h.cfg.MaxEdges)})
		if warnings != nil {
			c.JSON(http.StatusBadRequest, gin.H{"detail": "数据格式不标准"})
			return
		}
		graph = buildResult.Graph
	} else {
		graph = flow.BuildFlowGraph(session.Rows, h.cfg.MaxEdges)
	}
	exportPath := filepath.Join(h.cfg.DataDir, "exports", sessionID+"_graph.csv")
	if err := flow.ExportFlowGraphToCSV(graph, exportPath); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}

	c.FileAttachment(exportPath, session.Filename+"_资金流向.csv")
}

func (h *Handler) GetSummary(c *gin.Context) {
	sessionID := c.Query("session_id")
	session, ok := h.store.Get(sessionID)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"detail": "会话不存在"})
		return
	}

	var summary flow.Summary
	if len(session.Rows) == 0 && len(session.FilePaths) > 0 {
		buildResult, warnings := h.buildFlowFromSession(session, session.Mapping, nil)
		if warnings != nil {
			c.JSON(http.StatusBadRequest, gin.H{"detail": "数据格式不标准"})
			return
		}
		summary = buildResult.Summary
	} else {
		summary = flow.BuildSummary(session.Rows)
	}
	c.JSON(http.StatusOK, summary)
}

func (h *Handler) SearchSubject(c *gin.Context) {
	sessionID := c.Query("session_id")
	q := c.Query("q")

	session, ok := h.store.Get(sessionID)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"detail": "会话不存在"})
		return
	}

	subjectSet := make(map[string]bool)
	collect := func(row flow.StandardRow) {
		if q == "" || strings.Contains(row.PayerName, q) || strings.Contains(row.PayerAccount, q) {
			if row.PayerName != "" {
				subjectSet[row.PayerName] = true
			}
			if row.PayerAccount != "" {
				subjectSet[row.PayerAccount] = true
			}
		}
		if q == "" || strings.Contains(row.PayeeName, q) || strings.Contains(row.PayeeAccount, q) {
			if row.PayeeName != "" {
				subjectSet[row.PayeeName] = true
			}
			if row.PayeeAccount != "" {
				subjectSet[row.PayeeAccount] = true
			}
		}
	}
	if len(session.Rows) == 0 && len(session.FilePaths) > 0 {
		h.streamStandardRows(session, session.Mapping, false, collect)
	} else {
		for _, row := range session.Rows {
			collect(row)
		}
	}

	var subjects []string
	for s := range subjectSet {
		subjects = append(subjects, s)
	}

	c.JSON(http.StatusOK, gin.H{"subjects": subjects})
}

// ========== GET /api/flow/history ==========

func (h *Handler) HandleFlowHistoryList(c *gin.Context) {
	sessions := h.store.List()
	items := make([]gin.H, 0, len(sessions))
	for _, fs := range sessions {
		items = append(items, gin.H{
			"job_id":     fs.ID,
			"name":       coalesce(fs.Filename, strings.Join(fs.Files, ", ")),
			"rows":       fs.TotalRows,
			"nodes":      fs.Nodes,
			"edges":      fs.Edges,
			"file_paths": fs.FilePaths,
			"created_at": fs.CreatedAt.Format(time.RFC3339),
			"updated_at": fs.CreatedAt.Unix(),
		})
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "items": items})
}

// ========== GET /api/flow/history/:jobId ==========

func (h *Handler) HandleFlowHistoryJob(c *gin.Context) {
	jobID := c.Param("jobId")
	session, ok := h.store.Get(jobID)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"detail": "历史任务不存在"})
		return
	}

	result := gin.H{
		"job_id":     session.ID,
		"session_id": session.ID,
		"name":       coalesce(session.Filename, strings.Join(session.Files, ", ")),
		"files":      session.Files,
		"file_paths": session.FilePaths,
		"rows":       session.TotalRows,
		"columns":    session.Columns,
		"sample":     session.RawRows,
		"created_at": session.CreatedAt.Format(time.RFC3339),
	}

	if len(session.Mapping) > 0 {
		result["mapping"] = session.Mapping
		result["mapping_rule"] = gin.H{
			"signature": flow.ColumnSignature(session.Columns),
			"mapping":   session.Mapping,
		}
	}

	if len(session.Rows) > 0 {
		graph := flow.BuildFlowGraph(session.Rows, h.cfg.MaxEdges)
		result["flow_graph"] = graph
		result["rows"] = len(session.Rows)
		result["nodes"] = graph.Nodes
		if graph.Nodes != nil {
			result["node_count"] = len(graph.Nodes)
		}
		result["edges"] = graph.Edges
		if graph.Edges != nil {
			result["edge_count"] = len(graph.Edges)
		}
	}

	c.JSON(http.StatusOK, result)
}

// ========== GET /api/flow/edge-detail ==========

func (h *Handler) HandleFlowEdgeDetailGet(c *gin.Context) {
	jobID := c.Query("job_id")
	source := c.Query("source")
	target := c.Query("target")
	limitStr := c.Query("limit")

	if jobID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "缺少job_id"})
		return
	}

	session, ok := h.store.Get(jobID)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"detail": "会话不存在"})
		return
	}

	limit := 10000
	if limitStr != "" {
		if n, err := parseInt(limitStr); err == nil && n > 0 && n <= 100000 {
			limit = n
		}
	}

	var result []map[string]interface{}
	for _, row := range session.Rows {
		srcID, tgtID := flowEndpoints(row)
		if srcID != source || tgtID != target {
			continue
		}
		m := make(map[string]interface{})
		m["交易时间"] = row.TransactionTime
		m["付款方户名"] = row.PayerName
		m["付款方账号"] = row.PayerAccount
		m["收款方户名"] = row.PayeeName
		m["收款方账号"] = row.PayeeAccount
		m["交易金额"] = flow.FormatAmount(row.Amount)
		m["收付标志"] = row.Direction
		m["摘要说明"] = row.Summary
		m["备注"] = row.Remark
		m["交易流水号"] = row.TransactionNo
		for k, v := range row.RawData {
			if _, ok := m[k]; !ok {
				m[k] = v
			}
		}
		m["流向源"] = srcID
		m["流向目标"] = tgtID
		result = append(result, m)
	}

	totalRows := len(result)
	returnedRows := totalRows
	truncated := false
	if limit > 0 && totalRows > limit {
		returnedRows = limit
		truncated = true
	}
	resultRows := result
	if truncated {
		resultRows = result[:returnedRows]
	}

	var totalAmount float64
	for _, r := range resultRows {
		if v, ok := r["交易金额"]; ok {
			if f, ok := v.(float64); ok {
				totalAmount += f
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"job_id":        jobID,
		"source":        source,
		"target":        target,
		"total_rows":    totalRows,
		"returned_rows": returnedRows,
		"amount":        totalAmount,
		"columns":       extractColumns(resultRows),
		"rows":          resultRows,
		"truncated":     truncated,
	})
}

func safeName(name string) string {
	return strings.NewReplacer("/", "_", "\\", "_", "..", "_").Replace(filepath.Base(name))
}

func coalesce(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func parseInt(s string) (int, error) {
	var n int
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, nil
		}
		n = n*10 + int(c-'0')
	}
	return n, nil
}

func (h *Handler) standardizeRows(rows []flow.RawRow, mapping []flow.FieldMapping, sourceFile string) (int, int, []flow.StandardRow) {
	var success, failed int
	var standardRows []flow.StandardRow

	for _, raw := range rows {
		row, err := flow.StandardizeRow(raw, mapping, sourceFile)
		if err != nil {
			failed++
			continue
		}
		success++
		standardRows = append(standardRows, row)
	}

	return success, failed, standardRows
}
