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
