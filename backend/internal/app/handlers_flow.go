package app

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"etl-flow/internal/flow"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// ========== POST /api/flow/import ==========

func (h *Handler) HandleFlowImport(c *gin.Context) {
	form, err := c.MultipartForm()
	if err != nil {
		c.JSON(400, gin.H{"detail": "请求格式错误: " + err.Error()})
		return
	}
	files := form.File["files"]
	if len(files) == 0 {
		c.JSON(400, gin.H{"detail": "请上传数据文件"})
		return
	}

	sessionID := uuid.New().String()[:12]
	sessionDir := filepath.Join(h.cfg.DataDir, "uploads", "flow_sessions", sessionID)

	var fileNames []string
	var filePaths []string
	for _, f := range files {
		path := filepath.Join(sessionDir, safeName(f.Filename))
		os.MkdirAll(filepath.Dir(path), 0755)
		if err := c.SaveUploadedFile(f, path); err != nil {
			continue
		}
		fileNames = append(fileNames, f.Filename)
		filePaths = append(filePaths, path)
	}

	var columns []string
	var totalRows int
	var sample []flow.RawRow
	for _, path := range filePaths {
		rows, _, err := flow.ReadFile(path)
		if err != nil || len(rows) == 0 {
			continue
		}
		totalRows += len(rows)
		if len(columns) == 0 && len(rows) > 0 {
			for col := range rows[0] {
				columns = append(columns, col)
			}
			sort.Strings(columns)
			sampleRows := rows
			if len(sampleRows) > 20 {
				sampleRows = sampleRows[:20]
			}
			sample = sampleRows
		}
	}

	if len(columns) > 0 {
		autoMapping := flow.AutoMapping(columns)
		if flow.MustHaveRequired(autoMapping) {
			warnings := h.validateImportFiles(filePaths, autoMapping)
			if warnings != nil {
				os.RemoveAll(sessionDir)
				parts := buildFormatErrorParts(warnings)
				msg := "数据格式不标准，共有 " + itoa(warnings.RowsRead-warnings.RowsValid) + " / " + itoa(warnings.RowsRead) + " 条数据存在问题：" + strings.Join(parts, "；") + "。请修正数据后重新导入。"
				if warnings.RowsValid == 0 {
					msg = "所有 " + itoa(warnings.RowsRead) + " 条数据格式均不正确，无法导入：" + strings.Join(parts, "；") + "。请修正数据后重新导入。"
				}
				c.JSON(400, gin.H{
					"detail": map[string]interface{}{
						"code":    "format_errors",
						"message": msg,
						"warnings": map[string]interface{}{
							"rows_read":   warnings.RowsRead,
							"rows_valid":  warnings.RowsValid,
							"invalid_dir": warnings.InvalidDir,
							"bad_time":    warnings.InvalidTime,
							"bad_amount":  warnings.InvalidAmt,
							"empty_dir":   warnings.EmptyDir,
							"empty_time":  warnings.EmptyTime,
							"empty_amt":   warnings.EmptyAmt,
						},
					},
				})
				return
			}
		}
	}

	h.store.Set(sessionID, &FlowSession{
		ID:        sessionID,
		Files:     fileNames,
		FilePaths: filePaths,
		Columns:   columns,
		TotalRows: totalRows,
		CreatedAt: time.Now(),
	})

	var mappingRule interface{}
	if len(columns) > 0 {
		sig := flow.ColumnSignature(columns)
		savedMapping := h.mapping.FindBySignature(sig)
		if savedMapping != nil {
			mappingRule = map[string]interface{}{
				"signature": sig,
				"mapping":   savedMapping,
			}
		}
	}

	c.JSON(200, gin.H{
		"session_id":   sessionID,
		"rows":         totalRows,
		"columns":      columns,
		"files":        fileNames,
		"sample":       sample,
		"mapping_rule": mappingRule,
	})
}

// ========== POST /api/flow/build ==========

func (h *Handler) HandleFlowBuild(c *gin.Context) {
	var payload map[string]interface{}
	if err := c.BindJSON(&payload); err != nil {
		c.JSON(400, gin.H{"detail": "无效的JSON请求"})
		return
	}

	sessionID, _ := payload["session_id"].(string)
	if sessionID == "" {
		c.JSON(400, gin.H{"detail": "缺少session_id"})
		return
	}

	fs, ok := h.store.Get(sessionID)
	if !ok {
		c.JSON(404, gin.H{"detail": "会话不存在"})
		return
	}

	mapping := buildFieldMapping(payload)

	allRows, formatWarnings := h.readAndStandardize(fs, mapping)

	if formatWarnings != nil {
		parts := buildFormatErrorParts(formatWarnings)
		c.JSON(400, gin.H{
			"detail": map[string]interface{}{
				"code":    "format_errors",
				"message": "数据格式不标准，共有 " + itoa(formatWarnings.RowsRead-formatWarnings.RowsValid) + " / " + itoa(formatWarnings.RowsRead) + " 条数据存在问题：" + strings.Join(parts, "；"),
				"warnings": map[string]interface{}{
					"rows_read":   formatWarnings.RowsRead,
					"rows_valid":  formatWarnings.RowsValid,
					"invalid_dir": formatWarnings.InvalidDir,
					"bad_time":    formatWarnings.InvalidTime,
					"bad_amount":  formatWarnings.InvalidAmt,
					"empty_dir":   formatWarnings.EmptyDir,
					"empty_time":  formatWarnings.EmptyTime,
					"empty_amt":   formatWarnings.EmptyAmt,
				},
			},
		})
		return
	}

	unknownDirs := checkUnknownDirections(allRows, h.directionStore)
	if len(unknownDirs) > 0 {
		c.JSON(400, gin.H{
			"detail": map[string]interface{}{
				"code":    "unknown_flow_directions",
				"message": "发现未知收付标志：" + strings.Join(unknownDirs, "、"),
				"values":  unknownDirs,
			},
		})
		return
	}

	filtered := applyFilterPayload(allRows, payload)

	preview, columns := previewRows(filtered, 200)

	summary := flow.BuildSummary(filtered)

	maxEdges := 600
	sourceFilters, _ := payload["source_filters"].([]interface{})
	targetFilters, _ := payload["target_filters"].([]interface{})
	detailFilters, _ := payload["detail_filters"].([]interface{})
	startDate, _ := payload["start_date"].(string)
	endDate, _ := payload["end_date"].(string)
	if me, ok := payload["max_edges"].(float64); ok && me > 0 {
		maxEdges = int(me)
	} else if hasFilter(sourceFilters) || hasFilter(targetFilters) || hasFilter(detailFilters) ||
		strings.TrimSpace(startDate) != "" || strings.TrimSpace(endDate) != "" {
		maxEdges = 5000
	}

	graph := flow.BuildFlowGraph(filtered, maxEdges)

	// Update session with build results for history
	fs.Rows = filtered
	fs.Nodes = 0
	fs.Edges = 0
	if graph.Nodes != nil {
		fs.Nodes = len(graph.Nodes)
	}
	if graph.Edges != nil {
		fs.Edges = len(graph.Edges)
	}
	h.store.Set(fs.ID, fs)

	resp := gin.H{
		"nodes":      graph.Nodes,
		"edges":      graph.Edges,
		"meta":       graph.Meta,
		"columns":    columns,
		"preview":    preview,
		"rows":       len(filtered),
		"session_id": sessionID,
		"summary":    summary,
	}
	if formatWarnings != nil {
		resp["format_warnings"] = formatWarnings
	}
	c.JSON(200, resp)
}

// ========== POST /api/flow/edge-detail/imported ==========

func (h *Handler) HandleFlowEdgeDetail(c *gin.Context) {
	var payload struct {
		SessionID         string        `json:"session_id"`
		SourceColumn      string        `json:"source_column"`
		TargetColumn      string        `json:"target_column"`
		AmountColumn      string        `json:"amount_column"`
		TimeColumn        string        `json:"time_column"`
		DirectionColumn   string        `json:"direction_column"`
		Source            string        `json:"source"`
		Target            string        `json:"target"`
		Limit             int           `json:"limit"`
		SourceAccountCol  string        `json:"source_account_column"`
		SourceNameCol     string        `json:"source_name_column"`
		SourceIDCol       string        `json:"source_id_column"`
		SourceLabelCol    string        `json:"source_label_column"`
		TargetCardCol     string        `json:"target_card_column"`
		TargetNameCol     string        `json:"target_name_column"`
		TargetIDCol       string        `json:"target_id_column"`
		TargetLabelCol    string        `json:"target_label_column"`
		SerialCol         string        `json:"serial_column"`
		SummaryCol        string        `json:"summary_column"`
		RemarkCol         string        `json:"remark_column"`
		SourceFilters     []interface{} `json:"source_filters"`
		TargetFilters     []interface{} `json:"target_filters"`
		DetailFilters     []interface{} `json:"detail_filters"`
		SourceLabelValues []interface{} `json:"source_label_values"`
		TargetLabelValues []interface{} `json:"target_label_values"`
		Directions        []interface{} `json:"directions"`
		StartDate         string        `json:"start_date"`
		EndDate           string        `json:"end_date"`
	}
	if err := c.BindJSON(&payload); err != nil {
		c.JSON(400, gin.H{"detail": "无效的JSON请求"})
		return
	}
	if payload.SessionID == "" {
		c.JSON(400, gin.H{"detail": "缺少session_id"})
		return
	}
	fs, ok := h.store.Get(payload.SessionID)
	if !ok {
		c.JSON(404, gin.H{"detail": "会话不存在"})
		return
	}
	if payload.Limit <= 0 || payload.Limit > 100000 {
		payload.Limit = 10000
	}

	edgeMapping := buildFieldMappingFromPayload(payload.SourceColumn, payload.SourceAccountCol, payload.SourceNameCol, payload.SourceIDCol,
		payload.TargetColumn, payload.TargetCardCol, payload.TargetNameCol, payload.TargetIDCol,
		payload.AmountColumn, payload.TimeColumn, payload.DirectionColumn,
		payload.SerialCol, payload.SummaryCol, payload.RemarkCol)
	allRows, _ := h.readAndStandardize(fs, edgeMapping)

	filterPayload := map[string]interface{}{
		"source_filters":      payload.SourceFilters,
		"target_filters":      payload.TargetFilters,
		"detail_filters":      payload.DetailFilters,
		"source_label_values": payload.SourceLabelValues,
		"target_label_values": payload.TargetLabelValues,
		"directions":          payload.Directions,
		"start_date":          payload.StartDate,
		"end_date":            payload.EndDate,
	}

	var result []map[string]interface{}
	for _, row := range allRows {
		if !matchStandardRow(row, filterPayload) {
			continue
		}
		source, target := flowEndpoints(row)
		if source != payload.Source || target != payload.Target {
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
		m["流向源"] = source
		m["流向目标"] = target
		result = append(result, m)
	}

	columns := extractColumns(result)

	var totalAmount float64
	for _, row := range result {
		if v, ok := row["交易金额"]; ok {
			if s, ok := v.(float64); ok {
				totalAmount += s
			}
		}
	}

	totalRows := len(result)
	returnedRows := totalRows
	truncated := false
	if payload.Limit > 0 && totalRows > payload.Limit {
		returnedRows = payload.Limit
		truncated = true
	}
	resultRows := result
	if truncated {
		resultRows = result[:returnedRows]
	}

	c.JSON(200, gin.H{
		"job_id":        payload.SessionID,
		"source":        payload.Source,
		"target":        payload.Target,
		"total_rows":    totalRows,
		"returned_rows": returnedRows,
		"amount":        totalAmount,
		"columns":       columns,
		"rows":          resultRows,
		"truncated":     truncated,
	})
}

// ========== POST /api/flow/values ==========

func (h *Handler) HandleFlowValues(c *gin.Context) {
	var payload struct {
		SessionID string `json:"session_id"`
		Column    string `json:"column"`
		Search    string `json:"search"`
		Limit     int    `json:"limit"`
	}
	if err := c.BindJSON(&payload); err != nil {
		c.JSON(400, gin.H{"detail": "无效的JSON请求"})
		return
	}
	if payload.SessionID == "" || payload.Column == "" {
		c.JSON(400, gin.H{"detail": "缺少session_id或column"})
		return
	}
	fs, ok := h.store.Get(payload.SessionID)
	if !ok {
		c.JSON(404, gin.H{"detail": "会话不存在"})
		return
	}
	if payload.Limit <= 0 || payload.Limit > 1000 {
		payload.Limit = 300
	}

	seen := make(map[string]bool)
	var values []string
	searchLower := strings.ToLower(strings.TrimSpace(payload.Search))

	for _, path := range fs.FilePaths {
		rows, _, err := flow.ReadFile(path)
		if err != nil || len(rows) == 0 {
			continue
		}
		for _, row := range rows {
			if val, ok := row[payload.Column]; ok {
				val = strings.TrimSpace(val)
				if val == "" {
					continue
				}
				if searchLower != "" && !strings.Contains(strings.ToLower(val), searchLower) {
					continue
				}
				if !seen[val] && len(values) < payload.Limit {
					seen[val] = true
					values = append(values, val)
				}
			}
		}
		if len(values) >= payload.Limit {
			break
		}
	}

	c.JSON(200, gin.H{
		"values":     values,
		"session_id": payload.SessionID,
	})
}

// ========== POST /api/flow/direction-rules ==========

func (h *Handler) HandleFlowDirectionRules(c *gin.Context) {
	var payload struct {
		Aliases map[string]string `json:"aliases"`
	}
	if err := c.BindJSON(&payload); err != nil {
		c.JSON(400, gin.H{"detail": "无效的JSON请求"})
		return
	}
	if payload.Aliases == nil {
		c.JSON(400, gin.H{"detail": "缺少aliases"})
		return
	}
	if err := h.directionStore.SetAliases(payload.Aliases); err != nil {
		c.JSON(500, gin.H{"detail": err.Error()})
		return
	}
	c.JSON(200, gin.H{"status": "ok"})
}

// ========== POST /api/flow/direction-check ==========

func (h *Handler) HandleFlowDirectionCheck(c *gin.Context) {
	var payload struct {
		SessionID string `json:"session_id"`
		Column    string `json:"column"`
	}
	if err := c.BindJSON(&payload); err != nil {
		c.JSON(400, gin.H{"detail": "无效的JSON请求"})
		return
	}
	if payload.SessionID == "" || payload.Column == "" {
		c.JSON(400, gin.H{"detail": "缺少session_id或column"})
		return
	}
	fs, ok := h.store.Get(payload.SessionID)
	if !ok {
		c.JSON(404, gin.H{"detail": "会话不存在"})
		return
	}

	seen := make(map[string]bool)
	var unknown []string

	for _, path := range fs.FilePaths {
		rows, _, err := flow.ReadFile(path)
		if err != nil || len(rows) == 0 {
			continue
		}
		for _, row := range rows {
			val := strings.TrimSpace(row[payload.Column])
			if val == "" {
				continue
			}
			normalized := h.directionStore.Normalize(val)
			if normalized != "进" && normalized != "出" {
				if !seen[val] {
					seen[val] = true
					unknown = append(unknown, val)
				}
			}
		}
	}

	c.JSON(200, gin.H{
		"unknown_values": unknown,
		"session_id":     payload.SessionID,
	})
}

// ========== POST /api/flow/mapping-rules ==========

func (h *Handler) HandleFlowMappingRules(c *gin.Context) {
	var payload struct {
		Columns []string               `json:"columns"`
		Mapping map[string]interface{} `json:"mapping"`
	}
	if err := c.BindJSON(&payload); err != nil {
		c.JSON(400, gin.H{"detail": "无效的JSON请求"})
		return
	}
	if len(payload.Columns) == 0 {
		c.JSON(400, gin.H{"detail": "缺少columns"})
		return
	}
	if payload.Mapping == nil {
		c.JSON(400, gin.H{"detail": "缺少mapping"})
		return
	}

	fieldMapping := convertToFieldMapping(payload.Mapping)
	sig := flow.ColumnSignature(payload.Columns)

	if err := h.mapping.AddRule("flow_rule", sig, fieldMapping); err != nil {
		c.JSON(500, gin.H{"detail": err.Error()})
		return
	}

	c.JSON(200, gin.H{"status": "ok", "signature": sig})
}

// ========== Helper functions ==========

func buildFieldMapping(payload map[string]interface{}) []flow.FieldMapping {
	stringVal := func(key string) string {
		v, _ := payload[key].(string)
		return strings.TrimSpace(v)
	}
	var mapping []flow.FieldMapping
	add := func(srcCol, targetField string) {
		if srcCol != "" {
			mapping = append(mapping, flow.FieldMapping{SourceColumn: srcCol, TargetField: targetField})
		}
	}

	sourceCol := stringVal("source_column")
	sourceAccount := stringVal("source_account_column")
	sourceName := stringVal("source_name_column")
	sourceID := stringVal("source_id_column")

	payerNameCol := sourceName
	if payerNameCol == "" {
		payerNameCol = sourceCol
	}
	add(payerNameCol, "付款方户名")
	add(sourceAccount, "付款方账号")
	add(sourceID, "付款方证件号")

	targetCol := stringVal("target_column")
	targetCard := stringVal("target_card_column")
	targetName := stringVal("target_name_column")
	targetID := stringVal("target_id_column")

	payeeNameCol := targetName
	if payeeNameCol == "" {
		payeeNameCol = targetCol
	}
	add(payeeNameCol, "收款方户名")
	add(targetCard, "收款方账号")
	add(targetID, "收款方证件号")

	add(stringVal("amount_column"), "交易金额")
	add(stringVal("time_column"), "交易时间")
	add(stringVal("direction_column"), "收支方向")
	add(stringVal("serial_column"), "交易流水号")
	add(stringVal("summary_column"), "交易摘要")
	add(stringVal("remark_column"), "交易备注")

	return mapping
}

func buildFieldMappingFromPayload(
	sourceColumn, sourceAccountCol, sourceNameCol, sourceIDCol,
	targetColumn, targetCardCol, targetNameCol, targetIDCol,
	amountColumn, timeColumn, directionColumn,
	serialCol, summaryCol, remarkCol string,
) []flow.FieldMapping {
	var mapping []flow.FieldMapping
	add := func(srcCol, targetField string) {
		if srcCol != "" {
			mapping = append(mapping, flow.FieldMapping{SourceColumn: srcCol, TargetField: targetField})
		}
	}

	payerNameCol := sourceNameCol
	if payerNameCol == "" {
		payerNameCol = sourceColumn
	}
	add(payerNameCol, "付款方户名")
	add(sourceAccountCol, "付款方账号")
	add(sourceIDCol, "付款方证件号")

	payeeNameCol := targetNameCol
	if payeeNameCol == "" {
		payeeNameCol = targetColumn
	}
	add(payeeNameCol, "收款方户名")
	add(targetCardCol, "收款方账号")
	add(targetIDCol, "收款方证件号")

	add(amountColumn, "交易金额")
	add(timeColumn, "交易时间")
	add(directionColumn, "收支方向")
	add(serialCol, "交易流水号")
	add(summaryCol, "交易摘要")
	add(remarkCol, "交易备注")

	return mapping
}

func convertToFieldMapping(raw map[string]interface{}) []flow.FieldMapping {
	payload := make(map[string]interface{})
	for k, v := range raw {
		payload[k] = v
	}
	return buildFieldMapping(payload)
}

type FormatWarnings struct {
	RowsRead     int      `json:"rows_read"`
	RowsValid    int      `json:"rows_valid"`
	InvalidDir   []string `json:"invalid_direction_values,omitempty"`
	InvalidTime  int      `json:"invalid_time_count"`
	InvalidAmt   int      `json:"invalid_amount_count"`
	EmptyDir     int      `json:"empty_direction_count"`
	EmptyTime    int      `json:"empty_time_count"`
	EmptyAmt     int      `json:"empty_amount_count"`
}

func (h *Handler) readAndStandardize(fs *FlowSession, mapping []flow.FieldMapping) ([]flow.StandardRow, *FormatWarnings) {
	var allRows []flow.StandardRow
	warnings := &FormatWarnings{}
	invalidDir := make(map[string]bool)
	sourceFile := ""
	if len(fs.Files) > 0 {
		sourceFile = fs.Files[0]
	}
	for _, path := range fs.FilePaths {
		rawRows, _, err := flow.ReadFile(path)
		if err != nil {
			continue
		}
		warnings.RowsRead += len(rawRows)
		for _, raw := range rawRows {
			row, err := flow.StandardizeRow(raw, mapping, sourceFile)
			if err != nil {
				errMsg := err.Error()
				switch {
				case strings.HasPrefix(errMsg, "收支方向为空"):
					warnings.EmptyDir++
				case strings.HasPrefix(errMsg, "未知方向"):
					dirVal := strings.TrimPrefix(errMsg, "未知方向: ")
					if dirVal != "" && dirVal != errMsg {
						invalidDir[dirVal] = true
					}
				case strings.HasPrefix(errMsg, "交易时间为空"):
					warnings.EmptyTime++
				case strings.HasPrefix(errMsg, "交易时间解析失败"):
					warnings.InvalidTime++
				case strings.HasPrefix(errMsg, "交易金额为空"):
					warnings.EmptyAmt++
				case strings.HasPrefix(errMsg, "交易金额解析失败"):
					warnings.InvalidAmt++
				}
				continue
			}
			row.Direction = h.directionStore.Normalize(row.Direction)
			allRows = append(allRows, row)
		}
	}
	warnings.RowsValid = len(allRows)
	if len(invalidDir) > 0 {
		for v := range invalidDir {
			warnings.InvalidDir = append(warnings.InvalidDir, v)
		}
	}
	if warnings.RowsValid == warnings.RowsRead && warnings.EmptyDir == 0 && warnings.EmptyTime == 0 && warnings.EmptyAmt == 0 && warnings.InvalidTime == 0 && warnings.InvalidAmt == 0 {
		return allRows, nil
	}
	return allRows, warnings
}

func checkUnknownDirections(rows []flow.StandardRow, ds *flow.DirectionStore) []string {
	seen := make(map[string]bool)
	var unknown []string
	for _, row := range rows {
		dir := ds.Normalize(row.Direction)
		if dir != "" && dir != "进" && dir != "出" {
			if !seen[dir] {
				seen[dir] = true
				unknown = append(unknown, dir)
			}
		}
	}
	return unknown
}

func applyFilterPayload(rows []flow.StandardRow, payload map[string]interface{}) []flow.StandardRow {
	filter := flow.FlowFilter{}
	sourceFilters, _ := payload["source_filters"].([]interface{})
	for _, item := range sourceFilters {
		if f, ok := item.(map[string]interface{}); ok {
			if vals, ok := f["values"].([]interface{}); ok {
				for _, v := range vals {
					if s, ok := v.(string); ok {
						filter.SourceIDs = append(filter.SourceIDs, s)
					}
				}
			}
		}
	}
	targetFilters, _ := payload["target_filters"].([]interface{})
	for _, item := range targetFilters {
		if f, ok := item.(map[string]interface{}); ok {
			if vals, ok := f["values"].([]interface{}); ok {
				for _, v := range vals {
					if s, ok := v.(string); ok {
						filter.TargetIDs = append(filter.TargetIDs, s)
					}
				}
			}
		}
	}
	if dirs, ok := payload["directions"].([]interface{}); ok && len(dirs) == 1 {
		filter.Direction, _ = dirs[0].(string)
	}
	if dirs, ok := payload["directions"].([]interface{}); ok && len(dirs) > 1 {
		hasAll := false
		for _, d := range dirs {
			if s, _ := d.(string); s == "进" || s == "出" {
				hasAll = true
			} else {
				hasAll = false
				break
			}
		}
		if !hasAll {
			filter.Direction = strings.Join(toStringSlice(dirs), ",")
		}
	}
	filter.StartTime, _ = payload["start_date"].(string)
	filter.EndTime, _ = payload["end_date"].(string)
	return flow.ApplyFilter(rows, filter)
}

func matchStandardRow(row flow.StandardRow, payload map[string]interface{}) bool {
	if dirs, ok := payload["directions"].([]interface{}); ok && len(dirs) > 0 {
		found := false
		for _, d := range dirs {
			if ds, ok := d.(string); ok && ds == row.Direction {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	if startDate, ok := payload["start_date"].(string); ok && startDate != "" {
		if row.TransactionTime == "" || row.TransactionTime < startDate {
			return false
		}
	}
	if endDate, ok := payload["end_date"].(string); ok && endDate != "" {
		if row.TransactionTime == "" || row.TransactionTime > endDate+" 23:59:59" {
			return false
		}
	}
	return true
}

func flowEndpoints(row flow.StandardRow) (string, string) {
	sourceID := flowResolveNodeID(row.PayerAccount, row.PayerIDNumber, row.PayerName)
	targetID := flowResolveNodeID(row.PayeeAccount, row.PayeeIDNumber, row.PayeeName)
	if row.Direction == "进" {
		return targetID, sourceID
	}
	return sourceID, targetID
}

func flowResolveNodeID(account, idNumber, name string) string {
	if account != "" {
		return flow.CleanText(account)
	}
	if idNumber != "" {
		return flow.CleanText(idNumber)
	}
	if name != "" {
		return flow.CleanText(name)
	}
	return ""
}

func previewRows(rows []flow.StandardRow, maxRows int) ([]flow.RawRow, []string) {
	if len(rows) == 0 {
		return nil, nil
	}
	preview, _ := flow.BuildPreview(rows, 0, maxRows)
	cols := make([]string, 0, len(flow.StandardFields))
	cols = append(cols, flow.StandardFields...)
	sourceCols := make(map[string]bool)
	if len(preview) > 0 {
		for k := range preview[0] {
			sourceCols[k] = true
		}
	}
	for k := range sourceCols {
		found := false
		for _, sf := range flow.StandardFields {
			if sf == k {
				found = true
				break
			}
		}
		if !found {
			cols = append(cols, k)
		}
	}
	return preview, cols
}

func extractColumns(rows []map[string]interface{}) []string {
	if len(rows) == 0 {
		return nil
	}
	var cols []string
	for k := range rows[0] {
		cols = append(cols, k)
	}
	sort.Strings(cols)
	return cols
}

func hasFilter(filters []interface{}) bool {
	for _, item := range filters {
		if f, ok := item.(map[string]interface{}); ok {
			column, _ := f["column"].(string)
			if column != "" {
				if vals, ok := f["values"].([]interface{}); ok && len(vals) > 0 {
					return true
				}
			}
		}
	}
	return false
}

func toStringSlice(items []interface{}) []string {
	s := make([]string, 0, len(items))
	for _, item := range items {
		if v, ok := item.(string); ok {
			s = append(s, v)
		}
	}
	return s
}

func itoa(n int) string {
	return strconv.Itoa(n)
}

func buildFormatErrorParts(w *FormatWarnings) []string {
	var parts []string
	if w.EmptyAmt > 0 {
		parts = append(parts, itoa(w.EmptyAmt)+" 条交易金额为空")
	}
	if w.InvalidAmt > 0 {
		parts = append(parts, itoa(w.InvalidAmt)+" 条交易金额格式不标准（标准格式：数字，如 1000.00）")
	}
	if w.EmptyTime > 0 {
		parts = append(parts, itoa(w.EmptyTime)+" 条交易时间为空")
	}
	if w.InvalidTime > 0 {
		parts = append(parts, itoa(w.InvalidTime)+" 条交易时间格式不标准（标准格式：YYYY-MM-DD HH:mm:ss）")
	}
	if w.EmptyDir > 0 {
		parts = append(parts, itoa(w.EmptyDir)+" 条收付标志为空")
	}
	if len(w.InvalidDir) > 0 {
		parts = append(parts, "非标准收付标志: "+strings.Join(w.InvalidDir, "、")+"（标准格式：进/出/借/贷/in/out）")
	}
	return parts
}

func (h *Handler) validateImportFiles(filePaths []string, mapping []flow.FieldMapping) *FormatWarnings {
	warnings := &FormatWarnings{}
	invalidDir := make(map[string]bool)
	sourceFile := ""
	if len(filePaths) > 0 {
		sourceFile = filepath.Base(filePaths[0])
	}
	for _, path := range filePaths {
		rawRows, _, err := flow.ReadFile(path)
		if err != nil {
			continue
		}
		warnings.RowsRead += len(rawRows)
		for _, raw := range rawRows {
			_, err := flow.StandardizeRow(raw, mapping, sourceFile)
			if err != nil {
				errMsg := err.Error()
				switch {
				case strings.HasPrefix(errMsg, "收支方向为空"):
					warnings.EmptyDir++
				case strings.HasPrefix(errMsg, "未知方向"):
					dirVal := strings.TrimPrefix(errMsg, "未知方向: ")
					if dirVal != "" && dirVal != errMsg {
						invalidDir[dirVal] = true
					}
				case strings.HasPrefix(errMsg, "交易时间为空"):
					warnings.EmptyTime++
				case strings.HasPrefix(errMsg, "交易时间解析失败"):
					warnings.InvalidTime++
				case strings.HasPrefix(errMsg, "交易金额为空"):
					warnings.EmptyAmt++
				case strings.HasPrefix(errMsg, "交易金额解析失败"):
					warnings.InvalidAmt++
				}
			} else {
				warnings.RowsValid++
			}
		}
	}
	if len(invalidDir) > 0 {
		for v := range invalidDir {
			warnings.InvalidDir = append(warnings.InvalidDir, v)
		}
	}
	if warnings.RowsValid == warnings.RowsRead && warnings.EmptyDir == 0 && warnings.EmptyTime == 0 && warnings.EmptyAmt == 0 && warnings.InvalidTime == 0 && warnings.InvalidAmt == 0 {
		return nil
	}
	return warnings
}
