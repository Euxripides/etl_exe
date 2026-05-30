package flow

import (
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
	data, err := os.ReadFile(r.Path)
	if err != nil {
		return nil, []error{fmt.Errorf("读取文件失败: %w", err)}
	}

	enc := r.Encoding
	if enc == "" {
		enc = detectEncoding(data)
	}

	reader := bytes.NewReader(data)
	decoded, err := decodeReader(reader, enc)
	if err != nil {
		return nil, []error{fmt.Errorf("解码失败: %w", err)}
	}

	csvReader := csv.NewReader(decoded)
	csvReader.LazyQuotes = true
	csvReader.TrimLeadingSpace = true

	records, err := csvReader.ReadAll()
	if err != nil {
		return nil, []error{fmt.Errorf("CSV解析失败: %w", err)}
	}

	if len(records) < 2 {
		return nil, []error{fmt.Errorf("文件为空或只有表头")}
	}

	headers := make([]string, len(records[0]))
	for i, h := range records[0] {
		headers[i] = strings.TrimSpace(h)
	}

	var rows []RawRow
	var errs []error

	for i := 1; i < len(records); i++ {
		row := make(RawRow)
		hasData := false
		for j, val := range records[i] {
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

	return rows, errs
}

type ExcelFileReader struct {
	Path string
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

	rows, err := f.GetRows(sheets[0])
	if err != nil {
		return nil, []error{fmt.Errorf("读取工作表失败: %w", err)}
	}

	if len(rows) < 2 {
		return nil, []error{fmt.Errorf("文件为空或只有表头")}
	}

	headers := make([]string, len(rows[0]))
	for i, h := range rows[0] {
		headers[i] = strings.TrimSpace(h)
	}

	var result []RawRow

	for i := 1; i < len(rows); i++ {
		row := make(RawRow)
		hasData := false
		for j, val := range rows[i] {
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
