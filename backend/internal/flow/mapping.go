package flow

import (
	"crypto/sha1"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"
)

var directionAliases = map[string]string{
	"进": "进", "入": "进", "收入": "进", "贷": "进", "借入": "进", "存入": "进", "转入": "进", "汇入": "进",
	"出": "出", "支": "出", "付出": "出", "支出": "出", "借": "出", "取出": "出", "转出": "出", "转账": "出", "汇出": "出",
	"d": "出", "D": "出", "c": "进", "C": "进", "借出": "出", "冲正": "出",
	"o": "出", "O": "出",
	"in": "进", "In": "进", "IN": "进",
	"out": "出", "Out": "出", "OUT": "出",
}

var fieldAliases = map[string][]string{
	"交易时间":   {"交易时间", "交易日期", "时间", "日期", "发生时间", "记账时间", "流水时间", "time", "date", "transaction_time", "trans_date", "occur_time"},
	"付款方户名":  {"付款方户名", "交易方户名", "交易户名", "交易方名称", "付款人", "付款户名", "付款方", "本方户名", "本方名称", "转出户名", "付款人名称", "payer_name", "from_name", "source_name", "付款方名称"},
	"付款方账号":  {"付款方账号", "交易卡号", "交易账号", "付款账号", "付款方卡号", "本方账号", "本方卡号", "本方账户", "转出账号", "转出卡号", "卡号", "账号", "payer_account", "from_account", "source_account", "付款方卡号"},
	"付款方证件号": {"付款方证件号", "交易方证件号码", "交易证件号码", "交易方证件号", "付款人证件号", "付款人身份证号", "本方证件号", "证件号", "身份证号", "payer_id", "from_id"},
	"收款方户名":  {"收款方户名", "收款人", "收款户名", "收款方", "对方户名", "对手户名", "对方名称", "收款人名称", "payee_name", "to_name", "target_name", "收款方名称"},
	"收款方账号":  {"收款方账号", "交易对手账卡号", "交易对手账号", "收款账号", "收款方卡号", "对方账号", "对手账号", "对方卡号", "对手卡号", "收款人账号", "payee_account", "to_account", "target_account", "收款方卡号"},
	"收款方证件号": {"收款方证件号", "收款人证件号", "收款人身份证号", "对方证件号", "对手证件号", "payee_id", "to_id", "target_id"},
	"交易金额":   {"交易金额", "金额", "发生额", "交易额", "金额(元)", "金额（元）", "amount", "trans_amount", "money", "转账金额"},
	"收支方向":   {"收支方向", "交易方向", "方向", "收付标志", "借贷标志", "借贷", "收入/支出", "direction", "dc_flag", "dr_cr_flag"},
	"交易摘要":   {"交易摘要", "摘要", "摘要说明", "备注", "交易用途", "用途", "summary", "memo", "description"},
	"交易备注":   {"交易备注", "备注", "备注信息", "remark", "notes"},
	"交易渠道":   {"交易渠道", "渠道", "交易方式", "渠道信息", "channel", "trans_channel", "支付方式"},
	"交易流水号":  {"交易流水号", "流水号", "交易号", "凭证号", "业务参考号", "流水编号", "trans_no", "ref_no", "serial_no"},
	"来源文件":   {"来源文件", "文件名", "文件", "source_file", "filename"},
}

type SavedRule struct {
	Signature string         `json:"signature"`
	Mapping   []FieldMapping `json:"mapping"`
	Name      string         `json:"name"`
}

type MappingStore struct {
	mu       sync.RWMutex
	Rules    []SavedRule `json:"rules"`
	FilePath string
}

func NewMappingStore(path string) *MappingStore {
	store := &MappingStore{FilePath: path}
	store.Load()
	return store
}

func (s *MappingStore) Load() {
	data, err := os.ReadFile(s.FilePath)
	if err != nil {
		return
	}
	json.Unmarshal(data, s)
}

func (s *MappingStore) Save() error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	os.MkdirAll(filepath.Dir(s.FilePath), 0755)
	return os.WriteFile(s.FilePath, data, 0644)
}

func (s *MappingStore) FindBySignature(sig string) []FieldMapping {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, rule := range s.Rules {
		if rule.Signature == sig {
			return rule.Mapping
		}
	}
	return nil
}

func (s *MappingStore) FindForColumns(columns []string) (string, []FieldMapping) {
	sig := ColumnSignature(columns)
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, rule := range s.Rules {
		if rule.Signature == sig {
			return sig, rule.Mapping
		}
	}

	columnSet := make(map[string]bool, len(columns))
	for _, col := range columns {
		normalized := normalizeColumnName(col)
		if normalized != "" {
			columnSet[normalized] = true
		}
	}

	var bestRule *SavedRule
	bestScore := 0
	for i := range s.Rules {
		rule := &s.Rules[i]
		if len(rule.Mapping) == 0 {
			continue
		}
		score := 0
		compatible := true
		seen := make(map[string]bool)
		for _, item := range rule.Mapping {
			src := normalizeColumnName(item.SourceColumn)
			if src == "" || seen[src] {
				continue
			}
			seen[src] = true
			if !columnSet[src] {
				compatible = false
				break
			}
			score++
		}
		if compatible && score > bestScore {
			bestRule = rule
			bestScore = score
		}
	}
	if bestRule != nil {
		return bestRule.Signature, bestRule.Mapping
	}
	return sig, nil
}

func (s *MappingStore) AddRule(name, sig string, mapping []FieldMapping) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i, rule := range s.Rules {
		if rule.Signature == sig {
			s.Rules[i] = SavedRule{Signature: sig, Mapping: mapping, Name: name}
			return s.saveLocked()
		}
	}

	s.Rules = append(s.Rules, SavedRule{Signature: sig, Mapping: mapping, Name: name})
	return s.saveLocked()
}

func (s *MappingStore) saveLocked() error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.FilePath, data, 0644)
}

func ColumnSignature(columns []string) string {
	sorted := make([]string, len(columns))
	for i, col := range columns {
		sorted[i] = normalizeColumnName(col)
	}
	sort.Strings(sorted)
	h := sha1.New()
	for _, c := range sorted {
		if c == "" {
			continue
		}
		h.Write([]byte(c))
		h.Write([]byte{0})
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func normalizeColumnName(col string) string {
	col = strings.TrimSpace(col)
	col = strings.TrimPrefix(col, "\ufeff")
	return col
}

func AutoMapping(columns []string) []FieldMapping {
	var mapping []FieldMapping
	usedStandard := make(map[string]bool)
	usedSource := make(map[string]bool)

	for _, col := range columns {
		original := strings.TrimSpace(col)
		lower := strings.ToLower(original)
		normalized := lower
		normalized = strings.TrimPrefix(normalized, "交易")
		normalized = strings.ReplaceAll(normalized, " ", "")
		normalized = strings.ReplaceAll(normalized, "_", "")

		bestMatch := ""
		bestScore := 0

		for stdField, aliases := range fieldAliases {
			if usedStandard[stdField] {
				continue
			}
			for _, alias := range aliases {
				aliasLower := strings.ToLower(strings.TrimSpace(alias))
				aliasNorm := strings.ReplaceAll(aliasLower, " ", "")
				aliasNorm = strings.ReplaceAll(aliasNorm, "_", "")

				if normalized == aliasNorm || lower == aliasNorm || lower == aliasLower {
					score := len(alias) * 3
					if score > bestScore {
						bestScore = score
						bestMatch = stdField
					}
				} else if strings.Contains(normalized, aliasNorm) || strings.Contains(aliasNorm, normalized) {
					if utf8.RuneCountInString(aliasNorm) > 2 && utf8.RuneCountInString(normalized) > 2 {
						score := len(aliasNorm)
						if score > bestScore {
							bestScore = score
							bestMatch = stdField
						}
					}
				}
			}
		}

		if bestMatch != "" && !usedStandard[bestMatch] && !usedSource[col] {
			mapping = append(mapping, FieldMapping{SourceColumn: col, TargetField: bestMatch})
			usedStandard[bestMatch] = true
			usedSource[col] = true
		}
	}

	return mapping
}

func MustHaveRequired(mapping []FieldMapping) bool {
	mapped := make(map[string]bool)
	for _, m := range mapping {
		mapped[m.TargetField] = true
	}
	for _, req := range RequiredFields {
		if !mapped[req] {
			return false
		}
	}
	return true
}

func NormalizeDirection(val string) string {
	val = strings.TrimSpace(val)
	if val == "" {
		return ""
	}

	if dir, ok := directionAliases[val]; ok {
		return dir
	}

	lower := strings.ToLower(val)
	switch {
	case strings.Contains(lower, "收入") || strings.Contains(lower, "存入") || strings.Contains(lower, "转入"):
		return "进"
	case strings.Contains(lower, "支出") || strings.Contains(lower, "取出") || strings.Contains(lower, "转出") || strings.Contains(lower, "消费"):
		return "出"
	case strings.Contains(lower, "贷") || lower == "c":
		return "进"
	case strings.Contains(lower, "借") || lower == "d":
		return "出"
	default:
		if len(val) == 1 {
			if dir, ok := directionAliases[val]; ok {
				return dir
			}
		}
		return val
	}
}
