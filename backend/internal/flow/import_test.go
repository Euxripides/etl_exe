package flow

import (
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestEstimateFileRowsSumsExcelSheets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "multi-sheet.xlsx")
	f := excelize.NewFile()
	defer f.Close()

	f.SetCellValue("Sheet1", "A1", "姓名")
	f.SetCellValue("Sheet1", "A2", "张三")
	f.SetCellValue("Sheet1", "A3", "李四")
	if err := f.SetSheetDimension("Sheet1", "A1:A3"); err != nil {
		t.Fatalf("set sheet1 dimension: %v", err)
	}

	if _, err := f.NewSheet("Sheet2"); err != nil {
		t.Fatalf("new sheet: %v", err)
	}
	f.SetCellValue("Sheet2", "A1", "姓名")
	f.SetCellValue("Sheet2", "A2", "王五")
	f.SetCellValue("Sheet2", "A3", "赵六")
	f.SetCellValue("Sheet2", "A4", "钱七")
	if err := f.SetSheetDimension("Sheet2", "A1:A4"); err != nil {
		t.Fatalf("set sheet2 dimension: %v", err)
	}

	if err := f.SaveAs(path); err != nil {
		t.Fatalf("save workbook: %v", err)
	}

	if got, want := EstimateFileRows(path), 5; got != want {
		t.Fatalf("EstimateFileRows() = %d, want %d", got, want)
	}
}

func TestInspectFileSamplesExcelWithoutFullScan(t *testing.T) {
	path := filepath.Join(t.TempDir(), "inspect-multi-sheet.xlsx")
	f := excelize.NewFile()
	defer f.Close()

	f.SetCellValue("Sheet1", "A1", "姓名")
	f.SetCellValue("Sheet1", "B1", "金额")
	f.SetCellValue("Sheet1", "A2", "张三")
	f.SetCellValue("Sheet1", "B2", "100")
	f.SetCellValue("Sheet1", "A3", "李四")
	f.SetCellValue("Sheet1", "B3", "200")
	if err := f.SetSheetDimension("Sheet1", "A1:B3"); err != nil {
		t.Fatalf("set sheet1 dimension: %v", err)
	}

	if _, err := f.NewSheet("Sheet2"); err != nil {
		t.Fatalf("new sheet: %v", err)
	}
	f.SetCellValue("Sheet2", "A1", "姓名")
	f.SetCellValue("Sheet2", "B1", "金额")
	f.SetCellValue("Sheet2", "A2", "王五")
	f.SetCellValue("Sheet2", "B2", "300")
	if err := f.SetSheetDimension("Sheet2", "A1:B2"); err != nil {
		t.Fatalf("set sheet2 dimension: %v", err)
	}

	if err := f.SaveAs(path); err != nil {
		t.Fatalf("save workbook: %v", err)
	}

	got, err := InspectFile(path, 2)
	if err != nil {
		t.Fatalf("InspectFile() error = %v", err)
	}
	if got.TotalRows != 3 {
		t.Fatalf("TotalRows = %d, want 3", got.TotalRows)
	}
	if len(got.Headers) != 2 || got.Headers[0] != "姓名" || got.Headers[1] != "金额" {
		t.Fatalf("Headers = %#v", got.Headers)
	}
	if len(got.Sample) != 2 {
		t.Fatalf("sample len = %d, want 2", len(got.Sample))
	}
	if got.Sample[0]["姓名"] != "张三" || got.Sample[1]["姓名"] != "李四" {
		t.Fatalf("Sample = %#v", got.Sample)
	}
}

func TestScanExcelRowsWithProgressSkipsRepeatedSheetHeaders(t *testing.T) {
	path := filepath.Join(t.TempDir(), "indexed-multi-sheet.xlsx")
	f := excelize.NewFile()
	defer f.Close()

	f.SetCellValue("Sheet1", "A1", "姓名")
	f.SetCellValue("Sheet1", "B1", "金额")
	f.SetCellValue("Sheet1", "A2", "张三")
	f.SetCellValue("Sheet1", "B2", "100")

	if _, err := f.NewSheet("Sheet2"); err != nil {
		t.Fatalf("new sheet: %v", err)
	}
	f.SetCellValue("Sheet2", "A1", "姓名")
	f.SetCellValue("Sheet2", "B1", "金额")
	f.SetCellValue("Sheet2", "A2", "李四")
	f.SetCellValue("Sheet2", "B2", "200")

	if err := f.SaveAs(path); err != nil {
		t.Fatalf("save workbook: %v", err)
	}

	var names []string
	headers, rows, errs, err := ScanExcelRowsWithProgress(path, nil, func(headers, cells []string) error {
		if len(headers) != 2 || headers[0] != "姓名" || headers[1] != "金额" {
			t.Fatalf("headers = %#v", headers)
		}
		names = append(names, cells[0])
		return nil
	})
	if err != nil {
		t.Fatalf("ScanExcelRowsWithProgress() error = %v", err)
	}
	if len(errs) != 0 {
		t.Fatalf("errs = %#v", errs)
	}
	if rows != 2 {
		t.Fatalf("rows = %d, want 2", rows)
	}
	if len(headers) != 2 || headers[0] != "姓名" || headers[1] != "金额" {
		t.Fatalf("headers = %#v", headers)
	}
	if len(names) != 2 || names[0] != "张三" || names[1] != "李四" {
		t.Fatalf("names = %#v", names)
	}
}

func TestInspectExcelSheetsDetectsHeaderlessContinuationSheet(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sheet-layout.xlsx")
	f := excelize.NewFile()
	sheet1 := f.GetSheetName(0)
	if err := f.SetSheetRow(sheet1, "A1", &[]interface{}{"交易时间", "交易金额", "交易方户名"}); err != nil {
		t.Fatal(err)
	}
	if err := f.SetSheetRow(sheet1, "A2", &[]interface{}{"2026-01-01", "10", "张三"}); err != nil {
		t.Fatal(err)
	}
	sheet2, err := f.NewSheet("交易明细信息(2)")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.SetSheetRow("交易明细信息(2)", "A1", &[]interface{}{"2026-01-02", "20", "李四"}); err != nil {
		t.Fatal(err)
	}
	f.SetActiveSheet(sheet2)
	if err := f.SaveAs(path); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	sheets, err := InspectExcelSheets(path, []string{"交易时间", "交易金额", "交易方户名"})
	if err != nil {
		t.Fatalf("InspectExcelSheets() error = %v", err)
	}
	if len(sheets) != 2 {
		t.Fatalf("InspectExcelSheets() returned %d sheets, want 2", len(sheets))
	}
	if !sheets[0].HasHeader {
		t.Fatalf("first sheet HasHeader = false, want true")
	}
	if sheets[1].HasHeader {
		t.Fatalf("continuation sheet HasHeader = true, want false")
	}
}
