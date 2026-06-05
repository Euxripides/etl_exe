# ETL Flow 完整验收测试报告

- 测试时间: 2026/6/5 16:22:41 - 2026/6/5 16:28:54
- 服务地址: http://127.0.0.1:15978
- 测试数据: D:\app\桌面\交易明细信息.xlsx
- 会话 ID: d5470fc9-d51
- 结果统计: PASS 18, WARN 0, FAIL 0

## 缺陷和优化项

未发现失败或警告项。

## 用例结果

| 用例 | 功能 | 结果 | 耗时(ms) | 关键证据 |
|---|---|---|---:|---|
| BOOT-001 | 健康检查 | PASS | 26 | {"status":"ok"} |
| AUTH-001 | 授权状态可用 | PASS | 2 | {"licensed":true,"customer":"验收测试","expires":"2036-06-02 01:34:08","features":["flow_graph"]} |
| DATA-001 | 测试数据文件可读 | PASS | 0 | {"file":"D:\\app\\桌面\\交易明细信息.xlsx","bytes":188879935} |
| IMPORT-001 | 本地路径导入真实 Excel | PASS | 22868 | {"session_id":"d5470fc9-d51","rows":1763740,"columns":["交易卡号","交易账号","交易方户名","交易方证件号码","交易方开户行","账户性质","交易时间","交易金额","交易余额","收付标志","交易对手账卡号","对手账户性质","现金标志","对手户名","对手身份证号","对手开户银行","摘要说明","交易币种","交易网点名称","交易发生地","交易是否成功","传票号","IP地址","MAC地址","对手交易余额","交易流水号",... |
| MAP-001 | 字段自动识别覆盖必填项 | PASS | 2 | {"source_name_column":"交易方户名","source_account_column":"交易卡号","source_id_column":"交易方证件号码","target_name_column":"对手户名","target_card_column":"交易对手账卡号","target_id_column":"对手身份证号","amount_column":"交易金额","time_column":"交易时间","direction_column":"收付标志","serial_colum... |
| MAP-002 | 保存资金流字段映射规则 | PASS | 4 | {"signature":"9aa41974c12121f1a4c699b239528e17bb01b390","status":"ok"} |
| VALUES-001 | 加载交易方筛选值 | PASS | 1 | {"column":"交易方户名","count":1,"first_values":["山东金晟大汽车销售服务有限公司"]} |
| VALUES-002 | 加载交易对手筛选值并搜索 | PASS | 1 | {"column":"对手户名","search":"傅洁","count":1,"first_values":["傅洁"]} |
| DIR-001 | 收付方向检查和规则补充 | PASS | 1 | {"column":"收付标志","unknown_values":[]} |
| BUILD-001 | 生成完整资金流图 | PASS | 255356 | {"rows":1763740,"nodes":573,"edges":600,"summary":{"total_rows":1763740,"total_amount":29982493480.48769,"in_count":504620,"in_amount":14993688543.059626,"out_count":1259120,"out_amount":14988804937.40634,"start_time":"2004-10-05 00:00:00","end_time":"2024-06-... |
| FILTER-001 | 方向筛选: 只看进账 | PASS | 6542 | {"rows":504620,"nodes":676,"edges":600,"summary":{"total_rows":504620,"total_amount":14993688543.059626,"in_count":504620,"in_amount":14993688543.059626,"out_count":0,"out_amount":0,"start_time":"2004-10-07 00:00:00","end_time":"2024-06-07 23:51:33"}} |
| FILTER-002 | 时间筛选 | PASS | 2583 | {"startDate":"2004-10-05","rows":2,"nodes":3,"edges":2} |
| FILTER-003 | 交易方字段筛选 | PASS | 11241 | {"source":"--","rows":0,"nodes":0,"edges":0} |
| FILTER-004 | 摘要/备注明细筛选有效性 | PASS | 3345 | {"warn":"","column":"摘要说明","value":"转取","all_rows":1763740,"filtered_rows":4194} |
| EDGE-001 | 边详情钻取 | PASS | 5577 | {"source":"0701210000004718","target":"990115621801410000030","edge_amount":742085291.659997,"edge_count":25803,"detail_rows":25803,"returned_rows":10000,"detail_amount":742085291.659997,"truncated":true} |
| HISTORY-001 | 历史列表和历史载入 | PASS | 6 | {"count":21,"selected":"d5470fc9-d51","has_file_paths":true,"file_paths":["D:\\app\\桌面\\交易明细信息.xlsx"]} |
| LEGACY-001 | 旧版映射/图谱/汇总/导出接口兼容 | PASS | 65215 | {"legacy_nodes":573,"legacy_edges":600,"filter_nodes":676,"export_csv_bytes":328820642,"export_graph_bytes":53692,"subjects":403110} |
| SEC-001 | 授权注销接口安全性检查 | PASS | 3 | {"status":400,"detail":"请提交确认参数","licensed_after":true} |

## 备注

- 无
