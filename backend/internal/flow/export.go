package flow

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func ExportToCSV(rows []StandardRow, path string) error {
	os.MkdirAll(filepath.Dir(path), 0755)

	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("创建文件失败: %w", err)
	}
	defer f.Close()

	f.Write([]byte{0xEF, 0xBB, 0xBF})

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

	for _, row := range rows {
		record := []string{
			row.TransactionTime,
			row.PayerName,
			row.PayerAccount,
			row.PayerIDNumber,
			row.PayeeName,
			row.PayeeAccount,
			row.PayeeIDNumber,
			fmt.Sprintf("%.2f", FormatAmount(row.Amount)),
			row.Direction,
			row.Summary,
			row.Remark,
			row.Channel,
			row.TransactionNo,
		}
		if err := writer.Write(record); err != nil {
			return err
		}
	}

	writer.Flush()
	return writer.Error()
}

func ExportFlowGraphToCSV(graph *FlowGraph, path string) error {
	os.MkdirAll(filepath.Dir(path), 0755)

	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	f.Write([]byte{0xEF, 0xBB, 0xBF})

	writer := csv.NewWriter(f)
	writer.Write([]string{"源节点", "目标节点", "总金额", "交易笔数", "最早时间", "最晚时间"})

	for _, edge := range graph.Edges {
		writer.Write([]string{
			edge.Source, edge.Target,
			fmt.Sprintf("%.2f", edge.Amount),
			fmt.Sprintf("%d", edge.TxCount),
			edge.FirstTime, edge.LastTime,
		})
	}

	writer.Flush()
	return writer.Error()
}

func ExportFlowGraphToJSON(graph *FlowGraph, path string) error {
	os.MkdirAll(filepath.Dir(path), 0755)

	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	data, err := json.MarshalIndent(graph, "", "  ")
	if err != nil {
		return err
	}

	_, err = f.Write(data)
	return err
}
