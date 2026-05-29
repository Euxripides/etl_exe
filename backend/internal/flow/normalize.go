package flow

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

var (
	amountRegex     = regexp.MustCompile(`[^0-9.\-]`)
	numberRegex     = regexp.MustCompile(`[0-9.]+`)
	cleanTextRegex  = regexp.MustCompile("[\u200b\ufeff\x00-\x08\x0b\x0c\x0e-\x1f]")
	multiSpaceRegex = regexp.MustCompile(`\s+`)
)

func CleanText(s string) string {
	s = cleanTextRegex.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "\u3000", " ")
	s = multiSpaceRegex.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

func ParseAmount(s string) (int64, error) {
	s = CleanText(s)
	if s == "" {
		return 0, fmt.Errorf("空金额")
	}

	s = strings.ReplaceAll(s, "¥", "")
	s = strings.ReplaceAll(s, "￥", "")
	s = strings.ReplaceAll(s, ",", "")
	s = strings.ReplaceAll(s, "，", "")
	s = strings.TrimSpace(s)

	negative := false
	if strings.HasPrefix(s, "-") {
		negative = true
		s = s[1:]
	} else if strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")") {
		negative = true
		s = s[1 : len(s)-1]
	}

	isFen := false
	if strings.HasSuffix(s, "分") {
		isFen = true
		s = s[:len(s)-1]
	}

	val, err := strconv.ParseFloat(s, 64)
	if err != nil {
		match := numberRegex.FindString(s)
		if match == "" {
			return 0, fmt.Errorf("无法解析金额: %s", s)
		}
		val, err = strconv.ParseFloat(match, 64)
		if err != nil {
			return 0, fmt.Errorf("无法解析金额: %s", s)
		}
	}

	if isFen {
		val = val / 100.0
	}

	cents := int64(math.Round(val * 100))

	if negative {
		cents = -cents
	}

	return cents, nil
}

func FormatAmount(cents int64) float64 {
	return float64(cents) / 100.0
}

var dateFormats = []string{
	"2006-01-02 15:04:05",
	"2006-01-02 15:04:05.000",
	"2006/01/02 15:04:05",
	"2006/1/2 15:04:05",
	"2006/1/2 15:4:5",
	"2006-01-02",
	"2006/01/02",
	"20060102150405",
	"20060102",
	"2006-01-02T15:04:05",
	"2006-01-02T15:04:05+08:00",
	"2006-01-02 15:04",
	"2006/01/02 15:04",
	"01/02/2006",
	"02/01/2006",
	"2006.01.02",
	"2006年01月02日",
	"2006年01月02日 15:04:05",
}

func ParseDatetime(s string) (time.Time, error) {
	s = CleanText(s)
	if s == "" {
		return time.Time{}, fmt.Errorf("空时间")
	}

	for _, layout := range dateFormats {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, nil
		}
	}

	digits := ""
	for _, r := range s {
		if unicode.IsDigit(r) {
			digits += string(r)
		}
	}

	switch len(digits) {
	case 14:
		if t, err := time.ParseInLocation("20060102150405", digits, time.Local); err == nil {
			return t, nil
		}
	case 8:
		if t, err := time.ParseInLocation("20060102", digits, time.Local); err == nil {
			return t, nil
		}
	}

	return time.Time{}, fmt.Errorf("无法解析时间: %s", s)
}

func FormatDatetime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("2006-01-02 15:04:05")
}

func StandardizeRow(raw RawRow, mapping []FieldMapping, sourceFile string) (StandardRow, error) {
	fieldToSource := make(map[string]string)
	for _, m := range mapping {
		fieldToSource[m.TargetField] = m.SourceColumn
	}

	getValue := func(targetField string) string {
		sourceCol, ok := fieldToSource[targetField]
		if !ok {
			return ""
		}
		return CleanText(raw[sourceCol])
	}

	row := StandardRow{
		PayerName:     getValue("付款方户名"),
		PayerAccount:  getValue("付款方账号"),
		PayerIDNumber: getValue("付款方证件号"),
		PayeeName:     getValue("收款方户名"),
		PayeeAccount:  getValue("收款方账号"),
		PayeeIDNumber: getValue("收款方证件号"),
		Summary:       getValue("交易摘要"),
		Remark:        getValue("交易备注"),
		Channel:       getValue("交易渠道"),
		TransactionNo: getValue("交易流水号"),
		SourceFile:    sourceFile,
		RawData:       raw,
	}

	timeStr := getValue("交易时间")
	if timeStr == "" {
		return row, fmt.Errorf("交易时间为空")
	}
	t, err := ParseDatetime(timeStr)
	if err != nil {
		return row, fmt.Errorf("交易时间解析失败: %s", timeStr)
	}
	row.TransactionTime = FormatDatetime(t)

	amountStr := getValue("交易金额")
	if amountStr == "" {
		return row, fmt.Errorf("交易金额为空")
	}
	cents, err := ParseAmount(amountStr)
	if err != nil {
		return row, fmt.Errorf("交易金额解析失败: %s", amountStr)
	}
	row.Amount = cents

	dir := getValue("收支方向")
	if dir == "" {
		return row, fmt.Errorf("收支方向为空")
	}
	row.Direction = NormalizeDirection(dir)
	if row.Direction != "进" && row.Direction != "出" {
		return row, fmt.Errorf("未知方向: %s", dir)
	}

	return row, nil
}
