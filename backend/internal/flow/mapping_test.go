package flow

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"testing"
)

func TestAutoMapping_RealBankSubset(t *testing.T) {
	columns := []string{
		"交易卡号", "交易账号", "交易方户名", "交易方证件号码",
		"交易时间", "交易金额", "交易余额", "收付标志",
		"交易对手账卡号", "现金标志", "对手户名", "对手身份证号",
		"对手开户银行", "摘要说明", "交易币种", "交易网点名称",
		"交易发生地", "交易是否成功", "传票号", "IP地址", "MAC地址",
		"对手交易余额", "交易流水号", "日志号", "凭证种类", "凭证号",
		"交易柜员号", "备注", "商户名称", "交易类型",
		"查询反馈结果原因", "ly_path",
	}

	mapping := AutoMapping(columns)

	mapped := make(map[string]string)
	for _, m := range mapping {
		mapped[m.TargetField] = m.SourceColumn
	}

	tests := []struct {
		field    string
		expected string
	}{
		{"付款方账号", "交易卡号"},
		{"付款方户名", "交易方户名"},
		{"付款方证件号", "交易方证件号码"},
		{"收款方账号", "交易对手账卡号"},
		{"收款方户名", "对手户名"},
		{"交易金额", "交易金额"},
		{"交易时间", "交易时间"},
		{"收支方向", "收付标志"},
		{"交易摘要", "摘要说明"},
		{"交易流水号", "交易流水号"},
	}

	for _, tt := range tests {
		got, ok := mapped[tt.field]
		if !ok {
			t.Errorf("标准字段 %q 未映射", tt.field)
			continue
		}
		if got != tt.expected {
			t.Errorf("标准字段 %q: 期望映射到 %q, 实际映射到 %q", tt.field, tt.expected, got)
		}
	}

	if len(mapping) < 10 {
		t.Errorf("期望至少10个映射, 实际只有 %d 个", len(mapping))
	}
}

func TestAutoMapping_SimpleTransactionCSV(t *testing.T) {
	columns := []string{
		"交易卡号", "交易账号", "交易时间", "交易金额",
		"交易余额", "收付标志", "交易对手账卡号", "对手户名", "摘要说明",
	}

	mapping := AutoMapping(columns)
	mapped := make(map[string]string)
	for _, m := range mapping {
		mapped[m.TargetField] = m.SourceColumn
	}

	tests := []struct {
		field    string
		expected string
	}{
		{"付款方账号", "交易卡号"},
		{"收款方账号", "交易对手账卡号"},
		{"收款方户名", "对手户名"},
		{"交易金额", "交易金额"},
		{"交易时间", "交易时间"},
		{"收支方向", "收付标志"},
	}

	for _, tt := range tests {
		got, ok := mapped[tt.field]
		if !ok {
			t.Errorf("标准字段 %q 未映射", tt.field)
			continue
		}
		if got != tt.expected {
			t.Errorf("标准字段 %q: 期望映射到 %q, 实际映射到 %q", tt.field, tt.expected, got)
		}
	}
}

func TestAutoMapping_WeChatAlipayCSV(t *testing.T) {
	columns := []string{
		"交易时间", "交易类型", "交易对方", "商品说明",
		"收/支", "金额", "支付方式", "当前状态", "交易订单号",
		"商户单号", "备注",
	}

	mapping := AutoMapping(columns)
	mapped := make(map[string]string)
	for _, m := range mapping {
		mapped[m.TargetField] = m.SourceColumn
	}

	tests := []struct {
		field    string
		expected string
	}{
		{"交易时间", "交易时间"},
		{"交易金额", "金额"},
	}

	for _, tt := range tests {
		got, ok := mapped[tt.field]
		if !ok {
			t.Errorf("标准字段 %q 未映射", tt.field)
			continue
		}
		if got != tt.expected {
			t.Errorf("标准字段 %q: 期望映射到 %q, 实际映射到 %q", tt.field, tt.expected, got)
		}
	}
}

func TestAutoMapping_BankCommonCSV(t *testing.T) {
	columns := []string{
		"本方账号", "本方名称", "对方账号", "对方户名",
		"交易时间", "交易金额", "借贷标志", "摘要", "流水号",
	}

	mapping := AutoMapping(columns)
	mapped := make(map[string]string)
	for _, m := range mapping {
		mapped[m.TargetField] = m.SourceColumn
	}

	tests := []struct {
		field    string
		expected string
	}{
		{"付款方账号", "本方账号"},
		{"付款方户名", "本方名称"},
		{"收款方账号", "对方账号"},
		{"收款方户名", "对方户名"},
		{"交易金额", "交易金额"},
		{"交易时间", "交易时间"},
		{"收支方向", "借贷标志"},
	}

	for _, tt := range tests {
		got, ok := mapped[tt.field]
		if !ok {
			t.Errorf("标准字段 %q 未映射", tt.field)
			continue
		}
		if got != tt.expected {
			t.Errorf("标准字段 %q: 期望映射到 %q, 实际映射到 %q", tt.field, tt.expected, got)
		}
	}
}

func TestBuildFlowGraph_RealBankCSV(t *testing.T) {
	path := filepath.Join("..", "..", "..", "testdata", "real_bank_subset.csv")
	f, err := os.Open(path)
	if err != nil {
		t.Skipf("跳过: 找不到测试数据 %s: %v", path, err)
	}
	defer f.Close()

	reader := csv.NewReader(f)
	reader.LazyQuotes = true
	reader.FieldsPerRecord = -1

	allRows, err := reader.ReadAll()
	if err != nil {
		t.Fatalf("读取CSV失败: %v", err)
	}
	if len(allRows) < 2 {
		t.Fatalf("CSV至少需要1行数据")
	}

	header := allRows[0]
	mapping := AutoMapping(header)
	t.Logf("自动映射: 共 %d 个字段", len(mapping))
	for _, m := range mapping {
		t.Logf("  %s -> %s", m.SourceColumn, m.TargetField)
	}

	if !MustHaveRequired(mapping) {
		t.Fatal("缺少必要字段(交易时间/交易金额/收支方向)")
	}

	var standardized []StandardRow
	total := 0
	skipped := 0
	for _, row := range allRows[1:] {
		total++
		raw := make(RawRow)
		for i, col := range header {
			if i < len(row) {
				raw[col] = row[i]
			}
		}
		sr, err := StandardizeRow(raw, mapping, "test.csv")
		if err != nil {
			skipped++
			continue
		}
		standardized = append(standardized, sr)
	}

	t.Logf("总计: %d 行, 标准化成功: %d, 跳过: %d", total, len(standardized), skipped)

	if len(standardized) == 0 {
		t.Fatal("没有成功标准化的行")
	}

	nonEmptyPayer := 0
	nonEmptyPayee := 0
	for _, sr := range standardized {
		if sr.PayerName != "" || sr.PayerAccount != "" || sr.PayerIDNumber != "" {
			nonEmptyPayer++
		}
		if sr.PayeeName != "" || sr.PayeeAccount != "" || sr.PayeeIDNumber != "" {
			nonEmptyPayee++
		}
	}
	t.Logf("付款方非空: %d, 收款方非空: %d", nonEmptyPayer, nonEmptyPayee)

	if nonEmptyPayer == 0 || nonEmptyPayee == 0 {
		t.Error("付款方或收款方字段全部为空, 图构建将无法生成节点")
	}

	graph := BuildFlowGraph(standardized, 600)
	t.Logf("图构建结果: %d 个节点, %d 条边 (共 %d 行标准化数据)",
		len(graph.Nodes), len(graph.Edges), len(standardized))

	if len(graph.Nodes) == 0 {
		t.Fatal("图构建产生了0个节点")
	}

	if len(graph.Nodes) < 2 {
		t.Logf("警告: 仅 %d 个节点, 可能数据中付款方/收款方缺乏多样性", len(graph.Nodes))
	}
}

func TestAutoMapping_RequiresOrderedPriority(t *testing.T) {
	columns := []string{"卡号"}
	mapping := AutoMapping(columns)

	for _, m := range mapping {
		if m.TargetField != "付款方账号" {
			t.Errorf("列 '卡号' 应映射到 付款方账号, 实际映射到 %s", m.TargetField)
		}
	}
}

func TestAutoMapping_DirectionAliases(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"C", "进"}, {"D", "出"}, {"c", "进"}, {"d", "出"},
		{"支出", "出"}, {"收入", "进"}, {"存入", "进"},
		{"转账", "出"}, {"贷", "进"}, {"借", "出"},
	}
	for _, tt := range tests {
		got := NormalizeDirection(tt.input)
		if got != tt.expected {
			t.Errorf("NormalizeDirection(%q) = %q, 期望 %q", tt.input, got, tt.expected)
		}
	}
}

func TestAutoMapping_CSVSignature(t *testing.T) {
	path := filepath.Join("..", "..", "..", "testdata", "real_bank_subset.csv")
	f, err := os.Open(path)
	if err != nil {
		t.Skipf("跳过: 找不到测试数据")
	}
	defer f.Close()

	reader := csv.NewReader(f)
	reader.LazyQuotes = true
	header, err := reader.Read()
	if err != nil {
		t.Fatalf("读取CSV头失败: %v", err)
	}

	sig := ColumnSignature(header)
	mapping := AutoMapping(header)
	t.Logf("列签名: %s", sig)
	t.Logf("映射: %d 个字段", len(mapping))

	if !MustHaveRequired(mapping) {
		t.Error("自动映射缺少必要字段")
	}
}

func TestStandardizeRow_CSV(t *testing.T) {
	path := filepath.Join("..", "..", "..", "testdata", "real_bank_subset.csv")
	f, err := os.Open(path)
	if err != nil {
		t.Skipf("跳过: 找不到测试数据 %s: %v", path, err)
	}
	defer f.Close()

	reader := csv.NewReader(f)
	reader.LazyQuotes = true
	reader.FieldsPerRecord = -1

	allRows, err := reader.ReadAll()
	if err != nil {
		t.Fatalf("读取CSV失败: %v", err)
	}

	header := allRows[0]
	mapping := AutoMapping(header)

	var successCount, failCount int
	for i, row := range allRows[1:] {
		raw := make(RawRow)
		for j, col := range header {
			if j < len(row) {
				raw[col] = row[j]
			}
		}
		sr, err := StandardizeRow(raw, mapping, "test.csv")
		if err != nil {
			failCount++
			if i < 3 {
				t.Logf("行%d 标准化失败: %v", i+1, err)
			}
			continue
		}
		successCount++
		if i == 0 {
			t.Logf("首行: 方向=%s 金额=%d 付款方=%s/%s 收款方=%s/%s",
				sr.Direction, sr.Amount,
				sr.PayerAccount, sr.PayerName,
				sr.PayeeAccount, sr.PayeeName)
		}
	}
	t.Logf("标准化结果: 成功 %d, 失败 %d", successCount, failCount)
	if successCount == 0 {
		t.Fatal("没有成功标准化的行")
	}
}

func TestBuildFlowGraph_Basic(t *testing.T) {
	rows := []StandardRow{
		{Direction: "出", Amount: 10000, PayerAccount: "A001", PayeeAccount: "B001", PayerName: "甲方", PayeeName: "乙方", TransactionTime: "2024-01-01 10:00:00"},
		{Direction: "出", Amount: 20000, PayerAccount: "A001", PayeeAccount: "B002", PayerName: "甲方", PayeeName: "丙方", TransactionTime: "2024-01-01 11:00:00"},
		{Direction: "进", Amount: 30000, PayerAccount: "B001", PayeeAccount: "A001", PayerName: "乙方", PayeeName: "甲方", TransactionTime: "2024-01-02 10:00:00"},
	}

	graph := BuildFlowGraph(rows, 100)

	if len(graph.Nodes) != 3 {
		t.Errorf("期望3个节点, 实际 %d", len(graph.Nodes))
	}
	if len(graph.Edges) != 2 {
		t.Errorf("期望2条边, 实际 %d", len(graph.Edges))
	}

	for _, n := range graph.Nodes {
		if n.ID == "A001" {
			if n.TxCount != 3 {
				t.Errorf("节点A001期望3笔, 实际 %d", n.TxCount)
			}
			if n.AmountOut != 300.00 {
				t.Errorf("节点A001期望转出300.00, 实际 %.2f", n.AmountOut)
			}
		}
	}
}

func TestBuildFlowGraph_SelfLoop(t *testing.T) {
	rows := []StandardRow{
		{Direction: "出", Amount: 10000, PayerAccount: "A001", PayeeAccount: "B001", PayerName: "甲方", PayeeName: "乙方", TransactionTime: "2024-01-01 10:00:00"},
		{Direction: "出", Amount: 20000, PayerAccount: "A001", PayeeAccount: "A001", PayerName: "甲方", PayeeName: "甲方", TransactionTime: "2024-01-01 11:00:00"},
		{Direction: "进", Amount: 30000, PayerAccount: "", PayeeAccount: "B002", PayerName: "", PayeeName: "", TransactionTime: "2024-01-02 10:00:00"},
	}

	graph := BuildFlowGraph(rows, 100)
	if len(graph.Nodes) != 4 {
		t.Errorf("期望4个节点(A001, B001, B002, 未知主体), 实际 %d (自环被过滤, 空ID转为未知主体)", len(graph.Nodes))
	}
}

func TestCleanText(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{" 张三 ", "张三"},
		{"张三\u200b", "张三"},
		{"李 四", "李 四"},
		{"  ", ""},
		{"621700000000000001", "621700000000000001"},
	}
	for _, tt := range tests {
		got := CleanText(tt.input)
		if got != tt.expected {
			t.Errorf("CleanText(%q) = %q, 期望 %q", tt.input, got, tt.expected)
		}
	}
}

func TestParseAmount_CSV(t *testing.T) {
	tests := []struct {
		input    string
		expected int64
	}{
		{"1,200.00", 120000},
		{"300.00", 30000},
		{"50000.00", 5000000},
		{"2", 200},
		{"0.01", 1},
		{"-100.00", -10000},
	}
	for _, tt := range tests {
		got, err := ParseAmount(tt.input)
		if err != nil {
			t.Errorf("ParseAmount(%q) 错误: %v", tt.input, err)
			continue
		}
		if got != tt.expected {
			t.Errorf("ParseAmount(%q) = %d, 期望 %d", tt.input, got, tt.expected)
		}
	}
}

func TestNormalizeDirection_CSV(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"出", "出"}, {"进", "进"},
		{"支出", "出"}, {"收入", "进"},
		{"D", "出"}, {"C", "进"},
		{"d", "出"}, {"c", "进"},
		{"转账", "出"}, {"贷", "进"},
		{"", ""},
	}
	for _, tt := range tests {
		got := NormalizeDirection(tt.input)
		if got != tt.expected {
			t.Errorf("NormalizeDirection(%q) = %q, 期望 %q", tt.input, got, tt.expected)
		}
	}
}

func TestAutoMapping_AllStandardFields(t *testing.T) {
	columns := []string{
		"交易时间", "付款方户名", "付款方账号", "付款方证件号",
		"收款方户名", "收款方账号", "收款方证件号",
		"交易金额", "收支方向", "交易摘要",
		"交易备注", "交易渠道", "交易流水号", "来源文件",
	}

	mapping := AutoMapping(columns)
	if len(mapping) != len(columns) {
		t.Errorf("期望 %d 个映射, 实际 %d", len(columns), len(mapping))
	}

	mapped := make(map[string]string)
	for _, m := range mapping {
		mapped[m.TargetField] = m.SourceColumn
	}

	for _, col := range columns {
		if mapped[col] != col {
			t.Errorf("列 %q 未正确映射到自身", col)
		}
	}
}

func TestColumnSignature_Deterministic(t *testing.T) {
	c1 := []string{"a", "b", "c"}
	c2 := []string{"c", "b", "a"}
	sig1 := ColumnSignature(c1)
	sig2 := ColumnSignature(c2)
	if sig1 != sig2 {
		t.Error("列签名不具确定性: 相同列不同顺序应产生相同签名")
	}
}

func TestMustHaveRequired_AllPresent(t *testing.T) {
	mapping := []FieldMapping{
		{SourceColumn: "时间", TargetField: "交易时间"},
		{SourceColumn: "金额", TargetField: "交易金额"},
		{SourceColumn: "方向", TargetField: "收支方向"},
	}
	if !MustHaveRequired(mapping) {
		t.Error("应返回true: 所有必要字段已映射")
	}
}

func TestMustHaveRequired_Missing(t *testing.T) {
	mapping := []FieldMapping{
		{SourceColumn: "时间", TargetField: "交易时间"},
		{SourceColumn: "金额", TargetField: "交易金额"},
	}
	if MustHaveRequired(mapping) {
		t.Error("应返回false: 缺少收支方向")
	}
}

func TestMappingStoreFindForColumnsFallsBackToCompatibleRule(t *testing.T) {
	store := &MappingStore{}
	oldColumns := []string{"交易方户名", "交易卡号", "交易金额", "交易时间", "收付标志"}
	oldSig := ColumnSignature(oldColumns)
	oldMapping := []FieldMapping{
		{SourceColumn: "交易方户名", TargetField: "付款方户名"},
		{SourceColumn: "交易卡号", TargetField: "付款方账号"},
		{SourceColumn: "交易金额", TargetField: "交易金额"},
		{SourceColumn: "交易时间", TargetField: "交易时间"},
		{SourceColumn: "收付标志", TargetField: "收支方向"},
	}
	store.Rules = []SavedRule{{Signature: oldSig, Mapping: oldMapping, Name: "flow_rule"}}

	sig, mapping := store.FindForColumns([]string{"\ufeff交易方户名 ", "交易卡号", "交易金额", "交易时间", "收付标志", "新增字段"})

	if sig != oldSig {
		t.Fatalf("FindForColumns() signature = %s, want %s", sig, oldSig)
	}
	if len(mapping) != len(oldMapping) {
		t.Fatalf("FindForColumns() mapping length = %d, want %d", len(mapping), len(oldMapping))
	}
}

func TestAutoMapping_StripPrefixVariations(t *testing.T) {
	columns := []string{
		"交易卡号", "卡号", "本方卡号",
	}

	mapping := AutoMapping(columns)
	mapped := make(map[string]string)
	for _, m := range mapping {
		mapped[m.SourceColumn] = m.TargetField
	}

	field, ok := mapped["交易卡号"]
	if !ok {
		t.Error("交易卡号 应被映射")
	} else if field != "付款方账号" {
		t.Errorf("交易卡号 应映射到 付款方账号, 实际映射到 %s", field)
	}
}

func TestAutoMapping_NoDuplicateRules(t *testing.T) {
	columns := []string{
		"交易卡号", "付款方账号", "本方账号",
	}

	mapping := AutoMapping(columns)
	usedFields := make(map[string]int)
	for _, m := range mapping {
		usedFields[m.TargetField]++
	}

	for field, count := range usedFields {
		if count > 1 {
			t.Errorf("标准字段 %q 被映射了 %d 次 (应每个标准字段最多映射一次)", field, count)
		}
	}
}

func TestBuildFlowGraph_NodeIdentity(t *testing.T) {
	rows := []StandardRow{
		{Direction: "出", Amount: 10000,
			PayerAccount: "A001", PayerName: "张三", PayerIDNumber: "110101199001011234",
			PayeeAccount: "B001", PayeeName: "李四",
			TransactionTime: "2024-01-01 10:00:00"},
	}

	graph := BuildFlowGraph(rows, 100)
	if len(graph.Nodes) != 2 {
		t.Fatalf("期望2个节点, 实际 %d", len(graph.Nodes))
	}

	for _, n := range graph.Nodes {
		if n.ID == "A001" {
			if n.AccountName != "张三" {
				t.Errorf("A001 期望户名 张三, 实际 %s", n.AccountName)
			}
			if n.IDNumber != "110101199001011234" {
				t.Errorf("A001 期望证件号 110101199001011234, 实际 %s", n.IDNumber)
			}
		}
	}
}

func TestBuildFlowGraph_TxCountAndAmount(t *testing.T) {
	rows := []StandardRow{
		{Direction: "出", Amount: 10000, PayerAccount: "A", PayeeAccount: "B", TransactionTime: "2024-01-01 10:00:00"},
		{Direction: "出", Amount: 20000, PayerAccount: "A", PayeeAccount: "B", TransactionTime: "2024-01-01 11:00:00"},
		{Direction: "进", Amount: 30000, PayerAccount: "C", PayeeAccount: "A", TransactionTime: "2024-01-02 10:00:00"},
	}

	graph := BuildFlowGraph(rows, 100)

	for _, n := range graph.Nodes {
		if n.ID == "A" {
			if n.TxCount != 3 {
				t.Errorf("节点A期望3笔交易, 实际 %d", n.TxCount)
			}
			if n.OutCount != 2 {
				t.Errorf("节点A期望2笔转出, 实际 %d", n.OutCount)
			}
			if n.InCount != 1 {
				t.Errorf("节点A期望1笔转入, 实际 %d", n.InCount)
			}
			if n.Degree != 3 {
				t.Errorf("节点A期望度=3, 实际 %d", n.Degree)
			}
		}
	}

	for _, e := range graph.Edges {
		if e.Source == "A" && e.Target == "B" {
			if e.TxCount != 2 {
				t.Errorf("边A->B期望2笔交易, 实际 %d", e.TxCount)
			}
			if e.Amount != 300.00 {
				t.Errorf("边A->B期望金额300.00, 实际 %.2f", e.Amount)
			}
			if e.AvgAmount != 150.00 {
				t.Errorf("边A->B期望平均150.00, 实际 %.2f", e.AvgAmount)
			}
			if e.MaxAmount != 200.00 {
				t.Errorf("边A->B期望最大200.00, 实际 %.2f", e.MaxAmount)
			}
		}
	}
}

func TestBuildFlowGraph_IncomingEdge(t *testing.T) {
	rows := []StandardRow{
		{Direction: "出", Amount: 50000, PayerAccount: "A", PayeeAccount: "B", TransactionTime: "2024-01-01 10:00:00"},
		{Direction: "进", Amount: 30000, PayerAccount: "C", PayeeAccount: "A", TransactionTime: "2024-01-02 10:00:00"},
	}

	graph := BuildFlowGraph(rows, 100)
	if len(graph.Nodes) != 3 {
		t.Fatalf("期望3个节点(A,B,C), 实际 %d", len(graph.Nodes))
	}

	for _, n := range graph.Nodes {
		if n.ID == "A" {
			if n.OutCount != 1 {
				t.Errorf("节点A期望1笔转出(A->B), 实际 %d", n.OutCount)
			}
			if n.InCount != 1 {
				t.Errorf("节点A期望1笔转入(C->A), 实际 %d", n.InCount)
			}
			if n.TxCount != 2 {
				t.Errorf("节点A期望2笔合计, 实际 %d", n.TxCount)
			}
		}
	}
}
