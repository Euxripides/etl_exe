package flow

import "time"

type StandardColumns struct {
	TransactionTime string
	PayerName       string
	PayerAccount    string
	PayerIDNumber   string
	PayeeName       string
	PayeeAccount    string
	PayeeIDNumber   string
	Amount          string
	Direction       string
	Summary         string
	Remark          string
	Channel         string
	TransactionNo   string
	SourceFile      string
}

var StandardFields = []string{
	"交易时间", "付款方户名", "付款方账号", "付款方证件号",
	"收款方户名", "收款方账号", "收款方证件号",
	"交易金额", "收支方向", "交易摘要", "交易备注",
	"交易渠道", "交易流水号", "来源文件",
}

var RequiredFields = []string{"交易时间", "交易金额", "收支方向"}

type FieldMapping struct {
	SourceColumn string `json:"source_column"`
	TargetField  string `json:"target_field"`
}

type RawRow map[string]string

type StandardRow struct {
	TransactionTime string
	PayerName       string
	PayerAccount    string
	PayerIDNumber   string
	PayeeName       string
	PayeeAccount    string
	PayeeIDNumber   string
	Amount          int64
	Direction       string
	Summary         string
	Remark          string
	Channel         string
	TransactionNo   string
	SourceFile      string
	RawData         RawRow
}

type FlowNode struct {
	ID          string   `json:"id"`
	Label       string   `json:"label"`
	Role        string   `json:"role"`
	AccountNo   string   `json:"account_no,omitempty"`
	AccountName string   `json:"account_name,omitempty"`
	IDNumber    string   `json:"id_number,omitempty"`
	AmountIn    float64  `json:"amount_in"`
	AmountOut   float64  `json:"amount_out"`
	TxCount     int      `json:"tx_count"`
	InCount     int      `json:"in_count"`
	OutCount    int      `json:"out_count"`
	Degree      int      `json:"degree"`
	FirstTime   string   `json:"first_time,omitempty"`
	LastTime    string   `json:"last_time,omitempty"`
	Tags        []string `json:"tags"`
}

type FlowEdge struct {
	ID        string  `json:"id"`
	Source    string  `json:"source"`
	Target    string  `json:"target"`
	Amount    float64 `json:"amount"`
	TxCount   int     `json:"tx_count"`
	Label     string  `json:"label"`
	AvgAmount float64 `json:"avg_amount"`
	MaxAmount float64 `json:"max_amount"`
	FirstTime string  `json:"first_time,omitempty"`
	LastTime  string  `json:"last_time,omitempty"`
}

type FlowGraph struct {
	Nodes []FlowNode             `json:"nodes"`
	Edges []FlowEdge             `json:"edges"`
	Meta  map[string]interface{} `json:"meta,omitempty"`
}

type ImportResult struct {
	SessionID   string     `json:"session_id"`
	TotalRows   int        `json:"total_rows"`
	SuccessRows int        `json:"success_rows"`
	FailedRows  int        `json:"failed_rows"`
	Columns     []string   `json:"columns"`
	Preview     []RawRow   `json:"preview,omitempty"`
	FlowGraph   *FlowGraph `json:"flow_graph,omitempty"`
	Errors      []string   `json:"errors,omitempty"`
}

type ImportSession struct {
	ID        string          `json:"id"`
	Filename  string          `json:"filename"`
	Filepath  string          `json:"-"`
	Encoding  string          `json:"encoding,omitempty"`
	Rows      []StandardRow   `json:"-"`
	Columns   []string        `json:"columns"`
	Mapping   []FieldMapping  `json:"mapping,omitempty"`
	CreatedAt time.Time       `json:"created_at"`
}
