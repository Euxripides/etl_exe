package flow

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

type FileReader interface {
	ReadAll() ([]RawRow, []error)
}

type CSVFileReader struct {
	Path     string
	Encoding string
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
	f, err := os.Open(r.Path)
	if err != nil {
		return nil, []error{fmt.Errorf("打开文件失败: %w", err)}
	}
	defer f.Close()

	enc := r.Encoding
	if enc == "" {
		const peekSize = 4096
		peek := make([]byte, peekSize)
		n, _ := io.ReadFull(f, peek)
		if n == 0 {
			return nil, []error{fmt.Errorf("文件为空")}
		}
		enc = detectEncoding(peek[:n])
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return nil, []error{fmt.Errorf("文件定位失败: %w", err)}
		}
	}

	decoded, err := decodeReader(f, enc)
	if err != nil {
		return nil, []error{fmt.Errorf("解码失败: %w", err)}
	}

	br := bufio.NewReaderSize(decoded, 64*1024)

	csvReader := csv.NewReader(br)
	csvReader.LazyQuotes = true
	csvReader.TrimLeadingSpace = true

	headerRecord, err := csvReader.Read()
	if err != nil {
		return nil, []error{fmt.Errorf("读取CSV表头失败: %w", err)}
	}

	headers := make([]string, len(headerRecord))
	for i, h := range headerRecord {
		headers[i] = strings.TrimSpace(h)
	}

	var rows []RawRow
	var errs []error
	for {
		record, err := csvReader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("CSV行解析错误: %w", err))
			continue
		}

		row := make(RawRow)
		hasData := false
		for j, val := range record {
			if j < len(headers) {
				trimmed := strings.TrimSpace(val)
				row[headers[j]] = trimmed
				if trimmed != "" {
					hasData = true
				}
			}
		}
		if hasData {
			rows = append(rows, row)
		}
	}

	if len(rows) == 0 && len(errs) == 0 {
		return nil, []error{fmt.Errorf("文件为空或只有表头")}
	}

	return rows, errs
}

type ExcelFileReader struct {
	Path string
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
		if strings.TrimSpace(val) == headers[i] {
			matchCount++
		}
	}
	return matchCount > 0 && matchCount*2 >= len(headers)
}

func (r *ExcelFileReader) ReadAll() ([]RawRow, []error) {
	f, err := excelize.OpenFile(r.Path)
	if err != nil {
		return nil, []error{fmt.Errorf("打开Excel失败: %w", err)}
	}
	defer f.Close()

	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, []error{fmt.Errorf("Excel文件没有工作表")}
	}

	var headers []string
	var result []RawRow

	for _, sheet := range sheets {
		sheetRows, err := f.GetRows(sheet)
		if err != nil {
			continue
		}
		if len(sheetRows) < 2 || len(sheetRows[0]) == 0 {
			continue
		}

		startIdx := 1
		if len(headers) == 0 {
			headers = make([]string, len(sheetRows[0]))
			for i, h := range sheetRows[0] {
				headers[i] = strings.TrimSpace(h)
			}
		} else if !isHeaderRow(sheetRows[0], headers) {
			startIdx = 0
		}

		for i := startIdx; i < len(sheetRows); i++ {
			row := make(RawRow)
			hasData := false
			for j, val := range sheetRows[i] {
				if j < len(headers) {
					trimmed := strings.TrimSpace(val)
					row[headers[j]] = trimmed
					if trimmed != "" {
						hasData = true
					}
				}
			}
			if hasData {
				result = append(result, row)
			}
		}
	}

	if len(result) == 0 {
		return nil, []error{fmt.Errorf("文件为空或只有表头")}
	}

	return result, nil
}

func ReadFile(path string) ([]RawRow, []error, error) {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".csv", ".tsv", ".txt":
		reader := &CSVFileReader{Path: path}
		rows, errs := reader.ReadAll()
		return rows, errs, nil
	case ".xlsx", ".xlsm", ".xls":
		reader := &ExcelFileReader{Path: path}
		rows, errs := reader.ReadAll()
		return rows, errs, nil
	default:
		return nil, nil, fmt.Errorf("不支持的文件格式: %s", ext)
	}
}
