package app

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"etl-flow/internal/flow"
)

const maxSessionRowsInMemory = 100000
const cacheAmountCentsColumn = "__amount_cents"

type flowBuildResult struct {
	Graph     *flow.FlowGraph
	Summary   flow.Summary
	Preview   []flow.RawRow
	Columns   []string
	Rows      int
	CacheRows []flow.StandardRow
}

type flowGraphAccumulator struct {
	nodes        map[string]*flow.FlowNode
	edges        map[string]*flow.FlowEdge
	maxEdges     int
	previewLimit int
	sourceCols   []string
	preview      []flow.RawRow
	summary      flow.Summary
}

func newFlowGraphAccumulator(maxEdges int, sourceCols []string, previewLimit int) *flowGraphAccumulator {
	return &flowGraphAccumulator{
		nodes:        make(map[string]*flow.FlowNode),
		edges:        make(map[string]*flow.FlowEdge),
		maxEdges:     maxEdges,
		previewLimit: previewLimit,
		sourceCols:   append([]string(nil), sourceCols...),
	}
}

func (a *flowGraphAccumulator) add(row flow.StandardRow) {
	a.summary.TotalRows++
	amount := flow.FormatAmount(row.Amount)
	a.summary.TotalAmount += amount
	if row.Direction == "进" {
		a.summary.InCount++
		a.summary.InAmount += amount
	} else if row.Direction == "出" {
		a.summary.OutCount++
		a.summary.OutAmount += amount
	}
	if row.TransactionTime != "" {
		if a.summary.StartTime == "" || row.TransactionTime < a.summary.StartTime {
			a.summary.StartTime = row.TransactionTime
		}
		if a.summary.EndTime == "" || row.TransactionTime > a.summary.EndTime {
			a.summary.EndTime = row.TransactionTime
		}
	}

	sourceID, targetID := flowEndpoints(row)
	if len(a.preview) < a.previewLimit {
		a.preview = append(a.preview, standardRowPreview(row, sourceID, targetID))
	}
	if row.Direction != "进" && row.Direction != "出" {
		return
	}
	if sourceID == "" || targetID == "" || sourceID == targetID {
		return
	}

	source := a.node(sourceID, row)
	target := a.node(targetID, row)
	if row.Direction == "出" {
		source.AmountOut += amount
		source.TxCount++
		source.OutCount++
	} else {
		source.AmountIn += amount
		source.TxCount++
		source.InCount++
	}
	updateFlowNodeIdentity(source, row, sourceID)
	updateFlowNodeIdentity(target, row, targetID)
	if row.TransactionTime != "" {
		if source.FirstTime == "" || row.TransactionTime < source.FirstTime {
			source.FirstTime = row.TransactionTime
		}
		if source.LastTime == "" || row.TransactionTime > source.LastTime {
			source.LastTime = row.TransactionTime
		}
	}

	key := flowEdgeKey(sourceID, targetID)
	edge := a.edges[key]
	if edge == nil {
		edge = &flow.FlowEdge{
			ID:     fmt.Sprintf("edge-%s-%s", sourceID, targetID),
			Source: sourceID,
			Target: targetID,
		}
		a.edges[key] = edge
	}
	edge.Amount += amount
	edge.TxCount++
	if amount > edge.MaxAmount {
		edge.MaxAmount = amount
	}
	if row.TransactionTime != "" {
		if edge.FirstTime == "" || row.TransactionTime < edge.FirstTime {
			edge.FirstTime = row.TransactionTime
		}
		if edge.LastTime == "" || row.TransactionTime > edge.LastTime {
			edge.LastTime = row.TransactionTime
		}
	}
}

func (a *flowGraphAccumulator) node(id string, row flow.StandardRow) *flow.FlowNode {
	node := a.nodes[id]
	if node != nil {
		return node
	}
	node = &flow.FlowNode{
		ID:    id,
		Label: flowNodeLabel(row, id),
		Role:  "entity",
		Tags:  []string{},
	}
	a.nodes[id] = node
	return node
}

func (a *flowGraphAccumulator) finish() *flow.FlowGraph {
	for _, edge := range a.edges {
		if edge.TxCount > 0 {
			edge.AvgAmount = edge.Amount / float64(edge.TxCount)
		}
		edge.Label = fmt.Sprintf("%.2f (%d笔)", edge.Amount, edge.TxCount)
	}
	for _, node := range a.nodes {
		node.Degree = node.InCount + node.OutCount
	}

	nodes := make([]flow.FlowNode, 0, len(a.nodes))
	for _, node := range a.nodes {
		item := *node
		if item.AccountName != "" && item.Label == item.ID {
			item.Label = item.AccountName
		}
		nodes = append(nodes, item)
	}
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].ID < nodes[j].ID })

	edges := make([]flow.FlowEdge, 0, len(a.edges))
	for _, edge := range a.edges {
		edges = append(edges, *edge)
	}
	sort.Slice(edges, func(i, j int) bool { return edges[i].Amount > edges[j].Amount })

	truncated := false
	if a.maxEdges > 0 && len(edges) > a.maxEdges {
		edges = edges[:a.maxEdges]
		truncated = true
	}

	connected := make(map[string]bool, len(edges)*2)
	for _, edge := range edges {
		connected[edge.Source] = true
		connected[edge.Target] = true
	}
	filteredNodes := make([]flow.FlowNode, 0, len(connected))
	for _, node := range nodes {
		if connected[node.ID] {
			filteredNodes = append(filteredNodes, node)
		}
	}

	return &flow.FlowGraph{
		Nodes: filteredNodes,
		Edges: edges,
		Meta: map[string]interface{}{
			"total_nodes":    len(a.nodes),
			"total_edges":    len(a.edges),
			"rendered_nodes": len(filteredNodes),
			"rendered_edges": len(edges),
			"truncated":      truncated,
			"edge_limit":     a.maxEdges,
		},
	}
}

func (h *Handler) buildFlowFromSession(fs *FlowSession, mapping []flow.FieldMapping, payload map[string]interface{}) (*flowBuildResult, *FormatWarnings) {
	acc := newFlowGraphAccumulator(determineFlowMaxEdges(payload), fs.Columns, 200)
	cacheKey := standardCacheKey(mapping)
	cacheRows := make([]flow.StandardRow, 0, minInt(maxSessionRowsInMemory, maxInt(fs.TotalRows, 0)))
	cacheEnabled := fs.TotalRows <= maxSessionRowsInMemory
	if len(fs.Rows) == 0 && fs.StandardCachePath != "" && fs.StandardCacheKey == cacheKey && fileExists(fs.StandardCachePath) {
		h.streamStandardCacheRows(fs.StandardCachePath, func(row flow.StandardRow) {
			if matchFlowBuildPayload(row, payload) {
				acc.add(row)
			}
		})
		return &flowBuildResult{
			Graph:     acc.finish(),
			Summary:   acc.summary,
			Preview:   acc.preview,
			Columns:   previewColumnsFromRows(acc.preview, fs.Columns),
			Rows:      acc.summary.TotalRows,
			CacheRows: nil,
		}, nil
	}
	if len(fs.Rows) > 0 {
		cacheEnabled = len(fs.Rows) <= maxSessionRowsInMemory
		for _, row := range fs.Rows {
			if matchFlowBuildPayload(row, payload) {
				acc.add(row)
			}
		}
		if cacheEnabled {
			cacheRows = append(cacheRows, fs.Rows...)
		}
		return &flowBuildResult{
			Graph:     acc.finish(),
			Summary:   acc.summary,
			Preview:   acc.preview,
			Columns:   previewColumnsFromRows(acc.preview, fs.Columns),
			Rows:      acc.summary.TotalRows,
			CacheRows: cacheRows,
		}, nil
	}

	warnings := &FormatWarnings{}
	invalidDir := make(map[string]bool)
	var cacheFile *os.File
	var cacheWriter *csv.Writer
	cachePath := ""
	if !cacheEnabled {
		cachePath = h.standardCachePath(fs)
		if err := os.MkdirAll(filepath.Dir(cachePath), 0755); err == nil {
			if f, err := os.Create(cachePath); err == nil {
				cacheFile = f
				cacheWriter = csv.NewWriter(f)
				_ = cacheWriter.Write(standardCacheHeaders())
			}
		}
	}
	for _, path := range fs.FilePaths {
		sourceFile := filepath.Base(path)
		_, _, _, err := flow.ScanFileWithProgress(path, nil, func(raw flow.RawRow) error {
			warnings.RowsRead++
			row, err := flow.StandardizeRow(raw, mapping, sourceFile)
			if err != nil {
				recordFormatWarning(warnings, invalidDir, err)
				cacheEnabled = false
				return nil
			}
			row.Direction = h.directionStore.Normalize(row.Direction)
			warnings.RowsValid++
			if cacheEnabled {
				cached := row
				cached.RawData = nil
				cacheRows = append(cacheRows, cached)
				if len(cacheRows) > maxSessionRowsInMemory {
					cacheEnabled = false
					cacheRows = nil
				}
			}
			if cacheWriter != nil {
				_ = cacheWriter.Write(standardCacheRecord(row))
			}
			if matchFlowBuildPayload(row, payload) {
				acc.add(row)
			}
			return nil
		})
		if err != nil {
			continue
		}
	}
	if cacheWriter != nil {
		cacheWriter.Flush()
	}
	if cacheFile != nil {
		_ = cacheFile.Close()
	}
	if warnings.RowsRead == 0 {
		if cachePath != "" {
			_ = os.Remove(cachePath)
		}
		return &flowBuildResult{
			Graph:     acc.finish(),
			Summary:   acc.summary,
			Preview:   acc.preview,
			Columns:   previewColumnsFromRows(acc.preview, fs.Columns),
			Rows:      acc.summary.TotalRows,
			CacheRows: cacheRows,
		}, nil
	}
	if len(invalidDir) > 0 {
		for v := range invalidDir {
			warnings.InvalidDir = append(warnings.InvalidDir, v)
		}
		sort.Strings(warnings.InvalidDir)
	}
	if warnings.RowsValid != warnings.RowsRead || warnings.EmptyDir != 0 || warnings.EmptyTime != 0 || warnings.EmptyAmt != 0 || warnings.InvalidTime != 0 || warnings.InvalidAmt != 0 {
		if cachePath != "" {
			_ = os.Remove(cachePath)
		}
		return nil, warnings
	}
	if !cacheEnabled {
		cacheRows = nil
	}
	if cachePath != "" && fileExists(cachePath) {
		fs.StandardCachePath = cachePath
		fs.StandardCacheKey = cacheKey
	}
	return &flowBuildResult{
		Graph:     acc.finish(),
		Summary:   acc.summary,
		Preview:   acc.preview,
		Columns:   previewColumnsFromRows(acc.preview, fs.Columns),
		Rows:      acc.summary.TotalRows,
		CacheRows: cacheRows,
	}, nil
}

func determineFlowMaxEdges(payload map[string]interface{}) int {
	maxEdges := 600
	sourceFilters, _ := payload["source_filters"].([]interface{})
	targetFilters, _ := payload["target_filters"].([]interface{})
	detailFilters, _ := payload["detail_filters"].([]interface{})
	startDate, _ := payload["start_date"].(string)
	endDate, _ := payload["end_date"].(string)
	if me, ok := payload["max_edges"].(float64); ok && me > 0 {
		return int(me)
	}
	if hasFilter(sourceFilters) || hasFilter(targetFilters) || hasFilter(detailFilters) ||
		strings.TrimSpace(startDate) != "" || strings.TrimSpace(endDate) != "" {
		maxEdges = 5000
	}
	return maxEdges
}

func matchFlowBuildPayload(row flow.StandardRow, payload map[string]interface{}) bool {
	if !matchDirectionPayload(row, payload) {
		return false
	}
	if !matchTimePayload(row, payload) {
		return false
	}
	if !matchSideFilterPayload(row, "source_filters", true, payload) {
		return false
	}
	if !matchSideFilterPayload(row, "target_filters", false, payload) {
		return false
	}
	return matchDetailFilters(row, payload)
}

func matchDirectionPayload(row flow.StandardRow, payload map[string]interface{}) bool {
	dirs, _ := payload["directions"].([]interface{})
	if len(dirs) == 0 {
		return true
	}
	for _, d := range dirs {
		if s, ok := d.(string); ok && s == row.Direction {
			return true
		}
	}
	return false
}

func matchTimePayload(row flow.StandardRow, payload map[string]interface{}) bool {
	if startDate, ok := payload["start_date"].(string); ok && strings.TrimSpace(startDate) != "" {
		if row.TransactionTime == "" || row.TransactionTime < flowStartBound(startDate) {
			return false
		}
	}
	if endDate, ok := payload["end_date"].(string); ok && strings.TrimSpace(endDate) != "" {
		if row.TransactionTime == "" || row.TransactionTime > flowEndBound(endDate) {
			return false
		}
	}
	return true
}

func matchSideFilterPayload(row flow.StandardRow, key string, sourceSide bool, payload map[string]interface{}) bool {
	items, _ := payload[key].([]interface{})
	if len(items) == 0 {
		return true
	}
	for _, item := range items {
		entry, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		values := filterEntryValues(entry)
		if len(values) == 0 {
			continue
		}
		column, _ := entry["column"].(string)
		rawColumn, _ := entry["raw_column"].(string)
		candidates := sideFilterCandidates(row, strings.TrimSpace(column), strings.TrimSpace(rawColumn), sourceSide)
		if len(candidates) == 0 || !anyCandidateMatches(candidates, values) {
			return false
		}
	}
	return true
}

func filterValues(raw interface{}) []string {
	items, _ := raw.([]interface{})
	var values []string
	for _, item := range items {
		f, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		vals, _ := f["values"].([]interface{})
		for _, v := range vals {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				values = append(values, s)
			}
		}
	}
	return values
}

func filterEntryValues(entry map[string]interface{}) []string {
	vals, _ := entry["values"].([]interface{})
	var values []string
	for _, v := range vals {
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			values = append(values, s)
		}
	}
	return values
}

func sideFilterCandidates(row flow.StandardRow, column, rawColumn string, sourceSide bool) []string {
	var candidates []string
	add := func(value string) {
		value = strings.TrimSpace(value)
		if value != "" {
			candidates = append(candidates, value)
		}
	}
	if column != "" && column != "source" && column != "target" {
		add(standardRowValue(row, column))
	}
	if rawColumn != "" && rawColumn != column {
		add(standardRowValue(row, rawColumn))
	}
	if len(candidates) > 0 {
		return candidates
	}
	sourceID, targetID := flowEndpoints(row)
	if sourceSide {
		add(sourceID)
		if row.Direction == "出" {
			add(row.PayerAccount)
			add(row.PayerName)
			add(row.PayerIDNumber)
		} else {
			add(row.PayeeAccount)
			add(row.PayeeName)
			add(row.PayeeIDNumber)
		}
	} else {
		add(targetID)
		if row.Direction == "出" {
			add(row.PayeeAccount)
			add(row.PayeeName)
			add(row.PayeeIDNumber)
		} else {
			add(row.PayerAccount)
			add(row.PayerName)
			add(row.PayerIDNumber)
		}
	}
	return candidates
}

func anyCandidateMatches(candidates, values []string) bool {
	for _, expected := range values {
		cleanExpected := flow.CleanText(expected)
		for _, candidate := range candidates {
			if flow.CleanText(candidate) == cleanExpected {
				return true
			}
		}
	}
	return false
}

func flowStartBound(value string) string {
	value = strings.TrimSpace(value)
	if len(value) <= len("2006-01-02") {
		return value + " 00:00:00"
	}
	return value
}

func flowEndBound(value string) string {
	value = strings.TrimSpace(value)
	if len(value) <= len("2006-01-02") {
		return value + " 23:59:59"
	}
	return value
}

func standardRowPreview(row flow.StandardRow, source, target string) flow.RawRow {
	mapped := edgeDetailRowMap(row, source, target)
	preview := make(flow.RawRow, len(mapped))
	for key, val := range mapped {
		preview[key] = strings.TrimSpace(toString(val))
	}
	return preview
}

func previewColumnsFromRows(rows []flow.RawRow, sourceColumns []string) []string {
	if len(rows) == 0 {
		return nil
	}
	cols := make([]string, 0, len(flow.StandardFields)+len(sourceColumns))
	cols = append(cols, flow.StandardFields...)
	seen := make(map[string]bool, len(cols)+len(sourceColumns))
	for _, col := range cols {
		seen[col] = true
	}
	add := func(col string) {
		if col == "" || seen[col] {
			return
		}
		seen[col] = true
		cols = append(cols, col)
	}
	for _, col := range sourceColumns {
		if _, ok := rows[0][col]; ok {
			add(col)
		}
	}
	var rest []string
	for col := range rows[0] {
		if !seen[col] {
			rest = append(rest, col)
		}
	}
	sort.Strings(rest)
	for _, col := range rest {
		add(col)
	}
	return cols
}

func flowNodeLabel(row flow.StandardRow, nodeID string) string {
	if row.PayerAccount != "" && flow.CleanText(row.PayerAccount) == nodeID {
		return row.PayerName
	}
	if row.PayeeAccount != "" && flow.CleanText(row.PayeeAccount) == nodeID {
		return row.PayeeName
	}
	if row.PayerIDNumber != "" && flow.CleanText(row.PayerIDNumber) == nodeID {
		return row.PayerName
	}
	if row.PayeeIDNumber != "" && flow.CleanText(row.PayeeIDNumber) == nodeID {
		return row.PayeeName
	}
	if row.PayerName != "" && flow.CleanText(row.PayerName) == nodeID {
		return row.PayerName
	}
	if row.PayeeName != "" && flow.CleanText(row.PayeeName) == nodeID {
		return row.PayeeName
	}
	return nodeID
}

func updateFlowNodeIdentity(node *flow.FlowNode, row flow.StandardRow, nodeID string) {
	if row.PayerAccount != "" && nodeID == flow.CleanText(row.PayerAccount) {
		if node.AccountNo == "" {
			node.AccountNo = row.PayerAccount
		}
		if node.AccountName == "" {
			node.AccountName = row.PayerName
		}
		if node.IDNumber == "" {
			node.IDNumber = row.PayerIDNumber
		}
	}
	if row.PayeeAccount != "" && nodeID == flow.CleanText(row.PayeeAccount) {
		if node.AccountNo == "" {
			node.AccountNo = row.PayeeAccount
		}
		if node.AccountName == "" {
			node.AccountName = row.PayeeName
		}
		if node.IDNumber == "" {
			node.IDNumber = row.PayeeIDNumber
		}
	}
}

func (h *Handler) streamStandardRows(fs *FlowSession, mapping []flow.FieldMapping, keepRaw bool, fn func(flow.StandardRow)) (int, int) {
	if len(fs.Rows) > 0 {
		for _, row := range fs.Rows {
			fn(row)
		}
		return len(fs.Rows), len(fs.Rows)
	}
	if fs.StandardCachePath != "" && fs.StandardCacheKey == standardCacheKey(mapping) && fileExists(fs.StandardCachePath) {
		count := h.streamStandardCacheRows(fs.StandardCachePath, fn)
		return count, count
	}
	rowsRead := 0
	rowsValid := 0
	for _, path := range fs.FilePaths {
		sourceFile := filepath.Base(path)
		_, _, _, _ = flow.ScanFileWithProgress(path, nil, func(raw flow.RawRow) error {
			rowsRead++
			row, err := flow.StandardizeRow(raw, mapping, sourceFile)
			if err != nil {
				return nil
			}
			row.Direction = h.directionStore.Normalize(row.Direction)
			if !keepRaw {
				row.RawData = nil
			}
			rowsValid++
			fn(row)
			return nil
		})
	}
	return rowsRead, rowsValid
}

func (h *Handler) standardCachePath(fs *FlowSession) string {
	base := ""
	if h != nil && h.cfg != nil && h.cfg.DataDir != "" {
		base = filepath.Join(h.cfg.DataDir, "flow_cache")
	} else if len(fs.FilePaths) > 0 {
		base = filepath.Dir(fs.FilePaths[0])
	} else {
		base = os.TempDir()
	}
	return filepath.Join(base, safeName(fs.ID)+"_standard.csv")
}

func standardCacheHeaders() []string {
	headers := append([]string(nil), flow.StandardFields...)
	headers = append(headers, cacheAmountCentsColumn)
	return headers
}

func standardCacheRecord(row flow.StandardRow) []string {
	return []string{
		row.TransactionTime,
		row.PayerName,
		row.PayerAccount,
		row.PayerIDNumber,
		row.PayeeName,
		row.PayeeAccount,
		row.PayeeIDNumber,
		fmt.Sprintf("%.2f", flow.FormatAmount(row.Amount)),
		row.Direction,
		row.Summary,
		row.Remark,
		row.Channel,
		row.TransactionNo,
		row.SourceFile,
		strconv.FormatInt(row.Amount, 10),
	}
}

func (h *Handler) streamStandardCacheRows(path string, fn func(flow.StandardRow)) int {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	reader := csv.NewReader(f)
	reader.FieldsPerRecord = -1
	headers, err := reader.Read()
	if err != nil {
		return 0
	}
	if len(headers) > 0 {
		headers[0] = strings.TrimPrefix(headers[0], "\ufeff")
	}
	count := 0
	for {
		record, err := reader.Read()
		if err != nil {
			break
		}
		row := standardRowFromCache(headers, record)
		count++
		fn(row)
	}
	return count
}

func standardRowFromCache(headers, record []string) flow.StandardRow {
	values := make(map[string]string, len(headers))
	for i, header := range headers {
		if i < len(record) {
			values[header] = record[i]
		}
	}
	amount, _ := strconv.ParseInt(values[cacheAmountCentsColumn], 10, 64)
	if amount == 0 && values["交易金额"] != "" {
		if parsed, err := flow.ParseAmount(values["交易金额"]); err == nil {
			amount = parsed
		}
	}
	return flow.StandardRow{
		TransactionTime: values["交易时间"],
		PayerName:       values["付款方户名"],
		PayerAccount:    values["付款方账号"],
		PayerIDNumber:   values["付款方证件号"],
		PayeeName:       values["收款方户名"],
		PayeeAccount:    values["收款方账号"],
		PayeeIDNumber:   values["收款方证件号"],
		Amount:          amount,
		Direction:       values["收支方向"],
		Summary:         values["交易摘要"],
		Remark:          values["交易备注"],
		Channel:         values["交易渠道"],
		TransactionNo:   values["交易流水号"],
		SourceFile:      values["来源文件"],
	}
}

func fileExists(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func standardCacheKey(mapping []flow.FieldMapping) string {
	parts := make([]string, 0, len(mapping))
	for _, item := range mapping {
		parts = append(parts, item.SourceColumn+"="+item.TargetField)
	}
	return strings.Join(parts, "\x1f")
}

func legacyPayloadFromFilter(filter flow.FlowFilter) map[string]interface{} {
	payload := make(map[string]interface{})
	if filter.Direction != "" {
		payload["directions"] = []interface{}{filter.Direction}
	}
	if filter.StartTime != "" {
		payload["start_date"] = filter.StartTime
	}
	if filter.EndTime != "" {
		payload["end_date"] = filter.EndTime
	}
	if len(filter.SourceIDs) > 0 {
		payload["source_filters"] = []interface{}{map[string]interface{}{"column": "source", "values": stringInterfaces(filter.SourceIDs)}}
	}
	if len(filter.TargetIDs) > 0 {
		payload["target_filters"] = []interface{}{map[string]interface{}{"column": "target", "values": stringInterfaces(filter.TargetIDs)}}
	}
	return payload
}

func stringInterfaces(values []string) []interface{} {
	items := make([]interface{}, 0, len(values))
	for _, value := range values {
		items = append(items, value)
	}
	return items
}

func (h *Handler) exportSessionRowsCSV(fs *FlowSession, mapping []flow.FieldMapping, exportPath string) error {
	os.MkdirAll(filepath.Dir(exportPath), 0755)
	f, err := os.Create(exportPath)
	if err != nil {
		return fmt.Errorf("创建文件失败: %w", err)
	}
	defer f.Close()
	if _, err := f.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return err
	}
	writer := csv.NewWriter(f)
	headers := []string{
		"交易时间", "付款方户名", "付款方账号", "付款方证件号",
		"收款方户名", "收款方账号", "收款方证件号",
		"交易金额", "收支方向", "交易摘要", "交易备注",
		"交易渠道", "交易流水号",
	}
	if err := writer.Write(headers); err != nil {
		return err
	}
	h.streamStandardRows(fs, mapping, false, func(row flow.StandardRow) {
		_ = writer.Write([]string{
			row.TransactionTime,
			row.PayerName,
			row.PayerAccount,
			row.PayerIDNumber,
			row.PayeeName,
			row.PayeeAccount,
			row.PayeeIDNumber,
			fmt.Sprintf("%.2f", flow.FormatAmount(row.Amount)),
			row.Direction,
			row.Summary,
			row.Remark,
			row.Channel,
			row.TransactionNo,
		})
	})
	writer.Flush()
	return writer.Error()
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
