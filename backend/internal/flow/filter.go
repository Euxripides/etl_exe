package flow

import (
	"strings"
	"time"
)

type FlowFilter struct {
	SourceIDs []string `json:"source_ids,omitempty"`
	TargetIDs []string `json:"target_ids,omitempty"`
	MinAmount *float64 `json:"min_amount,omitempty"`
	MaxAmount *float64 `json:"max_amount,omitempty"`
	Direction string   `json:"direction,omitempty"`
	StartTime string   `json:"start_time,omitempty"`
	EndTime   string   `json:"end_time,omitempty"`
	SearchText string  `json:"search_text,omitempty"`
	Labels     []string `json:"labels,omitempty"`
}

func ApplyFilter(rows []StandardRow, filter FlowFilter) []StandardRow {
	if isEmptyFilter(filter) {
		return rows
	}

	var result []StandardRow
	startTime := parseTime(filter.StartTime)
	endTime := parseTime(filter.EndTime)

	for _, row := range rows {
		if !matchDirection(row, filter.Direction) {
			continue
		}
		if !matchAmount(row, filter.MinAmount, filter.MaxAmount) {
			continue
		}
		if !matchTime(row, startTime, endTime) {
			continue
		}
		if !matchSearch(row, filter.SearchText) {
			continue
		}
		if !matchSourceTarget(row, filter.SourceIDs, filter.TargetIDs) {
			continue
		}

		result = append(result, row)
	}

	return result
}

func isEmptyFilter(f FlowFilter) bool {
	return len(f.SourceIDs) == 0 && len(f.TargetIDs) == 0 &&
		f.MinAmount == nil && f.MaxAmount == nil &&
		f.Direction == "" && f.StartTime == "" && f.EndTime == "" &&
		f.SearchText == "" && len(f.Labels) == 0
}

func matchDirection(row StandardRow, dir string) bool {
	if dir == "" {
		return true
	}
	return row.Direction == dir
}

func matchAmount(row StandardRow, min, max *float64) bool {
	amt := FormatAmount(row.Amount)
	if min != nil && amt < *min {
		return false
	}
	if max != nil && amt > *max {
		return false
	}
	return true
}

func matchTime(row StandardRow, start, end time.Time) bool {
	t, err := ParseDatetime(row.TransactionTime)
	if err != nil {
		return false
	}

	if !start.IsZero() && t.Before(start) {
		return false
	}
	if !end.IsZero() && t.After(end) {
		return false
	}
	return true
}

func matchSearch(row StandardRow, text string) bool {
	if text == "" {
		return true
	}
	text = strings.ToLower(text)

	fields := []string{
		row.PayerName, row.PayerAccount, row.PayerIDNumber,
		row.PayeeName, row.PayeeAccount, row.PayeeIDNumber,
		row.Summary, row.Remark,
	}

	for _, f := range fields {
		if strings.Contains(strings.ToLower(f), text) {
			return true
		}
	}
	return false
}

func matchSourceTarget(row StandardRow, sourceIDs, targetIDs []string) bool {
	if len(sourceIDs) == 0 && len(targetIDs) == 0 {
		return true
	}

	if len(sourceIDs) > 0 {
		for _, id := range sourceIDs {
			cleanID := CleanText(id)
			if row.Direction == "出" {
				if CleanText(row.PayerAccount) == cleanID || CleanText(row.PayerName) == cleanID {
					return true
				}
			} else {
				if CleanText(row.PayeeAccount) == cleanID || CleanText(row.PayeeName) == cleanID {
					return true
				}
			}
		}
	}

	if len(targetIDs) > 0 {
		for _, id := range targetIDs {
			cleanID := CleanText(id)
			if row.Direction == "出" {
				if CleanText(row.PayeeAccount) == cleanID || CleanText(row.PayeeName) == cleanID {
					return true
				}
			} else {
				if CleanText(row.PayerAccount) == cleanID || CleanText(row.PayerName) == cleanID {
					return true
				}
			}
		}
		return false
	}

	return false
}

func parseTime(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	t, err := ParseDatetime(s)
	if err != nil {
		return time.Time{}
	}
	return t
}

type Summary struct {
	TotalRows   int     `json:"total_rows"`
	TotalAmount float64 `json:"total_amount"`
	InCount     int     `json:"in_count"`
	InAmount    float64 `json:"in_amount"`
	OutCount    int     `json:"out_count"`
	OutAmount   float64 `json:"out_amount"`
	StartTime   string  `json:"start_time"`
	EndTime     string  `json:"end_time"`
}

func BuildSummary(rows []StandardRow) Summary {
	s := Summary{}
	var start, end time.Time

	for _, row := range rows {
		s.TotalRows++
		amt := FormatAmount(row.Amount)
		s.TotalAmount += amt

		if row.Direction == "进" {
			s.InCount++
			s.InAmount += amt
		} else if row.Direction == "出" {
			s.OutCount++
			s.OutAmount += amt
		}

		if row.TransactionTime != "" {
			t, err := ParseDatetime(row.TransactionTime)
			if err == nil {
				if start.IsZero() || t.Before(start) {
					start = t
				}
				if end.IsZero() || t.After(end) {
					end = t
				}
			}
		}
	}

	if !start.IsZero() {
		s.StartTime = FormatDatetime(start)
	}
	if !end.IsZero() {
		s.EndTime = FormatDatetime(end)
	}

	return s
}

func BuildPreview(rows []StandardRow, offset, limit int) ([]RawRow, int) {
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 {
		limit = 100
	}

	end := offset + limit
	if end > len(rows) {
		end = len(rows)
	}

	var preview []RawRow
	for i := offset; i < end; i++ {
		preview = append(preview, rows[i].RawData)
	}

	return preview, len(rows)
}
