package flow

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

type ProgressFn func(rowsParsed int)

type FileReader interface {
	ReadAll() ([]RawRow, []error)
}

type RowHandler func(RawRow) error
type IndexedRowHandler func(headers []string, cells []string) error

var ErrStopScan = errors.New("stop scan")

var excelOpenMu sync.Mutex

type FileInspectResult struct {
	Headers   []string
	TotalRows int
	Sample    []RawRow
	Errors    []error
}

type CSVFileReader struct {
	Path     string
	Encoding string
	Progress ProgressFn
}

func detectEncoding(data []byte) string {
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		return "utf8bom"
	}
	if utf8.Valid(data) {
		return "utf8"
	}
	gbkScore := 0
	maxCheck := len(data)
	if maxCheck > 4096 {
		maxCheck = 4096
	}
	for i := 0; i < maxCheck-1; i++ {
		if data[i] >= 0x81 && data[i] <= 0xFE {
			next := data[i+1]
			if (next >= 0x40 && next <= 0x7E) || (next >= 0x80 && next <= 0xFE) {
				gbkScore++
				i++
			}
		}
	}
	if gbkScore > 10 {
		return "gbk"
	}
	return "utf8"
}

func decodeReader(r io.Reader, enc string) (io.Reader, error) {
	switch enc {
	case "gbk":
		return transform.NewReader(r, simplifiedchinese.GBK.NewDecoder()), nil
	case "gb18030":
		return transform.NewReader(r, simplifiedchinese.GB18030.NewDecoder()), nil
	case "utf8bom":
		// Strip BOM bytes
		buf := make([]byte, 3)
		n, _ := io.ReadFull(r, buf)
		if n == 3 && buf[0] == 0xEF && buf[1] == 0xBB && buf[2] == 0xBF {
			return r, nil
		}
		// Not a BOM or incomplete, prepend back
		return io.MultiReader(bytes.NewReader(buf[:n]), r), nil
	default:
		return r, nil
	}
}

func (r *CSVFileReader) ReadAll() ([]RawRow, []error) {
	var rows []RawRow
	if fi, err := os.Stat(r.Path); err == nil {
		est := int(fi.Size() / 200)
		if est > 100 {
			rows = make([]RawRow, 0, est)
		}
	}
	_, _, errs, err := scanCSVFile(r.Path, r.Encoding, r.Progress, func(row RawRow) error {
		rows = append(rows, row)
		return nil
	})
	if err != nil {
		errs = append(errs, err)
	}
	return rows, errs
}

func scanCSVFile(path, encoding string, progress ProgressFn, rowFn RowHandler) ([]string, int, []error, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("打开文件失败: %w", err)
	}
	defer f.Close()

	enc := encoding
	if enc == "" {
		const peekSize = 4096
		peek := make([]byte, peekSize)
		n, _ := io.ReadFull(f, peek)
		if n == 0 {
			return nil, 0, nil, fmt.Errorf("文件为空")
		}
		enc = detectEncoding(peek[:n])
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return nil, 0, nil, fmt.Errorf("文件定位失败: %w", err)
		}
	}

	decoded, err := decodeReader(f, enc)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("解码失败: %w", err)
	}

	br := bufio.NewReaderSize(decoded, 64*1024)

	csvReader := csv.NewReader(br)
	csvReader.LazyQuotes = true
	csvReader.TrimLeadingSpace = true
	if strings.EqualFold(filepath.Ext(path), ".tsv") {
		csvReader.Comma = '\t'
	}

	headerRecord, err := csvReader.Read()
	if err != nil {
		return nil, 0, nil, fmt.Errorf("读取CSV表头失败: %w", err)
	}

	headers := make([]string, len(headerRecord))
	for i, h := range headerRecord {
		headers[i] = strings.TrimSpace(h)
	}

	var errs []error
	rowCount := 0
	for {
		record, err := csvReader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("CSV行解析错误: %w", err))
			continue
		}

		row, hasData := rawRowFromCells(record, headers)
		if hasData {
			err := rowFn(row)
			rowCount++
			if err != nil {
				if errors.Is(err, ErrStopScan) {
					break
				}
				errs = append(errs, err)
			}
		}
		if progress != nil && rowCount%5000 == 0 {
			progress(rowCount)
		}
	}

	if progress != nil {
		progress(rowCount)
	}

	if rowCount == 0 && len(errs) == 0 {
		return headers, 0, nil, fmt.Errorf("文件为空或只有表头")
	}

	return headers, rowCount, errs, nil
}

type ExcelFileReader struct {
	Path     string
	Progress ProgressFn
}

type ExcelSheetInfo struct {
	Name      string
	HasHeader bool
}

func isHeaderRow(row []string, headers []string) bool {
	if len(row) == 0 || len(headers) == 0 {
		return false
	}
	matchCount := 0
	for i, val := range row {
		if i >= len(headers) {
			break
		}
		if strings.EqualFold(strings.TrimSpace(val), strings.TrimSpace(headers[i])) {
			matchCount++
		}
	}
	return matchCount >= 3 || (matchCount > 0 && matchCount*2 >= len(headers))
}

func InspectExcelSheets(path string, headers []string) ([]ExcelSheetInfo, error) {
	excelOpenMu.Lock()
	defer excelOpenMu.Unlock()

	f, err := excelize.OpenFile(path)
	if err != nil {
		return nil, fmt.Errorf("打开Excel失败: %w", err)
	}
	defer f.Close()

	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, fmt.Errorf("Excel文件没有工作表")
	}

	result := make([]ExcelSheetInfo, 0, len(sheets))
	for idx, sheet := range sheets {
		hasHeader := idx == 0
		if idx > 0 && len(headers) > 0 {
			hasHeader = false
			iter, err := f.Rows(sheet)
			if err != nil {
				return nil, err
			}
			if iter.Next() {
				rowData, err := iter.Columns()
				if err != nil {
					iter.Close()
					return nil, err
				}
				hasHeader = isHeaderRow(rowData, headers)
			}
			iter.Close()
		}
		result = append(result, ExcelSheetInfo{Name: sheet, HasHeader: hasHeader})
	}
	return result, nil
}

func (r *ExcelFileReader) ReadAll() ([]RawRow, []error) {
	var result []RawRow
	if est := EstimateFileRows(r.Path); est > 100 {
		result = make([]RawRow, 0, est)
	}
	_, _, errs, err := scanExcelFile(r.Path, r.Progress, func(row RawRow) error {
		result = append(result, row)
		return nil
	})
	if err != nil {
		errs = append(errs, err)
	}
	return result, errs
}

func EstimateFileRows(path string) int {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".xlsx", ".xlsm", ".xls":
		if rows := estimateExcelDataRows(path); rows > 0 {
			return rows
		}
	}

	if fi, err := os.Stat(path); err == nil {
		est := int(fi.Size() / 200)
		if est > 100 {
			return est
		}
	}
	return 0
}

func estimateExcelDataRows(path string) int {
	excelOpenMu.Lock()
	defer excelOpenMu.Unlock()

	f, err := excelize.OpenFile(path)
	if err != nil {
		return 0
	}
	defer f.Close()

	return estimateExcelDataRowsFromFile(f)
}

func estimateExcelDataRowsFromFile(f *excelize.File) int {
	total := 0
	for _, sheet := range f.GetSheetList() {
		ref, err := f.GetSheetDimension(sheet)
		if err != nil {
			continue
		}
		total += estimateDataRowsFromDimension(ref)
	}
	return total
}

func estimateExcelDataRowsFromFileWithHeaders(f *excelize.File, headers []string) int {
	total := 0
	for idx, sheet := range f.GetSheetList() {
		ref, err := f.GetSheetDimension(sheet)
		if err != nil {
			continue
		}
		rows := estimateRowsFromDimension(ref)
		if rows <= 0 {
			continue
		}
		hasHeader := idx == 0
		if idx > 0 && len(headers) > 0 {
			if iter, err := f.Rows(sheet); err == nil {
				if iter.Next() {
					if rowData, err := iter.Columns(); err == nil {
						hasHeader = isHeaderRow(rowData, headers)
					}
				}
				iter.Close()
			}
		}
		if hasHeader {
			rows--
		}
		if rows > 0 {
			total += rows
		}
	}
	return total
}

func estimateDataRowsFromDimension(ref string) int {
	rows := estimateRowsFromDimension(ref)
	if rows <= 1 {
		return 0
	}
	return rows - 1
}

func estimateRowsFromDimension(ref string) int {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return 0
	}
	if idx := strings.LastIndex(ref, ":"); idx >= 0 {
		ref = ref[idx+1:]
	}
	_, row, err := excelize.SplitCellName(ref)
	if err != nil || row <= 0 {
		return 0
	}
	return row
}

func scanExcelFile(path string, progress ProgressFn, rowFn RowHandler) ([]string, int, []error, error) {
	if progress != nil {
		progress(0)
	}

	excelOpenMu.Lock()
	defer excelOpenMu.Unlock()

	f, err := excelize.OpenFile(path)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("打开Excel失败: %w", err)
	}
	defer f.Close()

	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, 0, nil, fmt.Errorf("Excel文件没有工作表")
	}

	var headers []string
	var errs []error
	rowCount := 0

	progressInterval := 5000
	lastReported := 0
	stop := false

	for _, sheet := range sheets {
		if stop {
			break
		}
		iter, err := f.Rows(sheet)
		if err != nil {
			continue
		}

		rowIdx := 0
		for iter.Next() {
			rowData, err := iter.Columns()
			if err != nil {
				continue
			}
			if rowIdx == 0 {
				if len(headers) == 0 {
					headers = make([]string, len(rowData))
					for i, h := range rowData {
						headers[i] = strings.TrimSpace(h)
					}
				} else if !isHeaderRow(rowData, headers) {
					if row, ok := rawRowFromCells(rowData, headers); ok {
						err := rowFn(row)
						rowCount++
						if err != nil {
							if errors.Is(err, ErrStopScan) {
								stop = true
								break
							}
							errs = append(errs, err)
						}
					}
				}
				rowIdx++
				continue
			}
			if row, ok := rawRowFromCells(rowData, headers); ok {
				err := rowFn(row)
				rowCount++
				if err != nil {
					if errors.Is(err, ErrStopScan) {
						stop = true
						break
					}
					errs = append(errs, err)
				}
			}
			rowIdx++
			if progress != nil && rowCount-lastReported >= progressInterval {
				progress(rowCount)
				lastReported = rowCount
			}
		}
		iter.Close()
	}

	if progress != nil && rowCount > lastReported {
		progress(rowCount)
	}

	if rowCount == 0 {
		return headers, 0, nil, fmt.Errorf("文件为空或只有表头")
	}

	return headers, rowCount, errs, nil
}

func ScanExcelRowsWithProgress(path string, progress ProgressFn, rowFn IndexedRowHandler) ([]string, int, []error, error) {
	return scanExcelRowsIndexed(path, progress, false, rowFn)
}

func ScanExcelRowsRawWithProgress(path string, progress ProgressFn, rowFn IndexedRowHandler) ([]string, int, []error, error) {
	return scanExcelRowsIndexed(path, progress, true, rowFn)
}

func scanExcelRowsIndexed(path string, progress ProgressFn, rawCellValue bool, rowFn IndexedRowHandler) ([]string, int, []error, error) {
	if progress != nil {
		progress(0)
	}

	excelOpenMu.Lock()
	defer excelOpenMu.Unlock()

	f, err := excelize.OpenFile(path)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("打开Excel失败: %w", err)
	}
	defer f.Close()

	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, 0, nil, fmt.Errorf("Excel文件没有工作表")
	}

	var headers []string
	var errs []error
	rowCount := 0

	progressInterval := 5000
	lastReported := 0
	stop := false

	for _, sheet := range sheets {
		if stop {
			break
		}
		iter, err := f.Rows(sheet)
		if err != nil {
			errs = append(errs, err)
			continue
		}

		rowIdx := 0
		for iter.Next() {
			rowData, err := iter.Columns(excelize.Options{RawCellValue: rawCellValue})
			if err != nil {
				errs = append(errs, err)
				continue
			}
			if rowIdx == 0 {
				if len(headers) == 0 {
					headers = make([]string, len(rowData))
					for i, h := range rowData {
						headers[i] = strings.TrimSpace(h)
					}
					rowIdx++
					continue
				}
				if isHeaderRow(rowData, headers) {
					rowIdx++
					continue
				}
			}
			if cellsHaveData(rowData) {
				if err := rowFn(headers, rowData); err != nil {
					if errors.Is(err, ErrStopScan) {
						stop = true
						break
					}
					errs = append(errs, err)
				}
				rowCount++
			}
			rowIdx++
			if progress != nil && rowCount-lastReported >= progressInterval {
				progress(rowCount)
				lastReported = rowCount
			}
		}
		iter.Close()
	}

	if progress != nil && rowCount > lastReported {
		progress(rowCount)
	}

	if rowCount == 0 {
		return headers, 0, nil, fmt.Errorf("文件为空或只有表头")
	}

	return headers, rowCount, errs, nil
}

func processExcelRow(result *[]RawRow, cells []string, headers []string) {
	if row, hasData := rawRowFromCells(cells, headers); hasData {
		*result = append(*result, row)
	}
}

func rawRowFromCells(cells []string, headers []string) (RawRow, bool) {
	row := make(RawRow)
	hasData := false
	for j, val := range cells {
		if j < len(headers) {
			trimmed := strings.TrimSpace(val)
			row[headers[j]] = trimmed
			if trimmed != "" {
				hasData = true
			}
		}
	}
	return row, hasData
}

func cellsHaveData(cells []string) bool {
	for _, val := range cells {
		if strings.TrimSpace(val) != "" {
			return true
		}
	}
	return false
}

func InspectFile(path string, sampleLimit int) (*FileInspectResult, error) {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".csv", ".tsv", ".txt":
		return inspectCSVFile(path, sampleLimit)
	case ".xlsx", ".xlsm", ".xls":
		return inspectExcelFile(path, sampleLimit)
	default:
		return nil, fmt.Errorf("涓嶆敮鎸佺殑鏂囦欢鏍煎紡: %s", ext)
	}
}

func inspectCSVFile(path string, sampleLimit int) (*FileInspectResult, error) {
	if sampleLimit < 0 {
		sampleLimit = 0
	}

	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open file failed: %w", err)
	}
	defer f.Close()

	const peekSize = 4096
	peek := make([]byte, peekSize)
	n, _ := io.ReadFull(f, peek)
	if n == 0 {
		return nil, fmt.Errorf("file is empty")
	}
	enc := detectEncoding(peek[:n])
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, fmt.Errorf("seek file failed: %w", err)
	}

	decoded, err := decodeReader(f, enc)
	if err != nil {
		return nil, fmt.Errorf("decode failed: %w", err)
	}

	csvReader := csv.NewReader(bufio.NewReaderSize(decoded, 64*1024))
	csvReader.LazyQuotes = true
	csvReader.TrimLeadingSpace = true
	if strings.EqualFold(filepath.Ext(path), ".tsv") {
		csvReader.Comma = '\t'
	}

	headerRecord, err := csvReader.Read()
	if err != nil {
		return nil, fmt.Errorf("read CSV header failed: %w", err)
	}

	headers := make([]string, len(headerRecord))
	for i, h := range headerRecord {
		headers[i] = strings.TrimSpace(h)
	}

	var sample []RawRow
	var errs []error
	for len(sample) < sampleLimit {
		record, err := csvReader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("CSV parse error: %w", err))
			continue
		}
		row, hasData := rawRowFromCells(record, headers)
		if hasData {
			sample = append(sample, row)
		}
	}

	totalRows := EstimateFileRows(path)
	if totalRows < len(sample) {
		totalRows = len(sample)
	}
	return &FileInspectResult{
		Headers:   headers,
		TotalRows: totalRows,
		Sample:    sample,
		Errors:    errs,
	}, nil
}

func inspectExcelFile(path string, sampleLimit int) (*FileInspectResult, error) {
	if sampleLimit < 0 {
		sampleLimit = 0
	}

	excelOpenMu.Lock()
	defer excelOpenMu.Unlock()

	f, err := excelize.OpenFile(path)
	if err != nil {
		return nil, fmt.Errorf("鎵撳紑Excel澶辫触: %w", err)
	}
	defer f.Close()

	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, fmt.Errorf("Excel file has no worksheets")
	}

	var headers []string
	var sample []RawRow
	var errs []error
	for _, sheet := range sheets {
		if len(sample) >= sampleLimit && len(headers) > 0 {
			break
		}

		iter, err := f.Rows(sheet)
		if err != nil {
			errs = append(errs, err)
			continue
		}

		rowIdx := 0
		for iter.Next() {
			rowData, err := iter.Columns()
			if err != nil {
				errs = append(errs, err)
				continue
			}
			if rowIdx == 0 {
				if len(headers) == 0 {
					headers = make([]string, len(rowData))
					for i, h := range rowData {
						headers[i] = strings.TrimSpace(h)
					}
					rowIdx++
					continue
				}
				if isHeaderRow(rowData, headers) {
					rowIdx++
					continue
				}
			}
			if len(sample) < sampleLimit {
				if row, ok := rawRowFromCells(rowData, headers); ok {
					sample = append(sample, row)
				}
			}
			rowIdx++
			if len(sample) >= sampleLimit {
				break
			}
		}
		iter.Close()
	}

	totalRows := estimateExcelDataRowsFromFileWithHeaders(f, headers)
	if totalRows < len(sample) {
		totalRows = len(sample)
	}
	if len(headers) == 0 {
		return nil, fmt.Errorf("file is empty or only has headers")
	}
	return &FileInspectResult{
		Headers:   headers,
		TotalRows: totalRows,
		Sample:    sample,
		Errors:    errs,
	}, nil
}

func ReadFile(path string) ([]RawRow, []error, error) {
	return ReadFileWithProgress(path, nil)
}

func ReadFileWithProgress(path string, progress ProgressFn) ([]RawRow, []error, error) {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".csv", ".tsv", ".txt":
		reader := &CSVFileReader{Path: path, Progress: progress}
		rows, errs := reader.ReadAll()
		return rows, errs, nil
	case ".xlsx", ".xlsm", ".xls":
		reader := &ExcelFileReader{Path: path, Progress: progress}
		rows, errs := reader.ReadAll()
		return rows, errs, nil
	default:
		return nil, nil, fmt.Errorf("不支持的文件格式: %s", ext)
	}
}

func ScanFileWithProgress(path string, progress ProgressFn, rowFn RowHandler) ([]string, int, []error, error) {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".csv", ".tsv", ".txt":
		return scanCSVFile(path, "", progress, rowFn)
	case ".xlsx", ".xlsm", ".xls":
		return scanExcelFile(path, progress, rowFn)
	default:
		return nil, 0, nil, fmt.Errorf("不支持的文件格式: %s", ext)
	}
}
