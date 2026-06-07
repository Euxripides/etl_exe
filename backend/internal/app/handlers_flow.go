package app

import (
	"bufio"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"etl-flow/internal/analysis/duckdb"
	"etl-flow/internal/flow"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"
)

const defaultEdgeDetailLimit = 10000
const maxFlowValueScanRows = 200000
const maxCachedColumnValues = 300
const maxPreloadedColumnValueRows = 100000
const maxPreloadDetailRows = 20000

type FlowValueOption struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

type ImportProgress struct {
	Status     string                 `json:"status"`
	FileName   string                 `json:"file_name,omitempty"`
	FilesTotal int                    `json:"files_total"`
	FilesDone  int                    `json:"files_done"`
	Percent    int                    `json:"percent"`
	RowsParsed int                    `json:"rows_parsed"`
	RowsTotal  int                    `json:"rows_total"`
	ElapsedMs  int64                  `json:"elapsed_ms"`
	EtaMs      int64                  `json:"eta_ms"`
	Text       string                 `json:"text,omitempty"`
	SessionID  string                 `json:"session_id,omitempty"`
	Result     map[string]interface{} `json:"result,omitempty"`
	Error      string                 `json:"error,omitempty"`
	startTime  time.Time
	mu         sync.Mutex
}

func (p *ImportProgress) updateETA() {
	if p.startTime.IsZero() {
		return
	}
	elapsed := time.Since(p.startTime).Milliseconds()
	p.ElapsedMs = elapsed
	if p.RowsParsed > 0 && p.RowsTotal > 0 && p.RowsParsed < p.RowsTotal {
		rate := float64(elapsed) / float64(p.RowsParsed)
		p.EtaMs = int64(rate * float64(p.RowsTotal-p.RowsParsed))
	} else {
		p.EtaMs = 0
	}
}

type FlowPreloadCache struct {
	FilterKey   string
	EdgeDetails map[string]*FlowEdgeDetailCache
}

type FlowEdgeDetailCache struct {
	TotalRows    int
	ReturnedRows int
	Amount       float64
	Columns      []string
	Rows         []map[string]interface{}
	Truncated    bool
	Complete     bool
}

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
		if abs, err := filepath.Abs(path); err == nil {
			path = abs
		}
		fileNames = append(fileNames, f.Filename)
		filePaths = append(filePaths, path)
	}

	if len(filePaths) == 0 {
		c.JSON(400, gin.H{"detail": "文件保存失败"})
		return
	}

	prog := &ImportProgress{
		Status:     "parsing",
		FilesTotal: len(filePaths),
		startTime:  time.Now(),
		SessionID:  sessionID,
	}
	h.setImportProgress(sessionID, prog)

	go h.runAsyncImport(sessionID, sessionDir, fileNames, filePaths, prog)

	c.JSON(200, gin.H{
		"session_id": sessionID,
		"status":     "parsing",
		"files":      fileNames,
	})
}

// ========== POST /api/flow/import-paths ==========

type importPathsRequest struct {
	FilePaths []string `json:"file_paths"`
}

func (h *Handler) HandleFlowImportPaths(c *gin.Context) {
	var req importPathsRequest
	if err := c.BindJSON(&req); err != nil {
		c.JSON(400, gin.H{"detail": "请求格式错误: " + err.Error()})
		return
	}
	if len(req.FilePaths) == 0 {
		c.JSON(400, gin.H{"detail": "请提供文件路径"})
		return
	}

	var validPaths []string
	var fileNames []string
	for _, p := range req.FilePaths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			ext := strings.ToLower(filepath.Ext(p))
			if ext == ".csv" || ext == ".tsv" || ext == ".txt" || ext == ".xlsx" || ext == ".xlsm" || ext == ".xls" {
				if abs, err := filepath.Abs(p); err == nil {
					p = abs
				}
				validPaths = append(validPaths, p)
				fileNames = append(fileNames, filepath.Base(p))
			}
		}
	}
	if len(validPaths) == 0 {
		c.JSON(400, gin.H{"detail": "没有找到有效的文件路径"})
		return
	}

	sessionID := uuid.New().String()[:12]
	sessionDir := filepath.Join(h.cfg.DataDir, "uploads", "flow_sessions", sessionID)
	os.MkdirAll(sessionDir, 0755)

	prog := &ImportProgress{
		Status:     "parsing",
		FilesTotal: len(validPaths),
		startTime:  time.Now(),
		SessionID:  sessionID,
	}
	h.setImportProgress(sessionID, prog)

	go h.runAsyncImport(sessionID, sessionDir, fileNames, validPaths, prog)

	c.JSON(200, gin.H{
		"session_id": sessionID,
		"status":     "parsing",
		"files":      fileNames,
	})
}

func (h *Handler) runAsyncImport(sessionID, sessionDir string, fileNames, filePaths []string, prog *ImportProgress) {
	startTime := time.Now()
	var columns []string
	var totalRows int
	var sample []flow.RawRow
	var sampleRawRows []flow.RawRow

	mapping := flow.AutoMapping(columns)

	estimatedTotalRows := 0
	for _, path := range filePaths {
		estimatedTotalRows += flow.EstimateFileRows(path)
	}

	for idx, path := range filePaths {
		prog.update(func(p *ImportProgress) {
			p.FileName = filepath.Base(path)
			p.FilesDone = idx
			if estimatedTotalRows > 0 {
				p.RowsTotal = estimatedTotalRows
			}
		})

		info, err := flow.InspectFile(path, 20-len(sample))
		if err != nil || info == nil || info.TotalRows == 0 {
			continue
		}

		if len(columns) == 0 && len(info.Headers) > 0 {
			columns = append([]string(nil), info.Headers...)
			mapping = flow.AutoMapping(columns)
		}
		for _, row := range info.Sample {
			if len(sample) >= 20 {
				break
			}
			sample = append(sample, cloneRawRow(row))
			sampleRawRows = append(sampleRawRows, cloneRawRow(row))
		}

		totalRows += info.TotalRows

		prog.update(func(p *ImportProgress) {
			p.FilesDone = idx + 1
			p.RowsParsed = totalRows
			if estimatedTotalRows > totalRows && idx < len(filePaths)-1 {
				p.RowsTotal = estimatedTotalRows
			} else {
				p.RowsTotal = totalRows
			}
			if p.RowsTotal > 0 {
				p.Percent = p.RowsParsed * 100 / p.RowsTotal
				if p.Percent > 99 {
					p.Percent = 99
				}
			} else {
				p.Percent = ((idx + 1) * 100) / len(filePaths)
				if p.Percent > 99 {
					p.Percent = 99
				}
			}
			elapsed := time.Since(startTime).Milliseconds()
			p.ElapsedMs = elapsed
			p.updateETA()
		})
	}

	if len(columns) == 0 {
		prog.update(func(p *ImportProgress) {
			p.Status = "error"
			p.Error = "未能读取到有效数据行"
		})
		os.RemoveAll(sessionDir)
		return
	}

	sig, savedMapping := h.mapping.FindForColumns(columns)
	if savedMapping != nil {
		mapping = savedMapping
	}

	var initialColumnValues map[string][]string
	if totalRows > 0 && totalRows <= maxPreloadedColumnValueRows {
		initialColumnValues = collectColumnValuesFromRowsByColumn(
			sampleRawRows,
			columns,
			maxCachedColumnValues,
		)
	}

	fs := &FlowSession{
		ID:           sessionID,
		Files:        fileNames,
		FilePaths:    filePaths,
		Columns:      columns,
		TotalRows:    totalRows,
		RawRows:      sampleRawRows,
		ColumnValues: initialColumnValues,
		CreatedAt:    time.Now(),
		Mapping:      mapping,
	}

	h.store.Set(sessionID, fs)

	if h.controlStore != nil {
		_ = h.controlStore.UpsertSession(sessionID, strings.Join(fileNames, ", "), totalRows, 0, 0, "", "created")
		for i, path := range filePaths {
			name := ""
			if i < len(fileNames) {
				name = fileNames[i]
			}
			_ = h.controlStore.RecordImportFile(sessionID, path, name, 0)
		}
	}

	if h.analysisEngine != nil && h.analysisEngine.Available() {
		prog.update(func(p *ImportProgress) {
			p.Status = "loading"
			p.Percent = 0
			p.RowsTotal = totalRows
		})
		go h.standardizeAndLoadToDuckDB(sessionID, fileNames, filePaths, columns, mapping, sig, prog, totalRows)
		return
	}

	var mappingRule interface{}
	if sig != "" {
		mappingRule = map[string]interface{}{
			"signature": sig,
			"mapping":   mapping,
		}
	}

	prog.update(func(p *ImportProgress) {
		p.Status = "done"
		p.Percent = 100
		p.RowsParsed = totalRows
		p.RowsTotal = totalRows
		p.Result = map[string]interface{}{
			"session_id":   sessionID,
			"rows":         totalRows,
			"columns":      columns,
			"files":        fileNames,
			"sample":       sample,
			"mapping_rule": mappingRule,
		}
	})
}

func (p *ImportProgress) update(fn func(p *ImportProgress)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	fn(p)
}

func (h *Handler) standardizeAndLoadToDuckDB(sessionID string, fileNames, filePaths, columns []string, mapping []flow.FieldMapping, sig string, prog *ImportProgress, estimatedRows int) {
	tableName := "flow_" + sessionID
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	loadStart := time.Now()

	h.cleanupOldDuckDBTables(ctx, sessionID)
	h.log.Info().
		Str("session_id", sessionID).
		Str("table", tableName).
		Int("estimated_rows", estimatedRows).
		Int("files", len(filePaths)).
		Msg("DuckDB分析面后台加载开始")

	allCSV := true
	allDirectXLSX := len(filePaths) > 0
	for _, path := range filePaths {
		ext := strings.ToLower(filepath.Ext(path))
		if ext == ".xlsx" || ext == ".xls" || ext == ".xlsm" {
			allCSV = false
		} else {
			allDirectXLSX = false
		}
		if ext != ".xlsx" && ext != ".xlsm" {
			allDirectXLSX = false
		}
	}

	var totalRows int
	loadedDirect := false
	var colValues map[string]map[string]int
	if estimatedRows > 0 && estimatedRows <= maxPreloadedColumnValueRows {
		colValues = make(map[string]map[string]int)
		for _, col := range columns {
			colValues[col] = make(map[string]int)
		}
	}

	if allCSV {
		stageStart := time.Now()
		if err := h.analysisEngine.CreateTableFromCSVFiles(ctx, tableName, filePaths); err != nil {
			h.log.Warn().Err(err).Str("session_id", sessionID).Str("table", tableName).Msg("DuckDB直接读CSV失败，回退逐行加载")
			_ = h.analysisEngine.DropTable(ctx, tableName)
		} else {
			countStart := time.Now()
			rowCount, _ := h.analysisEngine.TableRowCount(ctx, tableName)
			totalRows = rowCount
			loadedDirect = totalRows > 0
			h.log.Info().
				Str("session_id", sessionID).
				Str("table", tableName).
				Int("rows", totalRows).
				Dur("load_duration", time.Since(stageStart)).
				Dur("count_duration", time.Since(countStart)).
				Float64("rows_per_sec", rowsPerSecond(totalRows, time.Since(stageStart))).
				Msg("DuckDB直接CSV加载完成")
		}
	}

	if !loadedDirect && allDirectXLSX {
		prog.update(func(p *ImportProgress) {
			p.Status = "loading"
			p.Percent = 5
			p.Text = "正在用DuckDB直接读取Excel..."
		})
		stageStart := time.Now()
		sheets, err := h.duckDBExcelSheetReads(filePaths, columns)
		if err != nil {
			h.log.Warn().Err(err).Str("session_id", sessionID).Msg("DuckDB Excel工作表检查失败，回退逐行加载")
		} else if err := h.analysisEngine.CreateTableFromXLSXFiles(ctx, tableName, sheets); err != nil {
			h.log.Warn().Err(err).Str("session_id", sessionID).Str("table", tableName).Msg("DuckDB直接读Excel失败，回退逐行加载")
			_ = h.analysisEngine.DropTable(ctx, tableName)
		} else {
			countStart := time.Now()
			rowCount, _ := h.analysisEngine.TableRowCount(ctx, tableName)
			totalRows = rowCount
			loadedDirect = totalRows > 0
			h.log.Info().
				Str("session_id", sessionID).
				Str("table", tableName).
				Int("rows", totalRows).
				Int("sheets", len(sheets)).
				Dur("load_duration", time.Since(stageStart)).
				Dur("count_duration", time.Since(countStart)).
				Float64("rows_per_sec", rowsPerSecond(totalRows, time.Since(stageStart))).
				Msg("DuckDB直接Excel加载完成")
		}
	}

	if !loadedDirect {
		convertStart := time.Now()
		cacheDir := filepath.Join(h.cfg.DataDir, "flow_cache")
		os.MkdirAll(cacheDir, 0755)
		csvPath := filepath.Join(cacheDir, sessionID+"_raw_load.csv")

		f, err := os.Create(csvPath)
		if err != nil {
			h.log.Warn().Err(err).Str("session_id", sessionID).Msg("DuckDB后台加载CSV创建失败")
			h.finalizeImportProgress(prog, sessionID, fileNames, estimatedRows, columns, nil, sig, mapping)
			return
		}

		buffered := bufio.NewWriterSize(f, 4*1024*1024)
		writer := csv.NewWriter(buffered)
		_ = writer.Write(columns)

		totalRows = 0
		lastUpdate := time.Now()
		for _, path := range filePaths {
			scanErr := h.writeRowsToDuckDBCSV(path, columns, mapping, writer, colValues, &totalRows, estimatedRows, prog, &lastUpdate)
			if scanErr != nil {
				h.log.Warn().Err(scanErr).Str("session_id", sessionID).Msg("DuckDB后台加载文件扫描失败")
				continue
			}
		}

		writer.Flush()
		writeErr := writer.Error()
		if flushErr := buffered.Flush(); writeErr == nil {
			writeErr = flushErr
		}
		if closeErr := f.Close(); writeErr == nil {
			writeErr = closeErr
		}
		if writeErr != nil {
			os.Remove(csvPath)
			h.log.Warn().Err(writeErr).Str("session_id", sessionID).Msg("DuckDB后台加载CSV写入失败")
			h.finalizeImportProgress(prog, sessionID, fileNames, totalRows, columns, nil, sig, mapping)
			return
		}

		if totalRows == 0 {
			os.Remove(csvPath)
			h.finalizeImportProgress(prog, sessionID, fileNames, 0, columns, nil, sig, mapping)
			return
		}
		h.log.Info().
			Str("session_id", sessionID).
			Str("table", tableName).
			Int("rows", totalRows).
			Dur("duration", time.Since(convertStart)).
			Float64("rows_per_sec", rowsPerSecond(totalRows, time.Since(convertStart))).
			Msg("Excel/文件转换临时CSV完成")

		prog.update(func(p *ImportProgress) {
			p.Status = "loading"
			p.Percent = 99
			p.Text = "正在导入DuckDB..."
		})

		_ = h.analysisEngine.DropTable(ctx, tableName)
		duckStart := time.Now()
		if err := h.analysisEngine.CreateTableFromCSV(ctx, tableName, csvPath); err != nil {
			os.Remove(csvPath)
			h.log.Warn().Err(err).Str("session_id", sessionID).Str("table", tableName).Msg("DuckDB后台建表失败")
			h.finalizeImportProgress(prog, sessionID, fileNames, totalRows, columns, nil, sig, mapping)
			return
		}
		h.log.Info().
			Str("session_id", sessionID).
			Str("table", tableName).
			Int("rows", totalRows).
			Dur("duration", time.Since(duckStart)).
			Float64("rows_per_sec", rowsPerSecond(totalRows, time.Since(duckStart))).
			Msg("DuckDB临时CSV建表完成")
		os.Remove(csvPath)

		countStart := time.Now()
		rowCount, _ := h.analysisEngine.TableRowCount(ctx, tableName)
		totalRows = rowCount
		h.log.Info().
			Str("session_id", sessionID).
			Str("table", tableName).
			Int("rows", totalRows).
			Dur("duration", time.Since(countStart)).
			Msg("DuckDB行数确认完成")
	}

	if totalRows == 0 {
		h.finalizeImportProgress(prog, sessionID, fileNames, 0, columns, nil, sig, mapping)
		return
	}

	h.log.Info().
		Str("session_id", sessionID).
		Str("table", tableName).
		Int("rows", totalRows).
		Dur("duration", time.Since(loadStart)).
		Float64("rows_per_sec", rowsPerSecond(totalRows, time.Since(loadStart))).
		Msg("DuckDB分析面后台加载完成")

	fs, ok := h.store.Get(sessionID)
	if ok {
		fs.AnalysisTable = tableName
		fs.TotalRows = totalRows

		columnValues := make(map[string][]string, len(colValues))
		for col, vals := range colValues {
			if len(vals) == 0 {
				continue
			}
			var list []string
			for v := range vals {
				list = append(list, v)
			}
			sort.Strings(list)
			columnValues[col] = list
		}
		if len(columnValues) > 0 {
			if fs.ColumnValues == nil {
				fs.ColumnValues = columnValues
			} else {
				for col, list := range columnValues {
					fs.ColumnValues[col] = list
				}
			}
		} else if totalRows > maxPreloadedColumnValueRows {
			fs.ColumnValues = nil
		}
		h.store.Set(sessionID, fs)
	}

	if h.controlStore != nil {
		_ = h.controlStore.UpsertSession(sessionID, strings.Join(fileNames, ", "), totalRows, 0, 0, tableName, "loaded")
	}

	h.finalizeImportProgress(prog, sessionID, fileNames, totalRows, columns, nil, sig, mapping)
}

func (h *Handler) duckDBExcelSheetReads(filePaths []string, columns []string) ([]duckdb.ExcelSheetRead, error) {
	reads := make([]duckdb.ExcelSheetRead, 0, len(filePaths))
	for _, path := range filePaths {
		sheets, err := flow.InspectExcelSheets(path, columns)
		if err != nil {
			return nil, err
		}
		for _, sheet := range sheets {
			reads = append(reads, duckdb.ExcelSheetRead{
				Path:   path,
				Sheet:  sheet.Name,
				Header: sheet.HasHeader,
			})
		}
	}
	if len(reads) == 0 {
		return nil, fmt.Errorf("Excel文件没有可读取的工作表")
	}
	reads[0].Header = true
	return reads, nil
}

func (h *Handler) writeRowsToDuckDBCSV(path string, columns []string, mapping []flow.FieldMapping, writer *csv.Writer, colValues map[string]map[string]int, totalRows *int, estimatedRows int, prog *ImportProgress, lastUpdate *time.Time) error {
	if isExcelPath(path) {
		return h.writeExcelRowsToDuckDBCSV(path, columns, mapping, writer, colValues, totalRows, estimatedRows, prog, lastUpdate)
	}
	_, _, _, err := flow.ScanFileWithProgress(path, nil, func(raw flow.RawRow) error {
		record := make([]string, len(columns))
		for i, col := range columns {
			val := raw[col]
			record[i] = val
			addCachedColumnValue(colValues, col, val)
		}
		if err := writer.Write(record); err != nil {
			return err
		}
		*totalRows++
		updateDuckDBLoadProgress(totalRows, estimatedRows, prog, lastUpdate)
		return nil
	})
	return err
}

func (h *Handler) writeExcelRowsToDuckDBCSV(path string, columns []string, mapping []flow.FieldMapping, writer *csv.Writer, colValues map[string]map[string]int, totalRows *int, estimatedRows int, prog *ImportProgress, lastUpdate *time.Time) error {
	var headerIndex map[string]int
	var columnIndexes []int
	timeColumn := mappingSourceColumn(mapping, "交易时间")
	timeColumnIndex := -1
	for i, col := range columns {
		if col == timeColumn {
			timeColumnIndex = i
			break
		}
	}
	_, _, _, err := flow.ScanExcelRowsRawWithProgress(path, nil, func(headers []string, cells []string) error {
		if headerIndex == nil {
			headerIndex = make(map[string]int, len(headers))
			for i, header := range headers {
				header = strings.TrimSpace(header)
				if header != "" {
					headerIndex[header] = i
				}
			}
			columnIndexes = columnIndexesForHeaders(columns, headerIndex)
		}
		record := make([]string, len(columns))
		for i, col := range columns {
			val := ""
			if i < len(columnIndexes) {
				idx := columnIndexes[i]
				if idx >= 0 && idx < len(cells) {
					val = strings.TrimSpace(cells[idx])
				}
			}
			if i == timeColumnIndex {
				val = excelRawTimeValue(val)
			}
			record[i] = val
			addCachedColumnValue(colValues, col, val)
		}
		if err := writer.Write(record); err != nil {
			return err
		}
		*totalRows++
		updateDuckDBLoadProgress(totalRows, estimatedRows, prog, lastUpdate)
		return nil
	})
	return err
}

func mappingSourceColumn(mapping []flow.FieldMapping, target string) string {
	for _, item := range mapping {
		if item.TargetField == target {
			return item.SourceColumn
		}
	}
	return ""
}

func columnIndexesForHeaders(columns []string, headerIndex map[string]int) []int {
	indexes := make([]int, len(columns))
	for i, col := range columns {
		if idx, ok := headerIndex[col]; ok {
			indexes[i] = idx
		} else {
			indexes[i] = -1
		}
	}
	return indexes
}

func isExcelSerialDate(value string) bool {
	if value == "" {
		return false
	}
	for _, ch := range value {
		if (ch < '0' || ch > '9') && ch != '.' {
			return false
		}
	}
	serial, err := strconv.ParseFloat(value, 64)
	return err == nil && serial >= 20000 && serial <= 80000
}

func excelRawTimeValue(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return value
	}
	if isExcelSerialDate(value) {
		serial, err := strconv.ParseFloat(value, 64)
		if err == nil {
			t, err := excelize.ExcelDateToTime(serial, false)
			if err == nil && !t.IsZero() {
				return flow.FormatDatetime(t)
			}
		}
	}
	if _, err := flow.ParseDatetime(value); err == nil {
		return value
	}
	return value
}

func updateDuckDBLoadProgress(totalRows *int, estimatedRows int, prog *ImportProgress, lastUpdate *time.Time) {
	if *totalRows%5000 != 0 && time.Since(*lastUpdate) <= time.Second {
		return
	}
	*lastUpdate = time.Now()
	prog.update(func(p *ImportProgress) {
		p.RowsParsed = *totalRows
		if estimatedRows > 0 {
			p.Percent = *totalRows * 100 / estimatedRows
			if p.Percent > 99 {
				p.Percent = 99
			}
		}
		p.updateETA()
	})
}

func addCachedColumnValue(colValues map[string]map[string]int, col, val string) {
	if vals, ok := colValues[col]; ok && len(vals) < maxCachedColumnValues {
		vals[val]++
	}
}

func rowsPerSecond(rows int, duration time.Duration) float64 {
	seconds := duration.Seconds()
	if rows <= 0 || seconds <= 0 {
		return 0
	}
	return float64(rows) / seconds
}

func isExcelPath(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".xlsx" || ext == ".xlsm" || ext == ".xls"
}

func (h *Handler) cleanupOldDuckDBTables(ctx context.Context, currentSessionID string) {
	limit := 20
	sessions := h.store.List()
	type sessionInfo struct {
		id    string
		table string
	}
	var all []sessionInfo
	for _, s := range sessions {
		if s.AnalysisTable != "" && s.ID != currentSessionID {
			all = append(all, sessionInfo{id: s.ID, table: s.AnalysisTable})
		}
	}
	if len(all) <= limit {
		return
	}
	sort.Slice(all, func(i, j int) bool { return all[i].id < all[j].id })
	for _, s := range all[:len(all)-limit] {
		if err := h.analysisEngine.DropTable(ctx, s.table); err != nil {
			h.log.Warn().Err(err).Str("session_id", s.id).Str("table", s.table).Msg("清理旧DuckDB表失败")
		} else {
			h.log.Info().Str("session_id", s.id).Str("table", s.table).Msg("已清理旧DuckDB表")
		}
		fs, ok := h.store.Get(s.id)
		if ok {
			fs.AnalysisTable = ""
			h.store.Set(s.id, fs)
		}
	}
}

func (h *Handler) finalizeImportProgress(prog *ImportProgress, sessionID string, fileNames []string, totalRows int, columns []string, sample []flow.RawRow, sig string, mapping []flow.FieldMapping) {
	var mappingRule interface{}
	if sig != "" {
		mappingRule = map[string]interface{}{
			"signature": sig,
			"mapping":   mapping,
		}
	}
	result := map[string]interface{}{
		"session_id":   sessionID,
		"rows":         totalRows,
		"columns":      columns,
		"files":        fileNames,
		"sample":       sample,
		"mapping_rule": mappingRule,
	}
	if fs, ok := h.store.Get(sessionID); ok && fs.ColumnValues != nil {
		result["column_values"] = fs.ColumnValues
	}
	prog.update(func(p *ImportProgress) {
		p.Status = "done"
		p.Percent = 100
		p.RowsParsed = totalRows
		p.RowsTotal = totalRows
		p.Result = result
	})
}

func duckDBStandardHeaders() []string {
	return []string{
		"transaction_time", "payer_name", "payer_account", "payer_id_number",
		"payee_name", "payee_account", "payee_id_number",
		"amount_cents", "direction", "summary", "remark",
		"channel", "transaction_no", "source_file",
	}
}

func duckDBStandardRecord(row flow.StandardRow) []string {
	return []string{
		row.TransactionTime,
		row.PayerName,
		row.PayerAccount,
		row.PayerIDNumber,
		row.PayeeName,
		row.PayeeAccount,
		row.PayeeIDNumber,
		strconv.FormatInt(row.Amount, 10),
		row.Direction,
		row.Summary,
		row.Remark,
		row.Channel,
		row.TransactionNo,
		row.SourceFile,
	}
}

func mapDuckDBRowToStandard(row map[string]interface{}) flow.StandardRow {
	s := flow.StandardRow{}
	if v, ok := row["transaction_time"].(string); ok {
		s.TransactionTime = v
	}
	if v, ok := row["payer_name"].(string); ok {
		s.PayerName = v
	}
	if v, ok := row["payer_account"].(string); ok {
		s.PayerAccount = v
	}
	if v, ok := row["payer_id_number"].(string); ok {
		s.PayerIDNumber = v
	}
	if v, ok := row["payee_name"].(string); ok {
		s.PayeeName = v
	}
	if v, ok := row["payee_account"].(string); ok {
		s.PayeeAccount = v
	}
	if v, ok := row["payee_id_number"].(string); ok {
		s.PayeeIDNumber = v
	}
	if v, ok := row["amount_cents"].(float64); ok {
		s.Amount = int64(v)
	} else if v, ok := row["amount_cents"].(string); ok {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			s.Amount = n
		}
	}
	if v, ok := row["direction"].(string); ok {
		s.Direction = v
	}
	if v, ok := row["summary"].(string); ok {
		s.Summary = v
	}
	if v, ok := row["remark"].(string); ok {
		s.Remark = v
	}
	if v, ok := row["channel"].(string); ok {
		s.Channel = v
	}
	if v, ok := row["transaction_no"].(string); ok {
		s.TransactionNo = v
	}
	if v, ok := row["source_file"].(string); ok {
		s.SourceFile = v
	}
	return s
}

func (h *Handler) queryColumnValueOptionsFromDuckDB(fs *FlowSession, column, searchLower string, limit int) []FlowValueOption {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	escapedTable := fmt.Sprintf(`"%s"`, fs.AnalysisTable)
	escapedCol := fmt.Sprintf(`"%s"`, column)
	valueExpr := fmt.Sprintf("TRIM(CAST(%s AS VARCHAR))", escapedCol)
	displayCol := displayNameColumnForValue(fs, column)
	displayExpr := ""
	if displayCol != "" {
		displayExpr = fmt.Sprintf("TRIM(CAST(%s AS VARCHAR))", fmt.Sprintf(`"%s"`, displayCol))
	}
	where := fmt.Sprintf("%s IS NOT NULL AND %s <> ''", valueExpr, valueExpr)
	if searchLower != "" {
		search := quoteDuckDBString(searchLower)
		if displayExpr != "" {
			where += fmt.Sprintf(" AND (contains(lower(%s), %s) OR contains(lower(%s), %s))", valueExpr, search, displayExpr, search)
		} else {
			where += fmt.Sprintf(" AND contains(lower(%s), %s)", valueExpr, search)
		}
	}
	selectName := "NULL AS name"
	groupBy := valueExpr
	if displayExpr != "" {
		selectName = fmt.Sprintf("min(nullif(%s, '')) AS name", displayExpr)
	}
	sql := fmt.Sprintf("SELECT %s AS value, %s FROM %s WHERE %s GROUP BY %s ORDER BY value LIMIT %d", valueExpr, selectName, escapedTable, where, groupBy, limit)
	rows, err := h.analysisEngine.ExecSQLJSON(ctx, sql)
	if err != nil {
		h.log.Warn().Err(err).Str("table", fs.AnalysisTable).Str("column", column).Str("display_column", displayCol).Msg("DuckDB列值查询失败")
		return nil
	}
	var options []FlowValueOption
	for _, row := range rows {
		value := strings.TrimSpace(toString(row["value"]))
		if value == "" {
			continue
		}
		name := strings.TrimSpace(toString(row["name"]))
		label := value
		if name != "" {
			label = fmt.Sprintf("%s（%s）", value, name)
		}
		options = append(options, FlowValueOption{Label: label, Value: value})
	}
	return options
}

func valuesToOptions(values []string) []FlowValueOption {
	options := make([]FlowValueOption, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			options = append(options, FlowValueOption{Label: value, Value: value})
		}
	}
	return options
}

func optionValues(options []FlowValueOption) []string {
	values := make([]string, 0, len(options))
	for _, option := range options {
		if option.Value != "" {
			values = append(values, option.Value)
		}
	}
	return values
}

func displayNameColumnForValue(fs *FlowSession, column string) string {
	if fs == nil {
		return ""
	}
	if isSameRawColumn(column, mappingSourceColumn(fs.Mapping, "付款方账号")) || isSourceAccountColumnName(column) {
		return firstExistingColumn(fs.Columns, mappingSourceColumn(fs.Mapping, "付款方户名"), "交易方户名", "付款方户名", "主体户名", "主体名称")
	}
	return ""
}

func isSameRawColumn(a, b string) bool {
	return normalizeRawColumnName(a) != "" && normalizeRawColumnName(a) == normalizeRawColumnName(b)
}

func isSourceAccountColumnName(column string) bool {
	switch normalizeRawColumnName(column) {
	case "交易方账户", "交易方账号", "交易账号", "交易卡号", "主体账号", "主体账户", "主体卡号", "付款方账号":
		return true
	default:
		return false
	}
}

func firstExistingColumn(columns []string, candidates ...string) string {
	for _, candidate := range candidates {
		candidate = normalizeRawColumnName(candidate)
		if candidate == "" {
			continue
		}
		for _, column := range columns {
			if normalizeRawColumnName(column) == candidate {
				return column
			}
		}
	}
	return ""
}

func quoteDuckDBString(s string) string {
	return `'` + strings.ReplaceAll(strings.ReplaceAll(s, "\\", "/"), `'`, `''`) + `'`
}

func cloneRawRow(row flow.RawRow) flow.RawRow {
	cloned := make(flow.RawRow, len(row))
	for k, v := range row {
		cloned[k] = v
	}
	return cloned
}

func rawValueForColumn(row flow.RawRow, column string) string {
	if val, ok := row[column]; ok {
		return val
	}
	normalizedColumn := normalizeRawColumnName(column)
	for key, val := range row {
		if normalizeRawColumnName(key) == normalizedColumn {
			return val
		}
	}
	return ""
}

func normalizeRawColumnName(column string) string {
	return strings.TrimPrefix(strings.TrimSpace(column), "\ufeff")
}

func collectColumnValuesForColumn(filePaths []string, column, searchLower string, limit, maxRows int) []string {
	seen := make(map[string]bool)
	var values []string
	rowsScanned := 0
	for _, path := range filePaths {
		_, _, _, _ = flow.ScanFileWithProgress(path, nil, func(row flow.RawRow) error {
			rowsScanned++
			val := strings.TrimSpace(rawValueForColumn(row, column))
			if val == "" {
				if maxRows > 0 && rowsScanned >= maxRows {
					return flow.ErrStopScan
				}
				return nil
			}
			if searchLower != "" && !strings.Contains(strings.ToLower(val), searchLower) {
				if maxRows > 0 && rowsScanned >= maxRows {
					return flow.ErrStopScan
				}
				return nil
			}
			if !seen[val] && len(values) < limit {
				seen[val] = true
				values = append(values, val)
			}
			if len(values) >= limit || (maxRows > 0 && rowsScanned >= maxRows) {
				return flow.ErrStopScan
			}
			return nil
		})
		if len(values) >= limit || (maxRows > 0 && rowsScanned >= maxRows) {
			break
		}
	}
	sort.Strings(values)
	return values
}

func collectColumnValuesFromRows(rows []flow.RawRow, column, searchLower string, limit int) []string {
	seen := make(map[string]bool)
	var values []string
	for _, row := range rows {
		val := strings.TrimSpace(rawValueForColumn(row, column))
		if val == "" {
			continue
		}
		if searchLower != "" && !strings.Contains(strings.ToLower(val), searchLower) {
			continue
		}
		if !seen[val] && len(values) < limit {
			seen[val] = true
			values = append(values, val)
		}
		if len(values) >= limit {
			break
		}
	}
	sort.Strings(values)
	return values
}

func collectColumnValuesFromRowsByColumn(rows []flow.RawRow, columns []string, limit int) map[string][]string {
	if len(rows) == 0 || len(columns) == 0 {
		return nil
	}
	if limit <= 0 {
		limit = maxCachedColumnValues
	}
	seenByColumn := make(map[string]map[string]bool, len(columns))
	valuesByColumn := make(map[string][]string, len(columns))
	for _, row := range rows {
		for _, column := range columns {
			val := strings.TrimSpace(rawValueForColumn(row, column))
			if val == "" {
				continue
			}
			seen := seenByColumn[column]
			if seen == nil {
				seen = make(map[string]bool)
				seenByColumn[column] = seen
			}
			if seen[val] || len(valuesByColumn[column]) >= limit {
				continue
			}
			seen[val] = true
			valuesByColumn[column] = append(valuesByColumn[column], val)
		}
	}
	for column := range valuesByColumn {
		sort.Strings(valuesByColumn[column])
	}
	return valuesByColumn
}

func cacheColumnValuesForColumn(h *Handler, sessionID, column string, values []string) {
	if len(values) == 0 {
		return
	}
	fs, ok := h.store.Get(sessionID)
	if !ok {
		return
	}
	if fs.ColumnValues == nil {
		fs.ColumnValues = make(map[string][]string)
	}
	fs.ColumnValues[column] = append([]string(nil), values...)
	h.store.Set(sessionID, fs)
}

func cachedColumnValues(columnValues map[string][]string, column string) ([]string, bool) {
	if len(columnValues) == 0 {
		return nil, false
	}
	if values, ok := columnValues[column]; ok {
		return values, true
	}
	normalizedColumn := normalizeRawColumnName(column)
	for key, values := range columnValues {
		if normalizeRawColumnName(key) == normalizedColumn {
			return values, true
		}
	}
	return nil, false
}

func (h *Handler) setImportProgress(id string, p *ImportProgress) {
	h.importProgMu.Lock()
	h.importProgress[id] = p
	h.importProgMu.Unlock()
}

func (h *Handler) getImportProgress(id string) *ImportProgress {
	h.importProgMu.Lock()
	p := h.importProgress[id]
	h.importProgMu.Unlock()
	return p
}

// ========== GET /api/flow/import-progress/:sessionId ==========

func (h *Handler) HandleFlowImportProgress(c *gin.Context) {
	sessionID := c.Param("sessionId")
	if sessionID == "" {
		c.JSON(400, gin.H{"status": "error", "error": "缺少sessionId"})
		return
	}
	prog := h.getImportProgress(sessionID)
	if prog == nil {
		c.JSON(200, gin.H{"status": "not_found"})
		return
	}
	prog.mu.Lock()
	resp := gin.H{
		"status":      prog.Status,
		"file_name":   prog.FileName,
		"files_total": prog.FilesTotal,
		"files_done":  prog.FilesDone,
		"percent":     prog.Percent,
		"rows_parsed": prog.RowsParsed,
		"rows_total":  prog.RowsTotal,
		"elapsed_ms":  prog.ElapsedMs,
		"eta_ms":      prog.EtaMs,
		"error":       prog.Error,
	}
	if prog.Result != nil {
		resp["result"] = prog.Result
	}
	prog.mu.Unlock()
	c.JSON(200, resp)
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
	fs.buildMu.Lock()
	defer fs.buildMu.Unlock()

	mapping := buildFieldMapping(payload)

	buildResult, formatWarnings := h.buildFlowFromSession(fs, mapping, payload)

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

	// Update session with build results for history
	fs.Rows = buildResult.CacheRows
	fs.Mapping = mapping
	fs.Nodes = 0
	fs.Edges = 0
	if buildResult.Graph != nil && buildResult.Graph.Nodes != nil {
		fs.Nodes = len(buildResult.Graph.Nodes)
	}
	if buildResult.Graph != nil && buildResult.Graph.Edges != nil {
		fs.Edges = len(buildResult.Graph.Edges)
	}
	fs.setPreload(nil)
	h.store.Set(fs.ID, fs)

	resp := gin.H{
		"nodes":      buildResult.Graph.Nodes,
		"edges":      buildResult.Graph.Edges,
		"meta":       buildResult.Graph.Meta,
		"columns":    buildResult.Columns,
		"preview":    buildResult.Preview,
		"rows":       buildResult.Rows,
		"session_id": sessionID,
		"summary":    buildResult.Summary,
	}
	if formatWarnings != nil {
		resp["format_warnings"] = formatWarnings
	}
	c.JSON(200, resp)

	if len(buildResult.CacheRows) > 0 {
		go h.preloadFlowSessionDetails(sessionID, buildResult.CacheRows, buildResult.Graph, map[string]interface{}{
			"source_filters":      payload["source_filters"],
			"target_filters":      payload["target_filters"],
			"detail_filters":      payload["detail_filters"],
			"source_label_values": payload["source_label_values"],
			"target_label_values": payload["target_label_values"],
			"directions":          payload["directions"],
			"start_date":          payload["start_date"],
			"end_date":            payload["end_date"],
		})
	}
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
	fs.buildMu.Lock()
	defer fs.buildMu.Unlock()

	edgeMapping := buildFieldMappingFromPayload(payload.SourceColumn, payload.SourceAccountCol, payload.SourceNameCol, payload.SourceIDCol,
		payload.TargetColumn, payload.TargetCardCol, payload.TargetNameCol, payload.TargetIDCol,
		payload.AmountColumn, payload.TimeColumn, payload.DirectionColumn,
		payload.SerialCol, payload.SummaryCol, payload.RemarkCol)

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

	if cached, ok := fs.getPreloadedEdgeDetail(flowFilterCacheKey(filterPayload), flowEdgeKey(payload.Source, payload.Target), payload.Limit); ok {
		c.JSON(200, cached.toResponse(payload.SessionID, payload.Source, payload.Target, payload.Limit))
		return
	}

	if h.analysisEngine != nil && h.analysisEngine.Available() && fs.AnalysisTable != "" {
		result, totalAmount, totalRows := h.queryEdgeDetailFromDuckDB(fs, edgeMapping, filterPayload, payload.Source, payload.Target, payload.Limit)
		if result != nil {
			columns := extractEdgeDetailColumns(result, fs.Columns)
			if totalAmount == 0 {
				for _, row := range result {
					if v, ok := row["交易金额"]; ok {
						if s, ok := v.(float64); ok {
							totalAmount += s
						}
					}
				}
			}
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
			return
		}
	}

	var result []map[string]interface{}
	var totalAmount float64
	totalRows := 0
	if len(fs.Rows) > 0 {
		for _, row := range fs.Rows {
			if !matchStandardRow(row, filterPayload) {
				continue
			}
			source, target := flowEndpoints(row)
			if source != payload.Source || target != payload.Target {
				continue
			}
			totalRows++
			totalAmount += flow.FormatAmount(row.Amount)
			if len(result) < payload.Limit {
				result = append(result, edgeDetailRowMap(row, source, target))
			}
		}
	} else {
		result, totalAmount, totalRows = h.scanEdgeDetailRows(fs, edgeMapping, filterPayload, payload.Source, payload.Target, payload.Limit)
	}

	columns := extractEdgeDetailColumns(result, fs.Columns)

	if totalAmount == 0 {
		for _, row := range result {
			if v, ok := row["交易金额"]; ok {
				if s, ok := v.(float64); ok {
					totalAmount += s
				}
			}
		}
	}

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

func (h *Handler) preloadFlowSessionDetails(sessionID string, rows []flow.StandardRow, graph *flow.FlowGraph, filterPayload map[string]interface{}) {
	if graph == nil || len(graph.Edges) == 0 || len(rows) == 0 {
		return
	}
	if len(rows) > maxPreloadDetailRows {
		return
	}
	fs, ok := h.store.Get(sessionID)
	if !ok {
		return
	}

	visibleEdges := make(map[string]bool, len(graph.Edges))
	for _, edge := range graph.Edges {
		visibleEdges[flowEdgeKey(edge.Source, edge.Target)] = true
	}
	if len(visibleEdges) == 0 {
		return
	}

	entries := make(map[string]*FlowEdgeDetailCache, len(visibleEdges))
	for _, row := range rows {
		source, target := flowEndpoints(row)
		key := flowEdgeKey(source, target)
		if !visibleEdges[key] {
			continue
		}
		entry := entries[key]
		if entry == nil {
			entry = &FlowEdgeDetailCache{}
			entries[key] = entry
		}
		entry.TotalRows++
		entry.Amount += flow.FormatAmount(row.Amount)
		if len(entry.Rows) < defaultEdgeDetailLimit {
			entry.Rows = append(entry.Rows, edgeDetailRowMap(row, source, target))
		}
	}

	for _, entry := range entries {
		entry.ReturnedRows = len(entry.Rows)
		entry.Truncated = entry.TotalRows > entry.ReturnedRows
		entry.Complete = entry.ReturnedRows >= entry.TotalRows
		entry.Columns = extractEdgeDetailColumns(entry.Rows, fs.Columns)
	}

	fs.setPreload(&FlowPreloadCache{
		FilterKey:   flowFilterCacheKey(filterPayload),
		EdgeDetails: entries,
	})
}

func (fs *FlowSession) setPreload(cache *FlowPreloadCache) {
	fs.preloadMu.Lock()
	defer fs.preloadMu.Unlock()
	fs.Preload = cache
}

func (fs *FlowSession) getPreloadedEdgeDetail(filterKey, edgeKey string, limit int) (*FlowEdgeDetailCache, bool) {
	fs.preloadMu.RLock()
	defer fs.preloadMu.RUnlock()
	if fs.Preload == nil || fs.Preload.FilterKey != filterKey {
		return nil, false
	}
	entry := fs.Preload.EdgeDetails[edgeKey]
	if entry == nil {
		return nil, false
	}
	if entry.Complete || limit <= len(entry.Rows) {
		return entry, true
	}
	return nil, false
}

func (entry *FlowEdgeDetailCache) toResponse(sessionID, source, target string, limit int) gin.H {
	rows := entry.Rows
	returnedRows := entry.ReturnedRows
	truncated := entry.Truncated
	if limit > 0 && len(rows) > limit {
		rows = rows[:limit]
		returnedRows = limit
		truncated = true
	}
	return gin.H{
		"job_id":        sessionID,
		"source":        source,
		"target":        target,
		"total_rows":    entry.TotalRows,
		"returned_rows": returnedRows,
		"amount":        entry.Amount,
		"columns":       entry.Columns,
		"rows":          rows,
		"truncated":     truncated,
		"preloaded":     true,
	}
}

func flowEdgeKey(source, target string) string {
	return source + "\x00" + target
}

func flowFilterCacheKey(payload map[string]interface{}) string {
	data, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	return string(data)
}

func edgeDetailRowMap(row flow.StandardRow, source, target string) map[string]interface{} {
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
	return m
}

func (h *Handler) scanEdgeDetailRows(fs *FlowSession, mapping []flow.FieldMapping, filterPayload map[string]interface{}, sourceID, targetID string, limit int) ([]map[string]interface{}, float64, int) {
	if len(fs.FilePaths) == 0 {
		return nil, 0, 0
	}
	if limit <= 0 {
		limit = defaultEdgeDetailLimit
	}
	var result []map[string]interface{}
	var totalAmount float64
	totalRows := 0
	h.streamStandardRows(fs, mapping, true, func(row flow.StandardRow) {
		if !matchStandardRow(row, filterPayload) {
			return
		}
		source, target := flowEndpoints(row)
		if source != sourceID || target != targetID {
			return
		}
		totalRows++
		totalAmount += flow.FormatAmount(row.Amount)
		if len(result) < limit {
			result = append(result, edgeDetailRowMap(row, source, target))
		}
	})
	return result, totalAmount, totalRows
}

func (h *Handler) queryEdgeDetailFromDuckDB(fs *FlowSession, mapping []flow.FieldMapping, filterPayload map[string]interface{}, sourceID, targetID string, limit int) ([]map[string]interface{}, float64, int) {
	if limit <= 0 {
		limit = defaultEdgeDetailLimit
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	q := newDuckDBGraphQuery(fs.AnalysisTable, fs.Columns, mapping, filterPayload, h.directionStore)
	if q == nil {
		return nil, 0, 0
	}
	where := q.whereClause()
	amountExpr := fmt.Sprintf("TRY_CAST(%s AS DOUBLE)", q.quote(q.amountCol))
	sql := fmt.Sprintf(`
		WITH filtered AS (
			SELECT
				*,
				%s AS __flow_source,
				%s AS __flow_target,
				%s AS __flow_amount
			FROM %s
			%s
		),
		matched AS (
			SELECT *
			FROM filtered
			WHERE __flow_source = %s AND __flow_target = %s
		)
		SELECT
			*,
			COUNT(*) OVER() AS __detail_total_rows,
			COALESCE(SUM(__flow_amount) OVER(), 0) AS __detail_total_amount
		FROM matched
		LIMIT %d
	`, q.caseByDirection(q.sourceExpr(), q.targetExpr()),
		q.caseByDirection(q.targetExpr(), q.sourceExpr()),
		amountExpr,
		q.quote(q.tableName),
		where,
		quoteDuckDBString(flow.CleanText(sourceID)),
		quoteDuckDBString(flow.CleanText(targetID)),
		limit)
	rows, err := h.analysisEngine.ExecSQLJSON(ctx, sql)
	if err != nil {
		h.log.Warn().Err(err).Str("session_id", fs.ID).Str("table", fs.AnalysisTable).Msg("DuckDB边详情查询失败，回退到文件扫描")
		return nil, 0, 0
	}
	if len(rows) == 0 {
		return []map[string]interface{}{}, 0, 0
	}

	var result []map[string]interface{}
	var totalAmount float64
	totalRows := 0

	for _, duckRow := range rows {
		if totalRows == 0 {
			totalRows = getInt(duckRow, "__detail_total_rows")
			totalAmount = getFloat(duckRow, "__detail_total_amount")
		}
		raw := duckRowToRawRow(duckRow)
		dropInternalDuckDBColumns(raw)
		row, err := flow.StandardizeRow(raw, mapping, "")
		if err != nil {
			continue
		}
		row.Direction = h.directionStore.Normalize(row.Direction)
		source, target := flowEndpoints(row)
		result = append(result, edgeDetailRowMap(row, source, target))
	}

	return result, totalAmount, totalRows
}

func dropInternalDuckDBColumns(row flow.RawRow) {
	for key := range row {
		if strings.HasPrefix(key, "__flow_") || strings.HasPrefix(key, "__detail_") {
			delete(row, key)
		}
	}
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
	if payload.Limit <= 0 {
		payload.Limit = 2000
	}
	if payload.Limit > 5000 {
		payload.Limit = 5000
	}

	searchLower := strings.ToLower(strings.TrimSpace(payload.Search))

	if h.analysisEngine != nil && h.analysisEngine.Available() {
		if fs.AnalysisTable != "" {
			options := h.queryColumnValueOptionsFromDuckDB(fs, payload.Column, searchLower, payload.Limit)
			if len(options) > 0 {
				c.JSON(200, gin.H{"values": optionValues(options), "options": options, "session_id": payload.SessionID, "duckdb": true})
				return
			}
		}
		c.JSON(200, gin.H{"values": []string{}, "options": []FlowValueOption{}, "session_id": payload.SessionID})
		return
	}

	if cached, ok := cachedColumnValues(fs.ColumnValues, payload.Column); ok {
		var values []string
		for _, val := range cached {
			if searchLower != "" && !strings.Contains(strings.ToLower(val), searchLower) {
				continue
			}
			if len(values) < payload.Limit {
				values = append(values, val)
			}
		}
		if searchLower != "" && len(values) > 0 {
			c.JSON(200, gin.H{"values": values, "options": valuesToOptions(values), "session_id": payload.SessionID, "cached": true})
			return
		}
		if searchLower == "" && (len(values) >= payload.Limit || len(fs.FilePaths) == 0) {
			c.JSON(200, gin.H{"values": values, "options": valuesToOptions(values), "session_id": payload.SessionID, "cached": true})
			return
		}
	}

	if len(fs.FilePaths) > 0 {
		values := collectColumnValuesForColumn(fs.FilePaths, payload.Column, searchLower, payload.Limit, maxFlowValueScanRows)
		if len(values) > 0 {
			if searchLower == "" {
				cacheColumnValuesForColumn(h, payload.SessionID, payload.Column, values)
			}
			c.JSON(200, gin.H{"values": values, "options": valuesToOptions(values), "session_id": payload.SessionID})
			return
		}
	}

	if len(fs.RawRows) > 0 {
		values := collectColumnValuesFromRows(fs.RawRows, payload.Column, searchLower, payload.Limit)
		c.JSON(200, gin.H{"values": values, "options": valuesToOptions(values), "session_id": payload.SessionID})
		return
	}

	c.JSON(200, gin.H{
		"values":     []string{},
		"options":    []FlowValueOption{},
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

	if len(fs.ColumnValues) > 0 {
		if cached, ok := cachedColumnValues(fs.ColumnValues, payload.Column); ok {
			for _, val := range cached {
				recordUnknownDirectionValue(strings.TrimSpace(val), h.directionStore, seen, &unknown)
			}
			c.JSON(200, gin.H{
				"unknown_values": unknown,
				"session_id":     payload.SessionID,
				"cached":         true,
			})
			return
		}
	}

	values := collectColumnValuesForColumn(fs.FilePaths, payload.Column, "", 100, maxFlowValueScanRows)
	for _, val := range values {
		recordUnknownDirectionValue(strings.TrimSpace(val), h.directionStore, seen, &unknown)
	}
	if len(values) > 0 {
		cacheColumnValuesForColumn(h, payload.SessionID, payload.Column, values)
	}

	c.JSON(200, gin.H{
		"unknown_values": unknown,
		"session_id":     payload.SessionID,
	})
}

func recordUnknownDirectionValue(val string, ds *flow.DirectionStore, seen map[string]bool, unknown *[]string) {
	if val == "" {
		return
	}
	normalized := ds.Normalize(val)
	if normalized == "进" || normalized == "出" {
		return
	}
	if seen[val] {
		return
	}
	seen[val] = true
	*unknown = append(*unknown, val)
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
	RowsRead    int      `json:"rows_read"`
	RowsValid   int      `json:"rows_valid"`
	InvalidDir  []string `json:"invalid_direction_values,omitempty"`
	InvalidTime int      `json:"invalid_time_count"`
	InvalidAmt  int      `json:"invalid_amount_count"`
	EmptyDir    int      `json:"empty_direction_count"`
	EmptyTime   int      `json:"empty_time_count"`
	EmptyAmt    int      `json:"empty_amount_count"`
}

func standardizeRawRows(rawRows []flow.RawRow, mapping []flow.FieldMapping, ds *flow.DirectionStore) []flow.StandardRow {
	return standardizeRawRowsInternal(rawRows, mapping, ds, true)
}

func standardizeRawRowsNoRawData(rawRows []flow.RawRow, mapping []flow.FieldMapping, ds *flow.DirectionStore) []flow.StandardRow {
	return standardizeRawRowsInternal(rawRows, mapping, ds, false)
}

func standardizeRawRowsInternal(rawRows []flow.RawRow, mapping []flow.FieldMapping, ds *flow.DirectionStore, keepRawData bool) []flow.StandardRow {
	if len(rawRows) == 0 {
		return nil
	}
	numWorkers := 8
	if len(rawRows) < 10000 {
		numWorkers = 1
	}
	chunkSize := (len(rawRows) + numWorkers - 1) / numWorkers
	type chunkResult struct {
		rows []flow.StandardRow
	}
	results := make([]chunkResult, numWorkers)

	var wg sync.WaitGroup
	for w := 0; w < numWorkers; w++ {
		start := w * chunkSize
		end := start + chunkSize
		if end > len(rawRows) {
			end = len(rawRows)
		}
		if start >= end {
			continue
		}
		wg.Add(1)
		go func(workerIdx, start, end int) {
			defer wg.Done()
			r := chunkResult{rows: make([]flow.StandardRow, 0, end-start)}
			for i := start; i < end; i++ {
				row, err := flow.StandardizeRow(rawRows[i], mapping, "")
				if err != nil {
					continue
				}
				if !keepRawData {
					row.RawData = nil
				}
				row.Direction = ds.Normalize(row.Direction)
				r.rows = append(r.rows, row)
			}
			results[workerIdx] = r
		}(w, start, end)
	}
	wg.Wait()

	var allRows []flow.StandardRow
	for _, r := range results {
		allRows = append(allRows, r.rows...)
	}
	return allRows
}

func (h *Handler) readAndStandardize(fs *FlowSession, mapping []flow.FieldMapping) ([]flow.StandardRow, *FormatWarnings) {
	if len(fs.Rows) > 0 {
		return fs.Rows, nil
	}
	var allRows []flow.StandardRow
	warnings := &FormatWarnings{}
	invalidDir := make(map[string]bool)
	for _, path := range fs.FilePaths {
		sourceFile := filepath.Base(path)
		_, _, _, err := flow.ScanFileWithProgress(path, nil, func(raw flow.RawRow) error {
			warnings.RowsRead++
			row, err := flow.StandardizeRow(raw, mapping, sourceFile)
			if err != nil {
				recordFormatWarning(warnings, invalidDir, err)
				return nil
			}
			row.Direction = h.directionStore.Normalize(row.Direction)
			row.RawData = nil
			allRows = append(allRows, row)
			warnings.RowsValid++
			return nil
		})
		if err != nil {
			continue
		}
	}
	if warnings.RowsRead == 0 {
		return allRows, nil
	}
	if len(invalidDir) > 0 {
		for v := range invalidDir {
			warnings.InvalidDir = append(warnings.InvalidDir, v)
		}
		sort.Strings(warnings.InvalidDir)
	}
	if warnings.RowsValid == warnings.RowsRead && warnings.EmptyDir == 0 && warnings.EmptyTime == 0 && warnings.EmptyAmt == 0 && warnings.InvalidTime == 0 && warnings.InvalidAmt == 0 {
		return allRows, nil
	}
	return allRows, warnings
}

func recordFormatWarning(w *FormatWarnings, invalidDir map[string]bool, err error) {
	errMsg := err.Error()
	switch {
	case strings.HasPrefix(errMsg, "收支方向为空"):
		w.EmptyDir++
	case strings.HasPrefix(errMsg, "未知方向"):
		dirVal := strings.TrimPrefix(errMsg, "未知方向: ")
		if dirVal != "" && dirVal != errMsg {
			invalidDir[dirVal] = true
		}
	case strings.HasPrefix(errMsg, "交易时间为空"):
		w.EmptyTime++
	case strings.HasPrefix(errMsg, "交易时间解析失败"):
		w.InvalidTime++
	case strings.HasPrefix(errMsg, "交易金额为空"):
		w.EmptyAmt++
	case strings.HasPrefix(errMsg, "交易金额解析失败"):
		w.InvalidAmt++
	}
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
	if len(rows) == 0 {
		return rows
	}
	filtered := make([]flow.StandardRow, 0, len(rows))
	for _, row := range rows {
		if matchFlowBuildPayload(row, payload) {
			filtered = append(filtered, row)
		}
	}
	return filtered
}

func matchStandardRow(row flow.StandardRow, payload map[string]interface{}) bool {
	return matchFlowBuildPayload(row, payload)
}

func applyDetailFilters(rows []flow.StandardRow, payload map[string]interface{}) []flow.StandardRow {
	detailFilters, _ := payload["detail_filters"].([]interface{})
	if !hasFilter(detailFilters) {
		return rows
	}
	var filtered []flow.StandardRow
	for _, row := range rows {
		if matchDetailFilters(row, payload) {
			filtered = append(filtered, row)
		}
	}
	return filtered
}

func matchDetailFilters(row flow.StandardRow, payload map[string]interface{}) bool {
	detailFilters, _ := payload["detail_filters"].([]interface{})
	for _, item := range detailFilters {
		f, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		column, _ := f["column"].(string)
		rawColumn, _ := f["raw_column"].(string)
		values := filterEntryValues(f)
		if strings.TrimSpace(column) == "" && strings.TrimSpace(rawColumn) == "" {
			continue
		}
		if len(values) == 0 {
			continue
		}
		candidates := sideFilterCandidates(row, strings.TrimSpace(column), strings.TrimSpace(rawColumn), true)
		matched := anyCandidateMatches(candidates, values)
		if detailFilterMatchMode(f) == "fuzzy" && detailFilterAllowsFuzzy(column, rawColumn) {
			matched = anyCandidateContains(candidates, values)
		}
		if len(candidates) == 0 || !matched {
			return false
		}
	}
	return true
}

func standardRowValue(row flow.StandardRow, column string) string {
	if row.RawData != nil {
		if val := rawValueForColumn(row.RawData, column); val != "" {
			return val
		}
	}
	switch normalizeRawColumnName(column) {
	case "交易时间":
		return row.TransactionTime
	case "付款方户名", "交易方户名":
		return row.PayerName
	case "付款方账号", "交易账号", "交易方账户", "交易方账号", "交易卡号":
		return row.PayerAccount
	case "付款方证件号", "交易方身份证号", "交易方证件号码":
		return row.PayerIDNumber
	case "收款方户名", "对手户名":
		return row.PayeeName
	case "收款方账号", "交易对手账卡号", "对手账卡号", "对手账号":
		return row.PayeeAccount
	case "收款方证件号", "对手身份证号":
		return row.PayeeIDNumber
	case "交易金额":
		return strconv.FormatFloat(flow.FormatAmount(row.Amount), 'f', 2, 64)
	case "收支方向", "收付标志":
		return row.Direction
	case "交易摘要", "摘要说明", "摘要":
		return row.Summary
	case "交易备注", "备注":
		return row.Remark
	case "交易流水号":
		return row.TransactionNo
	case "来源文件":
		return row.SourceFile
	default:
		return ""
	}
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
	return "未知主体"
}

func previewRows(rows []flow.StandardRow, sourceColumns []string, maxRows int) ([]flow.RawRow, []string) {
	if len(rows) == 0 {
		return nil, nil
	}
	if maxRows <= 0 || maxRows > len(rows) {
		maxRows = len(rows)
	}
	preview := make([]flow.RawRow, 0, maxRows)
	for i := 0; i < maxRows; i++ {
		source, target := flowEndpoints(rows[i])
		mapped := edgeDetailRowMap(rows[i], source, target)
		row := make(flow.RawRow, len(mapped))
		for key, val := range mapped {
			row[key] = strings.TrimSpace(toString(val))
		}
		preview = append(preview, row)
	}
	cols := make([]string, 0, len(flow.StandardFields))
	cols = append(cols, flow.StandardFields...)
	sourceCols := make(map[string]bool)
	for _, column := range sourceColumns {
		sourceCols[column] = true
	}
	if len(sourceCols) == 0 && len(preview) > 0 {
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

func extractEdgeDetailColumns(rows []map[string]interface{}, sourceColumns []string) []string {
	if len(rows) == 0 {
		return nil
	}
	available := make(map[string]bool, len(rows[0]))
	for key := range rows[0] {
		available[key] = true
	}

	var cols []string
	seen := make(map[string]bool)
	add := func(column string) {
		if column == "" || seen[column] || !available[column] {
			return
		}
		seen[column] = true
		cols = append(cols, column)
	}

	for _, column := range sourceColumns {
		add(column)
	}

	derivedColumns := []string{"流向源", "流向目标"}
	for _, column := range derivedColumns {
		add(column)
	}

	var rest []string
	for key := range rows[0] {
		if !seen[key] {
			rest = append(rest, key)
		}
	}
	sort.Strings(rest)
	cols = append(cols, rest...)
	return cols
}

func extractColumns(rows []map[string]interface{}) []string {
	if len(rows) == 0 {
		return nil
	}
	var cols []string
	for key := range rows[0] {
		cols = append(cols, key)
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

func toString(value interface{}) string {
	switch v := value.(type) {
	case string:
		return v
	case fmt.Stringer:
		return v.String()
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(v), 'f', -1, 32)
	case bool:
		if v {
			return "true"
		}
		return "false"
	default:
		if value == nil {
			return ""
		}
		return fmt.Sprintf("%v", value)
	}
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
