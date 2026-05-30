package flow

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestUserCSV(t *testing.T) {
	path := `E:\项目\走私\崇左\数据\数据\流水合并\交易明细信息.csv`
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Skipf("用户数据文件不存在: %s", path)
	}

	reader := &CSVFileReader{Path: path}
	rows, errs := reader.ReadAll()
	for _, e := range errs {
		t.Logf("读取警告: %v", e)
	}
	if len(rows) == 0 {
		t.Fatal("文件读取为空")
	}

	columns := make([]string, 0, len(rows[0]))
	for col := range rows[0] {
		columns = append(columns, col)
	}
	sort.Strings(columns)

	t.Logf("总数据行数: %d", len(rows))
	t.Logf("列数: %d", len(columns))

	mapping := AutoMapping(columns)
	t.Logf("自动映射: %d 个字段", len(mapping))
	for _, m := range mapping {
		t.Logf("  %q -> %s", m.SourceColumn, m.TargetField)
	}

	hasReq := MustHaveRequired(mapping)
	t.Logf("必要字段齐全: %v", hasReq)
	if !hasReq {
		t.Fatal("缺少必要字段，自动映射失败")
	}

	success := 0
	fail := 0
	nonEmptyPayer := 0
	nonEmptyPayee := 0
	dirStats := make(map[string]int)
	var firstRow StandardRow
	var sampleFailures []string

	for i, row := range rows {
		sr, err := StandardizeRow(row, mapping, filepath.Base(path))
		if err != nil {
			fail++
			if i < 5 && len(sampleFailures) < 5 {
				sampleFailures = append(sampleFailures, fmt.Sprintf("行%d: %v", i, err))
			}
			continue
		}
		success++
		sr.Direction = NormalizeDirection(sr.Direction)
		dirStats[sr.Direction]++
		if sr.PayerName != "" || sr.PayerAccount != "" || sr.PayerIDNumber != "" {
			nonEmptyPayer++
		}
		if sr.PayeeName != "" || sr.PayeeAccount != "" || sr.PayeeIDNumber != "" {
			nonEmptyPayee++
		}
		if i == 0 {
			firstRow = sr
		}
	}

	t.Logf("")
	t.Logf("标准化结果:")
	t.Logf("  成功: %d", success)
	t.Logf("  失败: %d", fail)
	t.Logf("  付款方非空: %d", nonEmptyPayer)
	t.Logf("  收款方非空: %d", nonEmptyPayee)

	t.Logf("")
	t.Logf("首行数据:")
	t.Logf("  方向: %q", firstRow.Direction)
	t.Logf("  金额: %d (%.2f元)", firstRow.Amount, float64(firstRow.Amount)/100)
	t.Logf("  时间: %s", firstRow.TransactionTime)
	t.Logf("  付款方账号: %q", firstRow.PayerAccount)
	t.Logf("  付款方户名: %q", firstRow.PayerName)
	t.Logf("  付款方证件: %q", firstRow.PayerIDNumber)
	t.Logf("  收款方账号: %q", firstRow.PayeeAccount)
	t.Logf("  收款方户名: %q", firstRow.PayeeName)
	t.Logf("  收款方证件: %q", firstRow.PayeeIDNumber)

	if len(sampleFailures) > 0 {
		t.Logf("")
		t.Logf("示例失败:")
		for _, f := range sampleFailures {
			t.Logf("  %s", f)
		}
	}

	t.Logf("")
	t.Logf("方向分布:")
	dirKeys := make([]string, 0, len(dirStats))
	for k := range dirStats {
		dirKeys = append(dirKeys, k)
	}
	sort.Strings(dirKeys)
	for _, k := range dirKeys {
		t.Logf("  %q: %d", k, dirStats[k])
	}

	if success > 150 {
		graph := BuildFlowGraph(rowsToStandard(rows, mapping), 600)
		t.Logf("")
		t.Logf("图构建结果: %d 节点, %d 边", len(graph.Nodes), len(graph.Edges))

		byTx := make([]FlowNode, len(graph.Nodes))
		copy(byTx, graph.Nodes)
		sort.Slice(byTx, func(i, j int) bool {
			return byTx[i].TxCount > byTx[j].TxCount
		})
		topN := byTx
		if len(topN) > 10 {
			topN = topN[:10]
		}
		t.Logf("Top 10 节点(按交易笔数):")
		for _, n := range topN {
			t.Logf("  %s 户名=%s 账号=%s 入=%.2f 出=%.2f 笔数=%d 入度=%d 出度=%d",
				n.ID, n.AccountName, n.AccountNo,
				n.AmountIn, n.AmountOut, n.TxCount, n.InCount, n.OutCount)
		}
	}
}

func rowsToStandard(rows []RawRow, mapping []FieldMapping) []StandardRow {
	var result []StandardRow
	for _, row := range rows {
		sr, err := StandardizeRow(row, mapping, "test.csv")
		if err != nil {
			continue
		}
		sr.Direction = NormalizeDirection(sr.Direction)
		result = append(result, sr)
	}
	return result
}

func TestReadUserCSVEncoding(t *testing.T) {
	path := `E:\项目\走私\崇左\数据\数据\流水合并\交易明细信息.csv`
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Skipf("用户数据文件不存在: %s", path)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}

	enc := detectEncoding(data)
	t.Logf("检测编码: %s (前20字节: % X)", enc, data[:min(20, len(data))])

	reader := &CSVFileReader{Path: path}
	rows, errs := reader.ReadAll()
	for _, e := range errs {
		t.Logf("读取警告: %v", e)
	}

	t.Logf("读取行数: %d", len(rows))
	if len(rows) > 0 {
		cols := make([]string, 0, len(rows[0]))
		for col := range rows[0] {
			cols = append(cols, col)
		}
		sort.Strings(cols)
		for _, col := range cols {
			val := strings.TrimSpace(rows[0][col])
			display := val
			if len(display) > 60 {
				display = display[:60] + "..."
			}
			t.Logf("  %q = %q", col, display)
		}
	}
}
