package app

import (
	"encoding/json"
	"io"
	"math"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"etl-flow/internal/config"
	"etl-flow/internal/flow"
	"etl-flow/internal/license"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/rs/zerolog"
)

type Handler struct {
	cfg       *config.Config
	ls        *license.Store
	lic       *license.LocalLicense
	licErr    error
	log       zerolog.Logger
	mapping   *flow.MappingStore
	sessions  map[string]*flow.ImportSession
}

func RegisterRoutes(r *gin.Engine, cfg *config.Config, ls *license.Store, lic *license.LocalLicense, licErr error, log zerolog.Logger) {
	h := &Handler{
		cfg:      cfg,
		ls:       ls,
		lic:      lic,
		licErr:   licErr,
		log:      log,
		mapping:  flow.NewMappingStore(filepath.Join(cfg.DataDir, "mapping_rules.json")),
		sessions: make(map[string]*flow.ImportSession),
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
		}
	}
}

func (h *Handler) Health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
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

func (h *Handler) LicenseRequired() gin.HandlerFunc {
	return func(c *gin.Context) {
		if h.lic == nil {
			c.JSON(http.StatusForbidden, gin.H{"detail": "当前设备未授权，请先激活"})
			c.Abort()
			return
		}
		status := h.ls.Status(h.lic)
		if !status.Licensed {
			c.JSON(http.StatusForbidden, gin.H{"detail": "授权不可用: " + status.Reason})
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

	session := &flow.ImportSession{
		ID:        sessionID,
		Filename:  file.Filename,
		Filepath:  savePath,
		CreatedAt: time.Now(),
	}

	h.sessions[sessionID] = session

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

	session, ok := h.sessions[req.SessionID]
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"detail": "会话不存在"})
		return
	}

	rows, errs, err := flow.ReadFile(session.Filepath)
	if err != nil {
		h.log.Error().Err(err).Msg("读取文件失败")
		c.JSON(http.StatusBadRequest, gin.H{"detail": err.Error()})
		return
	}

	if len(rows) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "文件无有效数据"})
		return
	}

	// Get headers
	var columns []string
	for col := range rows[0] {
		columns = append(columns, col)
	}

	session.Columns = columns
	session.Rows = nil // rows not yet standardized

	// Auto-mapping
	mapping := flow.AutoMapping(columns)

	// Check signature for saved rules
	sig := flow.ColumnSignature(columns)
	savedMapping := h.mapping.FindBySignature(sig)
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

	// If mapping has required fields, auto-import
	if flow.MustHaveRequired(mapping) {
		success, failed, standardRows := h.standardizeRows(rows, mapping, session.Filename)
		result.SuccessRows = success
		result.FailedRows = failed
		session.Rows = standardRows
		session.Mapping = mapping

		if len(standardRows) > 0 {
			result.FlowGraph = flow.BuildFlowGraph(standardRows, h.cfg.MaxEdges)
		}

		var errorMsgs []string
		for _, e := range errs {
			errorMsgs = append(errorMsgs, e.Error())
		}
		result.Errors = errorMsgs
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
		SessionID string            `json:"session_id"`
		Mapping   []flow.FieldMapping `json:"mapping"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "请求格式错误"})
		return
	}

	session, ok := h.sessions[req.SessionID]
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"detail": "会话不存在"})
		return
	}

	if !flow.MustHaveRequired(req.Mapping) {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "映射缺少必填字段（交易时间、交易金额、收支方向）"})
		return
	}

	// Read raw rows again
	rows, _, err := flow.ReadFile(session.Filepath)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"detail": err.Error()})
		return
	}

	success, failed, standardRows := h.standardizeRows(rows, req.Mapping, session.Filename)
	session.Rows = standardRows
	session.Mapping = req.Mapping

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

	session, ok := h.sessions[sessionID]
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
		Name    string            `json:"name"`
		Columns []string          `json:"columns"`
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

	session, ok := h.sessions[req.SessionID]
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"detail": "会话不存在"})
		return
	}

	maxEdges := h.cfg.MaxEdges
	if req.MaxEdges > 0 {
		maxEdges = req.MaxEdges
	}

	graph := flow.BuildFlowGraph(session.Rows, maxEdges)
	c.JSON(http.StatusOK, graph)
}

func (h *Handler) FilterGraph(c *gin.Context) {
	var req struct {
		SessionID string        `json:"session_id"`
		Filter    flow.FlowFilter `json:"filter"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "请求格式错误"})
		return
	}

	session, ok := h.sessions[req.SessionID]
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"detail": "会话不存在"})
		return
	}

	filtered := flow.ApplyFilter(session.Rows, req.Filter)
	graph := flow.BuildFlowGraph(filtered, h.cfg.MaxEdges)
	c.JSON(http.StatusOK, graph)
}

func (h *Handler) ExportCSV(c *gin.Context) {
	sessionID := c.Query("session_id")
	session, ok := h.sessions[sessionID]
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"detail": "会话不存在"})
		return
	}

	exportPath := filepath.Join(h.cfg.DataDir, "exports", sessionID+"_export.csv")
	if err := flow.ExportToCSV(session.Rows, exportPath); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}

	c.FileAttachment(exportPath, session.Filename+"_标准化.csv")
}

func (h *Handler) ExportGraphCSV(c *gin.Context) {
	sessionID := c.Query("session_id")
	session, ok := h.sessions[sessionID]
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"detail": "会话不存在"})
		return
	}

	graph := flow.BuildFlowGraph(session.Rows, h.cfg.MaxEdges)
	exportPath := filepath.Join(h.cfg.DataDir, "exports", sessionID+"_graph.csv")
	if err := flow.ExportFlowGraphToCSV(graph, exportPath); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}

	c.FileAttachment(exportPath, session.Filename+"_资金流向.csv")
}

func (h *Handler) GetSummary(c *gin.Context) {
	sessionID := c.Query("session_id")
	session, ok := h.sessions[sessionID]
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"detail": "会话不存在"})
		return
	}

	summary := flow.BuildSummary(session.Rows)
	c.JSON(http.StatusOK, summary)
}

func (h *Handler) SearchSubject(c *gin.Context) {
	sessionID := c.Query("session_id")
	q := c.Query("q")

	session, ok := h.sessions[sessionID]
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"detail": "会话不存在"})
		return
	}

	subjectSet := make(map[string]bool)
	for _, row := range session.Rows {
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

	var subjects []string
	for s := range subjectSet {
		subjects = append(subjects, s)
	}

	c.JSON(http.StatusOK, gin.H{"subjects": subjects})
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
