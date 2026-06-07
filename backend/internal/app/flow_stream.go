package app

import (
	"context"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"etl-flow/internal/analysis/duckdb"
	"etl-flow/internal/flow"
)

const maxSessionRowsInMemory = 100000
const defaultFlowEdgeLimit = 600
const maxInteractiveFlowEdges = 1200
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
	if h.analysisEngine != nil && h.analysisEngine.Available() && fs.AnalysisTable != "" {
		if result, warnings := h.buildFlowFromDuckDB(fs, mapping, payload); result != nil {
			return result, warnings
		}
		h.log.Warn().Str("session_id", fs.ID).Str("table", fs.AnalysisTable).Msg("DuckDB建图失败，回退到文件读取")
	}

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

func (h *Handler) buildFlowFromDuckDB(fs *FlowSession, mapping []flow.FieldMapping, payload map[string]interface{}) (*flowBuildResult, *FormatWarnings) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	q := newDuckDBGraphQuery(fs.AnalysisTable, fs.Columns, mapping, payload, h.directionStore)
	if q == nil {
		return nil, nil
	}

	start := time.Now()
	edges, summary, err := q.executeEdgesWithSummary(ctx, h.analysisEngine)
	if err != nil {
		h.log.Warn().Err(err).Str("session_id", fs.ID).Msg("DuckDB SQL聚合建边失败，回退到文件读取")
		return nil, nil
	}
	nodes := q.buildNodes(ctx, h.analysisEngine, edges, summary)
	h.log.Info().
		Str("session_id", fs.ID).
		Str("table", fs.AnalysisTable).
		Int("rows", summary.TotalRows).
		Int("nodes", len(nodes)).
		Int("edges", len(edges)).
		Dur("duration", time.Since(start)).
		Msg("DuckDB建图完成")

	graph := &flow.FlowGraph{
		Nodes: nodes,
		Edges: edges,
		Meta: map[string]interface{}{
			"total_nodes":    len(nodes),
			"total_edges":    len(edges),
			"rendered_nodes": len(nodes),
			"rendered_edges": len(edges),
			"edge_limit":     q.maxEdges,
			"truncated":      q.maxEdges > 0 && len(edges) >= q.maxEdges,
		},
	}

	return &flowBuildResult{
		Graph:     graph,
		Summary:   summary,
		Preview:   nil,
		Columns:   fs.Columns,
		Rows:      summary.TotalRows,
		CacheRows: nil,
	}, nil
}

func duckRowToRawRow(row map[string]interface{}) flow.RawRow {
	raw := make(flow.RawRow, len(row))
	for k, v := range row {
		switch val := v.(type) {
		case string:
			raw[k] = val
		case float64:
			raw[k] = strconv.FormatFloat(val, 'f', -1, 64)
		case nil:
			raw[k] = ""
		default:
			if v != nil {
				raw[k] = fmt.Sprintf("%v", v)
			} else {
				raw[k] = ""
			}
		}
	}
	return raw
}

type duckDBGraphQuery struct {
	tableName        string
	maxEdges         int
	availableColumns map[string]string
	sourceCol        string
	sourceAccountCol string
	sourceIDCol      string
	sourceLabelCol   string
	targetCol        string
	targetAccountCol string
	targetIDCol      string
	targetLabelCol   string
	amountCol        string
	timeCol          string
	directionCol     string
	serialCol        string
	summaryCol       string
	remarkCol        string
	startDate        string
	endDate          string
	directions       []string
	filterPredicates []string
}

func newDuckDBGraphQuery(tableName string, columns []string, mapping []flow.FieldMapping, payload map[string]interface{}, ds *flow.DirectionStore) *duckDBGraphQuery {
	q := &duckDBGraphQuery{
		tableName:        tableName,
		maxEdges:         determineFlowMaxEdges(payload),
		availableColumns: make(map[string]string),
	}
	for _, column := range columns {
		q.addAvailableColumn(column)
	}
	m := make(map[string]string)
	for _, fm := range mapping {
		m[fm.TargetField] = fm.SourceColumn
		q.addAvailableColumn(fm.SourceColumn)
	}
	q.sourceCol = m["付款方户名"]
	q.sourceAccountCol = m["付款方账号"]
	q.sourceIDCol = m["付款方证件号"]
	q.targetCol = m["收款方户名"]
	q.targetAccountCol = m["收款方账号"]
	q.targetIDCol = m["收款方证件号"]
	q.amountCol = m["交易金额"]
	q.timeCol = m["交易时间"]
	q.directionCol = m["收支方向"]
	q.serialCol = m["交易流水号"]
	q.summaryCol = m["交易摘要"]
	q.remarkCol = m["交易备注"]
	q.overrideColumnsFromPayload(payload)
	if q.sourceCol == "" && q.sourceAccountCol == "" {
		q.sourceCol = m["source"]
		q.sourceAccountCol = m["source_account"]
	}
	if q.targetCol == "" && q.targetAccountCol == "" {
		q.targetCol = m["target"]
		q.targetAccountCol = m["target_card"]
	}
	if q.amountCol == "" {
		q.amountCol = m["amount"]
	}
	if q.timeCol == "" {
		q.timeCol = m["time"]
	}
	if q.directionCol == "" {
		q.directionCol = m["direction"]
	}
	if q.amountCol == "" || q.timeCol == "" || q.directionCol == "" {
		return nil
	}
	if start, ok := payload["start_date"].(string); ok {
		q.startDate = strings.TrimSpace(start)
	}
	if end, ok := payload["end_date"].(string); ok {
		q.endDate = strings.TrimSpace(end)
	}
	if dirs, ok := payload["directions"].([]interface{}); ok {
		for _, d := range dirs {
			if s, ok := d.(string); ok {
				q.directions = append(q.directions, s)
			}
		}
	}
	q.filterPredicates = q.buildFilterPredicates(payload)
	return q
}

func (q *duckDBGraphQuery) quote(s string) string {
	return fmt.Sprintf(`"%s"`, s)
}

func (q *duckDBGraphQuery) addAvailableColumn(column string) {
	column = strings.TrimSpace(column)
	if column == "" {
		return
	}
	if _, ok := q.availableColumns[column]; !ok {
		q.availableColumns[column] = column
	}
	normalized := normalizeRawColumnName(column)
	if normalized != "" {
		q.availableColumns[normalized] = column
	}
}

func (q *duckDBGraphQuery) resolveColumn(column string) string {
	column = strings.TrimSpace(column)
	if column == "" {
		return ""
	}
	if len(q.availableColumns) == 0 {
		return column
	}
	if resolved, ok := q.availableColumns[column]; ok {
		return resolved
	}
	if resolved, ok := q.availableColumns[normalizeRawColumnName(column)]; ok {
		return resolved
	}
	return ""
}

func (q *duckDBGraphQuery) resolveFilterColumn(column string) string {
	column = strings.TrimSpace(column)
	if column == "" {
		return ""
	}
	switch normalizeRawColumnName(column) {
	case "付款方账号", "交易账号", "交易方账户", "交易方账号", "交易卡号":
		return q.resolveColumn(q.sourceAccountCol)
	case "付款方户名", "交易方户名":
		return q.resolveColumn(q.sourceCol)
	case "付款方证件号", "交易方身份证号", "交易方证件号码":
		return q.resolveColumn(q.sourceIDCol)
	case "收款方账号", "交易对手账卡号", "对手账卡号", "对手账号":
		return q.resolveColumn(q.targetAccountCol)
	case "收款方户名", "对手户名":
		return q.resolveColumn(q.targetCol)
	case "收款方证件号", "对手身份证号":
		return q.resolveColumn(q.targetIDCol)
	case "交易金额":
		return q.resolveColumn(q.amountCol)
	case "交易时间":
		return q.resolveColumn(q.timeCol)
	case "收支方向", "收付标志":
		return q.resolveColumn(q.directionCol)
	case "交易摘要", "摘要说明", "摘要":
		return q.resolveColumn(q.summaryCol)
	case "交易备注", "备注":
		return q.resolveColumn(q.remarkCol)
	case "交易流水号":
		return q.resolveColumn(q.serialCol)
	default:
		return q.resolveColumn(column)
	}
}

func (q *duckDBGraphQuery) payloadColumn(payload map[string]interface{}, key string) string {
	value, _ := payload[key].(string)
	return q.resolveColumn(value)
}

func (q *duckDBGraphQuery) overrideColumnsFromPayload(payload map[string]interface{}) {
	if col := q.payloadColumn(payload, "source_name_column"); col != "" {
		q.sourceCol = col
	} else if col := q.payloadColumn(payload, "source_column"); col != "" && q.sourceCol == "" {
		q.sourceCol = col
	}
	if col := q.payloadColumn(payload, "source_account_column"); col != "" {
		q.sourceAccountCol = col
	}
	if col := q.payloadColumn(payload, "source_id_column"); col != "" {
		q.sourceIDCol = col
	}
	if col := q.payloadColumn(payload, "source_label_column"); col != "" {
		q.sourceLabelCol = col
	}
	if col := q.payloadColumn(payload, "target_name_column"); col != "" {
		q.targetCol = col
	} else if col := q.payloadColumn(payload, "target_column"); col != "" && q.targetCol == "" {
		q.targetCol = col
	}
	if col := q.payloadColumn(payload, "target_card_column"); col != "" {
		q.targetAccountCol = col
	}
	if col := q.payloadColumn(payload, "target_id_column"); col != "" {
		q.targetIDCol = col
	}
	if col := q.payloadColumn(payload, "target_label_column"); col != "" {
		q.targetLabelCol = col
	}
	if col := q.payloadColumn(payload, "amount_column"); col != "" {
		q.amountCol = col
	}
	if col := q.payloadColumn(payload, "time_column"); col != "" {
		q.timeCol = col
	}
	if col := q.payloadColumn(payload, "direction_column"); col != "" {
		q.directionCol = col
	}
	if col := q.payloadColumn(payload, "serial_column"); col != "" {
		q.serialCol = col
	}
	if col := q.payloadColumn(payload, "summary_column"); col != "" {
		q.summaryCol = col
	}
	if col := q.payloadColumn(payload, "remark_column"); col != "" {
		q.remarkCol = col
	}
}

func (q *duckDBGraphQuery) sourceExpr() string {
	cols := []string{q.sourceAccountCol, q.sourceIDCol, q.sourceCol}
	return q.coalesceExpr(cols)
}

func (q *duckDBGraphQuery) targetExpr() string {
	cols := []string{q.targetAccountCol, q.targetIDCol, q.targetCol}
	return q.coalesceExpr(cols)
}

func (q *duckDBGraphQuery) coalesceExpr(cols []string) string {
	var parts []string
	for _, c := range cols {
		if c != "" {
			parts = append(parts, fmt.Sprintf("NULLIF(TRIM(CAST(%s AS VARCHAR)), '')", q.quote(c)))
		}
	}
	if len(parts) == 0 {
		return "'未知主体'"
	}
	return "COALESCE(" + strings.Join(parts, ", ") + ", '未知主体')"
}

func (q *duckDBGraphQuery) whereClause() string {
	var parts []string
	if len(q.directions) > 0 {
		var qdirs []string
		for _, d := range q.directions {
			qdirs = append(qdirs, quoteDuckDBString(strings.TrimSpace(d)))
		}
		parts = append(parts, fmt.Sprintf("%s IN (%s)", q.directionExpr(), strings.Join(qdirs, ",")))
	}
	if q.startDate != "" {
		parts = append(parts, fmt.Sprintf("%s >= %s", q.quote(q.timeCol), quoteDuckDBString(flowStartBound(q.startDate))))
	}
	if q.endDate != "" {
		parts = append(parts, fmt.Sprintf("%s <= %s", q.quote(q.timeCol), quoteDuckDBString(flowEndBound(q.endDate))))
	}
	parts = append(parts, q.filterPredicates...)
	if len(parts) == 0 {
		return ""
	}
	return "WHERE " + strings.Join(parts, " AND ")
}

func (q *duckDBGraphQuery) buildFilterPredicates(payload map[string]interface{}) []string {
	var predicates []string
	predicates = append(predicates, q.sideFilterPredicates(payload, "source_filters", true)...)
	predicates = append(predicates, q.sideFilterPredicates(payload, "target_filters", false)...)
	predicates = append(predicates, q.detailFilterPredicates(payload)...)
	if values := stringValuesFromPayload(payload["source_values"]); !payloadFiltersHaveValues(payload["source_filters"]) && len(values) > 0 {
		if pred := q.valuesPredicate(q.flowSideExprs(true), values); pred != "" {
			predicates = append(predicates, pred)
		}
	}
	if values := stringValuesFromPayload(payload["target_values"]); !payloadFiltersHaveValues(payload["target_filters"]) && len(values) > 0 {
		if pred := q.valuesPredicate(q.flowSideExprs(false), values); pred != "" {
			predicates = append(predicates, pred)
		}
	}
	if values := stringValuesFromPayload(payload["source_label_values"]); len(values) > 0 {
		if pred := q.valuesPredicate(q.labelExprs(true), values); pred != "" {
			predicates = append(predicates, pred)
		}
	}
	if values := stringValuesFromPayload(payload["target_label_values"]); len(values) > 0 {
		if pred := q.valuesPredicate(q.labelExprs(false), values); pred != "" {
			predicates = append(predicates, pred)
		}
	}
	return predicates
}

func (q *duckDBGraphQuery) sideFilterPredicates(payload map[string]interface{}, key string, sourceSide bool) []string {
	items, _ := payload[key].([]interface{})
	items = q.prioritizeAccountFilterItems(items, sourceSide)
	var predicates []string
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
		exprs := q.filterEntryExprs(strings.TrimSpace(column), strings.TrimSpace(rawColumn), sourceSide)
		if pred := q.valuesPredicate(exprs, values); pred != "" {
			predicates = append(predicates, pred)
		}
	}
	return predicates
}

func (q *duckDBGraphQuery) prioritizeAccountFilterItems(items []interface{}, sourceSide bool) []interface{} {
	var accountItems []interface{}
	for _, item := range items {
		entry, ok := item.(map[string]interface{})
		if !ok || len(filterEntryValues(entry)) == 0 {
			continue
		}
		column, _ := entry["column"].(string)
		rawColumn, _ := entry["raw_column"].(string)
		if q.isAccountFilterColumn(column, rawColumn, sourceSide) {
			accountItems = append(accountItems, item)
		}
	}
	if len(accountItems) > 0 {
		return accountItems
	}
	return items
}

func (q *duckDBGraphQuery) isAccountFilterColumn(column, rawColumn string, sourceSide bool) bool {
	accountCol := q.sourceAccountCol
	names := []string{"交易账号", "交易方账户", "交易方账号", "交易卡号", "主体账号", "主体账户", "主体卡号", "付款方账号"}
	if !sourceSide {
		accountCol = q.targetAccountCol
		names = []string{"交易对手账卡号", "对手账卡号", "对手账号", "对方账号", "对手卡号", "对方卡号", "收款方账号", "付款方账号"}
	}
	for _, candidate := range []string{column, rawColumn} {
		normalized := normalizeRawColumnName(candidate)
		if normalized == "" {
			continue
		}
		if accountCol != "" && normalized == normalizeRawColumnName(accountCol) {
			return true
		}
		for _, name := range names {
			if normalized == normalizeRawColumnName(name) {
				return true
			}
		}
	}
	return false
}

func (q *duckDBGraphQuery) detailFilterPredicates(payload map[string]interface{}) []string {
	items, _ := payload["detail_filters"].([]interface{})
	var predicates []string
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
		exprs := q.detailFilterExprs(strings.TrimSpace(column), strings.TrimSpace(rawColumn))
		var pred string
		if detailFilterMatchMode(entry) == "fuzzy" && detailFilterAllowsFuzzy(column, rawColumn) {
			pred = q.containsPredicate(exprs, values)
		} else {
			pred = q.valuesPredicate(exprs, values)
		}
		if pred != "" {
			predicates = append(predicates, pred)
		}
	}
	return predicates
}

func (q *duckDBGraphQuery) filterEntryExprs(column, rawColumn string, sourceSide bool) []string {
	var exprs []string
	addColumn := func(col string) {
		if resolved := q.resolveFilterColumn(col); resolved != "" {
			exprs = append(exprs, q.trimExpr(resolved))
		}
	}
	if column != "" && column != "source" && column != "target" {
		addColumn(column)
	}
	if rawColumn != "" && rawColumn != column && len(exprs) == 0 {
		addColumn(rawColumn)
	}
	if len(exprs) > 0 {
		return uniqueStrings(exprs)
	}
	return q.flowSideExprs(sourceSide)
}

func (q *duckDBGraphQuery) detailFilterExprs(column, rawColumn string) []string {
	var exprs []string
	for _, candidate := range []string{rawColumn, column} {
		if resolved := q.resolveColumn(candidate); resolved != "" {
			exprs = append(exprs, q.trimExpr(resolved))
		}
	}
	if len(exprs) > 0 {
		return uniqueStrings(exprs)
	}
	switch normalizeRawColumnName(column) {
	case "交易流水号":
		return q.columnExprs(q.serialCol)
	case "交易摘要", "摘要说明", "摘要":
		return q.columnExprs(q.summaryCol)
	case "交易备注", "备注":
		return q.columnExprs(q.remarkCol)
	case "交易金额":
		return q.columnExprs(q.amountCol)
	case "交易时间":
		return q.columnExprs(q.timeCol)
	case "收支方向", "收付标志":
		return q.columnExprs(q.directionCol)
	default:
		return nil
	}
}

func (q *duckDBGraphQuery) labelExprs(sourceSide bool) []string {
	if sourceSide {
		if q.sourceLabelCol != "" {
			return q.columnExprs(q.sourceLabelCol)
		}
		return q.columnExprs(q.sourceCol)
	}
	if q.targetLabelCol != "" {
		return q.columnExprs(q.targetLabelCol)
	}
	return q.columnExprs(q.targetCol)
}

func (q *duckDBGraphQuery) flowSideExprs(sourceSide bool) []string {
	if sourceSide {
		return []string{
			q.caseByDirection(q.sourceExpr(), q.targetExpr()),
			q.caseByDirection(q.columnValueExpr(q.sourceAccountCol), q.columnValueExpr(q.targetAccountCol)),
			q.caseByDirection(q.columnValueExpr(q.sourceCol), q.columnValueExpr(q.targetCol)),
			q.caseByDirection(q.columnValueExpr(q.sourceIDCol), q.columnValueExpr(q.targetIDCol)),
		}
	}
	return []string{
		q.caseByDirection(q.targetExpr(), q.sourceExpr()),
		q.caseByDirection(q.columnValueExpr(q.targetAccountCol), q.columnValueExpr(q.sourceAccountCol)),
		q.caseByDirection(q.columnValueExpr(q.targetCol), q.columnValueExpr(q.sourceCol)),
		q.caseByDirection(q.columnValueExpr(q.targetIDCol), q.columnValueExpr(q.sourceIDCol)),
	}
}

func (q *duckDBGraphQuery) columnExprs(cols ...string) []string {
	var exprs []string
	for _, col := range cols {
		if col != "" {
			exprs = append(exprs, q.trimExpr(col))
		}
	}
	return exprs
}

func (q *duckDBGraphQuery) valuesPredicate(exprs []string, values []string) string {
	exprs = uniqueStrings(exprs)
	values = cleanFilterValues(values)
	if len(exprs) == 0 || len(values) == 0 {
		return ""
	}
	quotedValues := make([]string, 0, len(values))
	for _, value := range values {
		quotedValues = append(quotedValues, quoteDuckDBString(value))
	}
	var parts []string
	for _, expr := range exprs {
		parts = append(parts, fmt.Sprintf("%s IN (%s)", expr, strings.Join(quotedValues, ",")))
	}
	return "(" + strings.Join(parts, " OR ") + ")"
}

func (q *duckDBGraphQuery) containsPredicate(exprs []string, values []string) string {
	exprs = uniqueStrings(exprs)
	values = cleanFilterValues(values)
	if len(exprs) == 0 || len(values) == 0 {
		return ""
	}
	var parts []string
	for _, expr := range exprs {
		for _, value := range values {
			parts = append(parts, fmt.Sprintf("contains(%s, %s)", expr, quoteDuckDBString(value)))
		}
	}
	return "(" + strings.Join(parts, " OR ") + ")"
}

func (q *duckDBGraphQuery) trimExpr(column string) string {
	return fmt.Sprintf("TRIM(CAST(%s AS VARCHAR))", q.quote(column))
}

func (q *duckDBGraphQuery) columnValueExpr(column string) string {
	if column == "" {
		return "''"
	}
	return q.trimExpr(column)
}

func (q *duckDBGraphQuery) directionExpr() string {
	raw := q.columnValueExpr(q.directionCol)
	lower := fmt.Sprintf("lower(%s)", raw)
	return fmt.Sprintf(`CASE
		WHEN %s IN ('进', 'in', 'c', 'credit') OR contains(%s, '收入') OR contains(%s, '存入') OR contains(%s, '转入') OR contains(%s, '贷') THEN '进'
		WHEN %s IN ('出', 'out', 'd', 'debit') OR contains(%s, '支出') OR contains(%s, '取出') OR contains(%s, '转出') OR contains(%s, '转账') OR contains(%s, '消费') OR contains(%s, '借') THEN '出'
		ELSE %s
	END`, lower, lower, lower, lower, lower, lower, lower, lower, lower, lower, lower, lower, raw)
}

func (q *duckDBGraphQuery) caseByDirection(outExpr, inExpr string) string {
	dir := q.directionExpr()
	return fmt.Sprintf("CASE WHEN %s = '出' THEN %s ELSE %s END", dir, outExpr, inExpr)
}

func (q *duckDBGraphQuery) executeEdgesWithSummary(ctx context.Context, engine *duckdb.Engine) ([]flow.FlowEdge, flow.Summary, error) {
	dirCol := q.directionExpr()
	amountExpr := fmt.Sprintf("TRY_CAST(%s AS DOUBLE)", q.quote(q.amountCol))
	timeCol := q.quote(q.timeCol)
	where := q.whereClause()

	sql := fmt.Sprintf(`
		WITH filtered AS (
			SELECT
				CASE WHEN %s = '出' OR %s = 'out' THEN %s ELSE %s END AS src_id,
				CASE WHEN %s = '出' OR %s = 'out' THEN %s ELSE %s END AS tgt_id,
				%s AS amt,
				%s AS tx_time,
				%s AS dir
			FROM %s
			%s
		),
		summary AS (
			SELECT
				COUNT(*) AS total_rows,
				COALESCE(SUM(amt), 0) AS total_amount,
				COALESCE(SUM(CASE WHEN dir = '进' OR dir = 'in' THEN amt ELSE 0 END), 0) AS in_amount,
				COALESCE(SUM(CASE WHEN dir = '进' OR dir = 'in' THEN 1 ELSE 0 END), 0) AS in_count,
				COALESCE(SUM(CASE WHEN NOT (dir = '进' OR dir = 'in') THEN amt ELSE 0 END), 0) AS out_amount,
				COALESCE(SUM(CASE WHEN NOT (dir = '进' OR dir = 'in') THEN 1 ELSE 0 END), 0) AS out_count,
				MIN(tx_time) AS start_time,
				MAX(tx_time) AS end_time
			FROM filtered
		),
		edges AS (
			SELECT src_id AS source, tgt_id AS target,
				SUM(amt) AS amount, COUNT(*) AS tx_count,
				AVG(amt) AS avg_amount, MAX(amt) AS max_amount,
				MIN(tx_time) AS first_time, MAX(tx_time) AS last_time
			FROM filtered
			WHERE src_id != '' AND tgt_id != '' AND src_id != tgt_id
			GROUP BY src_id, tgt_id
			ORDER BY amount DESC
			LIMIT %d
		)
		SELECT e.source, e.target, e.amount, e.tx_count, e.avg_amount, e.max_amount, e.first_time, e.last_time,
			s.total_rows, s.total_amount, s.in_amount, s.in_count, s.out_amount, s.out_count, s.start_time, s.end_time
		FROM summary s
		LEFT JOIN edges e ON TRUE
	`, dirCol, dirCol, q.sourceExpr(), q.targetExpr(),
		dirCol, dirCol, q.targetExpr(), q.sourceExpr(),
		amountExpr, timeCol, dirCol, q.quote(q.tableName), where, q.maxEdges)

	rows, err := engine.ExecSQLJSON(ctx, sql)
	if err != nil {
		return nil, flow.Summary{}, err
	}

	edges := make([]flow.FlowEdge, 0, len(rows))
	summary := flow.Summary{}
	for _, row := range rows {
		if summary.TotalRows == 0 {
			summary = duckSummaryFromRow(row)
		}
		source := getStr(row, "source")
		target := getStr(row, "target")
		if source == "" || target == "" {
			continue
		}
		e := flow.FlowEdge{
			ID:      fmt.Sprintf("edge-%s-%s", source, target),
			Source:  source,
			Target:  target,
			Amount:  getFloat(row, "amount"),
			TxCount: getInt(row, "tx_count"),
		}
		e.AvgAmount = getFloat(row, "avg_amount")
		e.MaxAmount = getFloat(row, "max_amount")
		e.FirstTime = getStr(row, "first_time")
		e.LastTime = getStr(row, "last_time")
		e.Label = fmt.Sprintf("%.2f (%d笔)", e.Amount, e.TxCount)
		edges = append(edges, e)
	}
	return edges, summary, nil
}

func duckSummaryFromRow(r map[string]interface{}) flow.Summary {
	return flow.Summary{
		TotalRows:   getInt(r, "total_rows"),
		TotalAmount: getFloat(r, "total_amount"),
		InCount:     getInt(r, "in_count"),
		InAmount:    getFloat(r, "in_amount"),
		OutCount:    getInt(r, "out_count"),
		OutAmount:   getFloat(r, "out_amount"),
		StartTime:   getStr(r, "start_time"),
		EndTime:     getStr(r, "end_time"),
	}
}

func (q *duckDBGraphQuery) executeSummary(ctx context.Context, engine *duckdb.Engine) flow.Summary {
	dirCol := q.directionExpr()
	amountExpr := fmt.Sprintf("TRY_CAST(%s AS DOUBLE)", q.quote(q.amountCol))
	timeCol := q.quote(q.timeCol)
	where := q.whereClause()

	if where == "" {
		where = "WHERE 1=1"
	}

	sql := fmt.Sprintf(`
		SELECT
			COUNT(*) AS total_rows,
			COALESCE(SUM(%s), 0) AS total_amount,
			COALESCE(SUM(CASE WHEN %s = '进' OR %s = 'in' THEN %s ELSE 0 END), 0) AS in_amount,
			COALESCE(SUM(CASE WHEN %s = '进' OR %s = 'in' THEN 1 ELSE 0 END), 0) AS in_count,
			COALESCE(SUM(CASE WHEN NOT (%s = '进' OR %s = 'in') THEN %s ELSE 0 END), 0) AS out_amount,
			COALESCE(SUM(CASE WHEN NOT (%s = '进' OR %s = 'in') THEN 1 ELSE 0 END), 0) AS out_count,
			MIN(%s) AS start_time,
			MAX(%s) AS end_time
		FROM %s
		%s
	`, amountExpr, dirCol, dirCol, amountExpr, dirCol, dirCol, dirCol, dirCol, amountExpr, dirCol, dirCol,
		timeCol, timeCol, q.quote(q.tableName), where)

	rows, err := engine.ExecSQLJSON(ctx, sql)
	if err != nil || len(rows) == 0 {
		return flow.Summary{}
	}
	r := rows[0]
	return flow.Summary{
		TotalRows:   getInt(r, "total_rows"),
		TotalAmount: getFloat(r, "total_amount"),
		InCount:     getInt(r, "in_count"),
		InAmount:    getFloat(r, "in_amount"),
		OutCount:    getInt(r, "out_count"),
		OutAmount:   getFloat(r, "out_amount"),
		StartTime:   getStr(r, "start_time"),
		EndTime:     getStr(r, "end_time"),
	}
}

func (q *duckDBGraphQuery) buildNodes(ctx context.Context, engine *duckdb.Engine, edges []flow.FlowEdge, summary flow.Summary) []flow.FlowNode {
	nodeMap := make(map[string]*flow.FlowNode)
	for _, e := range edges {
		for _, id := range []string{e.Source, e.Target} {
			if _, ok := nodeMap[id]; ok {
				continue
			}
			nodeMap[id] = &flow.FlowNode{
				ID:    id,
				Label: id,
				Role:  "entity",
				Tags:  []string{},
			}
		}
	}
	q.enrichNodesFromDuckDB(ctx, engine, nodeMap)
	for _, e := range edges {
		s := nodeMap[e.Source]
		t := nodeMap[e.Target]
		if s != nil {
			s.AmountOut += e.Amount
			s.TxCount += e.TxCount
			s.OutCount += e.TxCount
			if e.FirstTime != "" && (s.FirstTime == "" || e.FirstTime < s.FirstTime) {
				s.FirstTime = e.FirstTime
			}
			if e.LastTime != "" && e.LastTime > s.LastTime {
				s.LastTime = e.LastTime
			}
		}
		if t != nil {
			t.AmountIn += e.Amount
			t.TxCount += e.TxCount
			t.InCount += e.TxCount
			if e.FirstTime != "" && (t.FirstTime == "" || e.FirstTime < t.FirstTime) {
				t.FirstTime = e.FirstTime
			}
			if e.LastTime != "" && e.LastTime > t.LastTime {
				t.LastTime = e.LastTime
			}
		}
	}
	for _, n := range nodeMap {
		n.Degree = n.InCount + n.OutCount
	}
	nodes := make([]flow.FlowNode, 0, len(nodeMap))
	for _, n := range nodeMap {
		nodes = append(nodes, *n)
	}
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].ID < nodes[j].ID })
	return nodes
}

func (q *duckDBGraphQuery) enrichNodesFromDuckDB(ctx context.Context, engine *duckdb.Engine, nodeMap map[string]*flow.FlowNode) {
	if engine == nil || len(nodeMap) == 0 {
		return
	}
	var nodeIDs []string
	for id := range nodeMap {
		nodeIDs = append(nodeIDs, id)
	}
	sort.Strings(nodeIDs)
	quotedIDs := make([]string, 0, len(nodeIDs))
	for _, id := range nodeIDs {
		quotedIDs = append(quotedIDs, quoteDuckDBString(id))
	}
	where := q.whereClause()
	sql := fmt.Sprintf(`
		WITH filtered AS (
			SELECT
				%s AS src_node,
				%s AS tgt_node,
				%s AS src_account,
				%s AS src_name,
				%s AS src_id_no,
				%s AS tgt_account,
				%s AS tgt_name,
				%s AS tgt_id_no
			FROM %s
			%s
		),
		identities AS (
			SELECT src_node AS node_id, src_account AS account_no, src_name AS account_name, src_id_no AS id_number FROM filtered
			UNION ALL
			SELECT tgt_node AS node_id, tgt_account AS account_no, tgt_name AS account_name, tgt_id_no AS id_number FROM filtered
		)
		SELECT
			node_id,
			MAX(NULLIF(account_no, '')) AS account_no,
			MAX(NULLIF(account_name, '')) AS account_name,
			MAX(NULLIF(id_number, '')) AS id_number
		FROM identities
		WHERE node_id IN (%s) AND node_id != ''
		GROUP BY node_id
	`, q.caseByDirection(q.sourceExpr(), q.targetExpr()),
		q.caseByDirection(q.targetExpr(), q.sourceExpr()),
		q.caseByDirection(q.columnValueExpr(q.sourceAccountCol), q.columnValueExpr(q.targetAccountCol)),
		q.caseByDirection(q.columnValueExpr(q.sourceCol), q.columnValueExpr(q.targetCol)),
		q.caseByDirection(q.columnValueExpr(q.sourceIDCol), q.columnValueExpr(q.targetIDCol)),
		q.caseByDirection(q.columnValueExpr(q.targetAccountCol), q.columnValueExpr(q.sourceAccountCol)),
		q.caseByDirection(q.columnValueExpr(q.targetCol), q.columnValueExpr(q.sourceCol)),
		q.caseByDirection(q.columnValueExpr(q.targetIDCol), q.columnValueExpr(q.sourceIDCol)),
		q.quote(q.tableName), where, strings.Join(quotedIDs, ","))

	rows, err := engine.ExecSQLJSON(ctx, sql)
	if err != nil {
		return
	}
	for _, row := range rows {
		id := getStr(row, "node_id")
		node := nodeMap[id]
		if node == nil {
			continue
		}
		if accountNo := getStr(row, "account_no"); accountNo != "" {
			node.AccountNo = accountNo
		}
		if accountName := getStr(row, "account_name"); accountName != "" {
			node.AccountName = accountName
			if node.Label == "" || node.Label == node.ID {
				node.Label = accountName
			}
		}
		if idNumber := getStr(row, "id_number"); idNumber != "" {
			node.IDNumber = idNumber
		}
	}
}

func getStr(row map[string]interface{}, key string) string {
	if v, ok := row[key].(string); ok {
		return v
	}
	return ""
}

func getFloat(row map[string]interface{}, key string) float64 {
	switch v := row[key].(type) {
	case float64:
		return v
	case string:
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return 0
}

func getInt(row map[string]interface{}, key string) int {
	switch v := row[key].(type) {
	case float64:
		return int(v)
	case string:
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return 0
}

func stringValuesFromPayload(raw interface{}) []string {
	items, _ := raw.([]interface{})
	values := make([]string, 0, len(items))
	for _, item := range items {
		if s, ok := item.(string); ok {
			values = append(values, s)
		}
	}
	return values
}

func payloadFiltersHaveValues(raw interface{}) bool {
	items, _ := raw.([]interface{})
	for _, item := range items {
		entry, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		if len(filterEntryValues(entry)) > 0 {
			return true
		}
	}
	return false
}

func cleanFilterValues(values []string) []string {
	seen := make(map[string]bool)
	cleaned := make([]string, 0, len(values))
	for _, value := range values {
		value = flow.CleanText(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		cleaned = append(cleaned, value)
	}
	return cleaned
}

func detailFilterMatchMode(entry map[string]interface{}) string {
	mode, _ := entry["match_mode"].(string)
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "fuzzy" {
		return "fuzzy"
	}
	return "exact"
}

func detailFilterAllowsFuzzy(column, rawColumn string) bool {
	for _, candidate := range []string{column, rawColumn} {
		switch normalizeRawColumnName(candidate) {
		case "摘要说明", "交易摘要", "摘要", "备注", "交易备注":
			return true
		}
	}
	return false
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]bool)
	unique := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		unique = append(unique, value)
	}
	return unique
}

func determineFlowMaxEdges(payload map[string]interface{}) int {
	maxEdges := defaultFlowEdgeLimit
	sourceFilters, _ := payload["source_filters"].([]interface{})
	targetFilters, _ := payload["target_filters"].([]interface{})
	detailFilters, _ := payload["detail_filters"].([]interface{})
	startDate, _ := payload["start_date"].(string)
	endDate, _ := payload["end_date"].(string)
	if hasFilter(sourceFilters) || hasFilter(targetFilters) || hasFilter(detailFilters) ||
		strings.TrimSpace(startDate) != "" || strings.TrimSpace(endDate) != "" {
		maxEdges = maxInteractiveFlowEdges
	}
	if me, ok := payload["max_edges"].(float64); ok && me > 0 {
		maxEdges = int(me)
	}
	if maxEdges > maxInteractiveFlowEdges {
		maxEdges = maxInteractiveFlowEdges
	}
	if maxEdges <= 0 {
		maxEdges = defaultFlowEdgeLimit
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

func anyCandidateContains(candidates, values []string) bool {
	for _, expected := range values {
		cleanExpected := flow.CleanText(expected)
		if cleanExpected == "" {
			continue
		}
		for _, candidate := range candidates {
			if strings.Contains(flow.CleanText(candidate), cleanExpected) {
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
	if nodeID == "未知主体" {
		return "未知主体"
	}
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
