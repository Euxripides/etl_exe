package main

import (
	"fmt"
	"etl-flow/internal/flow"
)

func main() {
	path := `E:\codex\etl_exe\dist\data\uploads\flow_sessions\a5897444-9dd\test_sample.csv`
	rows, errs := flow.ReadFile(path)
	for _, e := range errs {
		fmt.Printf("警告: %v\n", e)
	}
	if len(rows) == 0 {
		fmt.Println("空文件")
		return
	}
	fmt.Printf("行数: %d, 列数: %d\n", len(rows), len(rows[0]))
	
	// Print all column names and first row values
	for col := range rows[0] {
		val := rows[0][col]
		if len(val) > 50 { val = val[:50] }
		fmt.Printf("  [%s] = '%s'\n", col, val)
	}
	
	// Test exact API mapping
	mapping := []flow.FieldMapping{
		{SourceColumn: "交易户名", TargetField: "付款方户名"},
		{SourceColumn: "交易卡号", TargetField: "付款方账号"},
		{SourceColumn: "交易金额", TargetField: "交易金额"},
		{SourceColumn: "交易时间", TargetField: "交易时间"},
		{SourceColumn: "收付标志", TargetField: "收支方向"},
		{SourceColumn: "对手户名", TargetField: "收款方户名"},
		{SourceColumn: "交易对手账卡号", TargetField: "收款方账号"},
	}
	
	success, fail := 0, 0
	for _, row := range rows {
		_, err := flow.StandardizeRow(row, mapping, "test")
		if err != nil {
			fail++
			if fail == 1 { fmt.Printf("首个失败: %v\n", err) }
		} else {
			success++
		}
	}
	fmt.Printf("成功: %d, 失败: %d\n", success, fail)
	
	// Check each column availability
	fmt.Println("\n列存在性:")
	for _, m := range mapping {
		v, ok := rows[0][m.SourceColumn]
		fmt.Printf("  [%s] -> %s: 存在=%v, 值=%q\n", m.SourceColumn, m.TargetField, ok, v)
	}
}
