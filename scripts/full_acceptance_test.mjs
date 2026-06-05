import fs from 'node:fs';
import path from 'node:path';

const BASE_URL = process.env.BASE_URL || 'http://127.0.0.1:15978';
const DATA_FILE = process.env.DATA_FILE || 'D:\\app\\桌面\\交易明细信息.xlsx';
const OUT_DIR = path.resolve('output', 'acceptance-2026-06-04');
const JSON_OUT = path.join(OUT_DIR, 'full-acceptance-result.json');
const MD_OUT = path.join(OUT_DIR, 'full-acceptance-report.md');

fs.mkdirSync(OUT_DIR, { recursive: true });

const startedAt = new Date();
const cases = [];
const notes = [];
let dataset = null;
let sessionId = '';
let mapping = {};
let graph = null;

function nowIso() {
  return new Date().toISOString();
}

function durationMs(t0) {
  return Date.now() - t0;
}

function addCase(id, title, status, ms, evidence = {}, issue = '') {
  cases.push({ id, title, status, duration_ms: ms, evidence, issue });
  const mark = status === 'PASS' ? 'PASS' : status === 'WARN' ? 'WARN' : 'FAIL';
  console.log(`[${mark}] ${id} ${title} (${ms} ms)`);
  if (issue) console.log(`  ${issue}`);
}

function summarizePayload(payload, max = 900) {
  const text = JSON.stringify(payload);
  return text.length > max ? text.slice(0, max) + '...' : text;
}

async function request(method, urlPath, body, options = {}) {
  const timeoutMs = options.timeoutMs ?? 5000;
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), timeoutMs);
  const headers = { ...(options.headers || {}) };
  const init = { method, headers, signal: controller.signal };
  if (body !== undefined) {
    if (body instanceof FormData) {
      init.body = body;
    } else {
      init.body = JSON.stringify(body);
      init.headers['Content-Type'] = 'application/json';
    }
  }
  const t0 = Date.now();
  try {
    const response = await fetch(`${BASE_URL}${urlPath}`, init);
    const contentType = response.headers.get('content-type') || '';
    let payload;
    if (contentType.includes('application/json')) {
      payload = await response.json();
    } else {
      const buffer = await response.arrayBuffer();
      payload = { bytes: buffer.byteLength, contentType };
    }
    return { response, payload, duration: durationMs(t0) };
  } finally {
    clearTimeout(timer);
  }
}

async function runCase(id, title, fn) {
  const t0 = Date.now();
  try {
    const evidence = await fn();
    addCase(id, title, 'PASS', durationMs(t0), evidence);
    return evidence;
  } catch (error) {
    addCase(id, title, 'FAIL', durationMs(t0), {}, error?.message || String(error));
    return null;
  }
}

async function runWarnCase(id, title, fn) {
  const t0 = Date.now();
  try {
    const evidence = await fn();
    addCase(id, title, evidence?.warn ? 'WARN' : 'PASS', durationMs(t0), evidence, evidence?.warn || '');
    return evidence;
  } catch (error) {
    addCase(id, title, 'WARN', durationMs(t0), {}, error?.message || String(error));
    return null;
  }
}

function assert(condition, message) {
  if (!condition) throw new Error(message);
}

function normalizeColumn(value) {
  return String(value || '').trim().replace(/^\uFEFF/, '').toLowerCase();
}

function pickColumn(columns, keywords) {
  return columns.find((col) => keywords.some((kw) => normalizeColumn(col).includes(normalizeColumn(kw))));
}

function autoMapping(columns) {
  const m = {};
  const pick = (key, keywords) => {
    const col = pickColumn(columns, keywords);
    if (col) m[key] = col;
  };
  pick('source_name_column', ['交易方户名', '交易户名', '主体户名', '户名', '付款方户名', '付款方']);
  pick('source_account_column', ['交易方账户', '交易账号', '交易卡号', '主体账号', '付款方账号', '付款方账户', '账号']);
  pick('source_id_column', ['交易方身份证号', '交易方证件', '付款方证件', '证件']);
  pick('source_label_column', ['交易方标签', '主体标签', '标签']);
  pick('target_name_column', ['对手户名', '交易对手户名', '收款方户名', '收款方', '对方户名']);
  pick('target_card_column', ['交易对手账卡号', '对手账卡号', '对手账号', '收款方账号', '收款方账户']);
  pick('target_id_column', ['对手身份证号', '对手证件', '收款方证件']);
  pick('target_label_column', ['对手标签', '交易对手标签']);
  pick('amount_column', ['交易金额', '金额', '发生额']);
  pick('time_column', ['交易时间', '交易日期', '时间', '日期']);
  pick('direction_column', ['收付标志', '收支方向', '借贷标志', '方向', '收支']);
  pick('serial_column', ['交易流水号', '流水号', '交易号', '订单号']);
  pick('summary_column', ['摘要说明', '摘要', '交易摘要', '说明']);
  pick('remark_column', ['备注', '附言', '用途']);
  m.source_column = m.source_name_column || m.source_account_column || m.source_id_column;
  m.target_column = m.target_name_column || m.target_card_column || m.target_id_column;
  return m;
}

function mappingArray(m) {
  const out = [];
  const add = (key, target) => {
    if (m[key]) out.push({ source_column: m[key], target_field: target });
  };
  add('source_name_column', '付款方户名');
  add('source_account_column', '付款方账号');
  add('source_id_column', '付款方证件号');
  add('target_name_column', '收款方户名');
  add('target_card_column', '收款方账号');
  add('target_id_column', '收款方证件号');
  add('amount_column', '交易金额');
  add('time_column', '交易时间');
  add('direction_column', '收支方向');
  add('serial_column', '交易流水号');
  add('summary_column', '交易摘要');
  add('remark_column', '交易备注');
  return out;
}

function inferDirectionAlias(value) {
  const s = String(value);
  if (/[收入收款转入入账贷C]/i.test(s)) return '进';
  if (/[支出付款转出出账借D]/i.test(s)) return '出';
  return '出';
}

async function pollImport(session) {
  const deadline = Date.now() + 10 * 60 * 1000;
  let last = null;
  while (Date.now() < deadline) {
    await new Promise((resolve) => setTimeout(resolve, 500));
    const { response, payload } = await request('GET', `/api/flow/import-progress/${encodeURIComponent(session)}`, undefined, { timeoutMs: 5000 });
    assert(response.ok, `导入进度接口失败: ${response.status} ${summarizePayload(payload)}`);
    last = payload;
    if (payload.status === 'error') throw new Error(payload.error || '导入解析失败');
    if (payload.status === 'done' && payload.result) return payload;
  }
  throw new Error(`导入解析超时，最后进度: ${summarizePayload(last)}`);
}

function baseBuildPayload(extra = {}) {
  return {
    session_id: sessionId,
    ...mapping,
    max_edges: 600,
    ...extra,
  };
}

await runCase('BOOT-001', '健康检查', async () => {
  const { response, payload } = await request('GET', '/api/health');
  assert(response.ok && payload.status === 'ok', `健康检查异常: ${summarizePayload(payload)}`);
  return payload;
});

await runCase('AUTH-001', '授权状态可用', async () => {
  const { response, payload } = await request('GET', '/api/license/status');
  assert(response.ok, `授权状态请求失败: ${response.status}`);
  assert(payload.licensed === true, `授权不可用: ${summarizePayload(payload)}`);
  return {
    licensed: payload.licensed,
    customer: payload.customer,
    expires: payload.licenseExpiresAt,
    features: payload.features,
  };
});

await runCase('DATA-001', '测试数据文件可读', async () => {
  const stat = fs.statSync(DATA_FILE);
  assert(stat.size > 0, '测试数据为空');
  return { file: DATA_FILE, bytes: stat.size };
});

await runCase('IMPORT-001', '本地路径导入真实 Excel', async () => {
  const { response, payload } = await request('POST', '/api/flow/import-paths', { file_paths: [DATA_FILE] });
  assert(response.ok && payload.session_id, `路径导入启动失败: ${response.status} ${summarizePayload(payload)}`);
  sessionId = payload.session_id;
  const progress = await pollImport(sessionId);
  dataset = progress.result;
  assert(dataset.rows > 0, `导入行数异常: ${summarizePayload(dataset)}`);
  assert(Array.isArray(dataset.columns) && dataset.columns.length > 0, '未返回字段列表');
  return {
    session_id: sessionId,
    rows: dataset.rows,
    columns: dataset.columns,
    sample_count: dataset.sample?.length || 0,
    progress_rows_total: progress.rows_total,
    progress_rows_parsed: progress.rows_parsed,
  };
});

await runCase('MAP-001', '字段自动识别覆盖必填项', async () => {
  mapping = autoMapping(dataset.columns || []);
  const missing = ['source_column', 'target_column', 'amount_column'].filter((key) => !mapping[key]);
  assert(missing.length === 0, `自动识别缺少必填字段: ${missing.join(', ')}; columns=${dataset.columns.join(', ')}`);
  return mapping;
});

await runCase('MAP-002', '保存资金流字段映射规则', async () => {
  const { response, payload } = await request('POST', '/api/flow/mapping-rules', { columns: dataset.columns, mapping });
  assert(response.ok, `保存映射失败: ${response.status} ${summarizePayload(payload)}`);
  return payload;
});

await runCase('VALUES-001', '加载交易方筛选值', async () => {
  const col = mapping.source_column;
  const { response, payload } = await request('POST', '/api/flow/values', { session_id: sessionId, column: col, search: '', limit: 20 }, { timeoutMs: 300000 });
  assert(response.ok, `取值失败: ${response.status} ${summarizePayload(payload)}`);
  assert(Array.isArray(payload.values), 'values 不是数组');
  return { column: col, count: payload.values.length, first_values: payload.values.slice(0, 5) };
});

await runCase('VALUES-002', '加载交易对手筛选值并搜索', async () => {
  const col = mapping.target_column;
  const sample = dataset.sample?.find((row) => row[col])?.[col] || '';
  const search = String(sample).slice(0, 2);
  const { response, payload } = await request('POST', '/api/flow/values', { session_id: sessionId, column: col, search, limit: 20 }, { timeoutMs: 300000 });
  assert(response.ok, `搜索取值失败: ${response.status} ${summarizePayload(payload)}`);
  assert(Array.isArray(payload.values), 'values 不是数组');
  return { column: col, search, count: payload.values.length, first_values: payload.values.slice(0, 5) };
});

await runCase('DIR-001', '收付方向检查和规则补充', async () => {
  if (!mapping.direction_column) return { skipped: '源数据未识别到方向字段' };
  const { response, payload } = await request('POST', '/api/flow/direction-check', { session_id: sessionId, column: mapping.direction_column }, { timeoutMs: 300000 });
  assert(response.ok, `方向检查失败: ${response.status} ${summarizePayload(payload)}`);
  const unknown = payload.unknown_values || [];
  if (unknown.length > 0) {
    const aliases = {};
    for (const v of unknown) aliases[v] = inferDirectionAlias(v);
    const saved = await request('POST', '/api/flow/direction-rules', { aliases });
    assert(saved.response.ok, `方向规则保存失败: ${saved.response.status} ${summarizePayload(saved.payload)}`);
    return { column: mapping.direction_column, unknown_values: unknown, aliases };
  }
  return { column: mapping.direction_column, unknown_values: [] };
});

await runCase('BUILD-001', '生成完整资金流图', async () => {
  const { response, payload } = await request('POST', '/api/flow/build', baseBuildPayload(), { timeoutMs: 10 * 60 * 1000 });
  assert(response.ok, `建图失败: ${response.status} ${summarizePayload(payload, 1600)}`);
  graph = payload;
  assert(Array.isArray(payload.nodes) && Array.isArray(payload.edges), '建图结果缺少 nodes/edges');
  assert(payload.nodes.length > 0, '建图结果节点为空');
  assert(payload.edges.length > 0, '建图结果边为空');
  return {
    rows: payload.rows,
    nodes: payload.nodes.length,
    edges: payload.edges.length,
    summary: payload.summary,
    first_edge: payload.edges[0],
  };
});

await runWarnCase('FILTER-001', '方向筛选: 只看进账', async () => {
  if (!graph) throw new Error('建图失败，无法继续筛选测试');
  const { response, payload } = await request('POST', '/api/flow/build', baseBuildPayload({ directions: ['进'] }), { timeoutMs: 10 * 60 * 1000 });
  assert(response.ok, `进账筛选失败: ${response.status} ${summarizePayload(payload)}`);
  return { rows: payload.rows, nodes: payload.nodes?.length || 0, edges: payload.edges?.length || 0, summary: payload.summary };
});

await runWarnCase('FILTER-002', '时间筛选', async () => {
  if (!graph?.summary?.start_time) throw new Error('缺少可用时间范围');
  const startDate = String(graph.summary.start_time).slice(0, 10);
  const { response, payload } = await request('POST', '/api/flow/build', baseBuildPayload({ start_date: startDate, end_date: startDate }), { timeoutMs: 10 * 60 * 1000 });
  assert(response.ok, `时间筛选失败: ${response.status} ${summarizePayload(payload)}`);
  return { startDate, rows: payload.rows, nodes: payload.nodes?.length || 0, edges: payload.edges?.length || 0 };
});

await runWarnCase('FILTER-003', '交易方字段筛选', async () => {
  if (!graph?.nodes?.length) throw new Error('缺少节点');
  const source = graph.nodes[0].id;
  const { response, payload } = await request('POST', '/api/flow/build', baseBuildPayload({ source_filters: [{ column: mapping.source_column, values: [source] }] }), { timeoutMs: 10 * 60 * 1000 });
  assert(response.ok, `交易方筛选失败: ${response.status} ${summarizePayload(payload)}`);
  return { source, rows: payload.rows, nodes: payload.nodes?.length || 0, edges: payload.edges?.length || 0 };
});

await runWarnCase('FILTER-004', '摘要/备注明细筛选有效性', async () => {
  if (!graph?.preview?.length) throw new Error('缺少预览行');
  const detailColumn = mapping.summary_column || mapping.remark_column || mapping.serial_column;
  if (!detailColumn) throw new Error('未识别明细筛选字段');
  const value = String(graph.preview.find((row) => row[detailColumn])?.[detailColumn] || '').slice(0, 8);
  if (!value) throw new Error('样本中明细字段为空');
  const { response, payload } = await request('POST', '/api/flow/build', baseBuildPayload({ detail_filters: [{ column: detailColumn, values: [value] }] }), { timeoutMs: 10 * 60 * 1000 });
  assert(response.ok, `明细筛选请求失败: ${response.status} ${summarizePayload(payload)}`);
  const sameAsAll = payload.rows === graph.rows;
  return {
    warn: sameAsAll ? '明细筛选后行数与全量完全一致，疑似 detail_filters 未生效' : '',
    column: detailColumn,
    value,
    all_rows: graph.rows,
    filtered_rows: payload.rows,
  };
});

await runCase('EDGE-001', '边详情钻取', async () => {
  assert(graph?.edges?.length, '缺少边');
  const edge = graph.edges[0];
  const { response, payload } = await request('POST', '/api/flow/edge-detail/imported', {
    ...baseBuildPayload(),
    source: edge.source,
    target: edge.target,
    limit: 10000,
  }, { timeoutMs: 10 * 60 * 1000 });
  assert(response.ok, `边详情失败: ${response.status} ${summarizePayload(payload)}`);
  assert(payload.total_rows >= 0 && Array.isArray(payload.rows), '边详情结构异常');
  return {
    source: edge.source,
    target: edge.target,
    edge_amount: edge.amount,
    edge_count: edge.tx_count,
    detail_rows: payload.total_rows,
    returned_rows: payload.returned_rows,
    detail_amount: payload.amount,
    truncated: payload.truncated,
  };
});

await runCase('HISTORY-001', '历史列表和历史载入', async () => {
  const list = await request('GET', '/api/flow/history', undefined, { timeoutMs: 300000 });
  assert(list.response.ok, `历史列表失败: ${list.response.status} ${summarizePayload(list.payload)}`);
  const item = (list.payload.items || []).find((x) => x.job_id === sessionId) || (list.payload.items || [])[0];
  assert(item, '历史列表为空');
  const detail = await request('GET', `/api/flow/history/${encodeURIComponent(item.job_id)}`, undefined, { timeoutMs: 300000 });
  assert(detail.response.ok, `历史详情失败: ${detail.response.status} ${summarizePayload(detail.payload)}`);
  return {
    count: list.payload.items?.length || 0,
    selected: item.job_id,
    has_file_paths: Array.isArray(detail.payload.file_paths) && detail.payload.file_paths.length > 0,
    file_paths: detail.payload.file_paths,
  };
});

await runWarnCase('LEGACY-001', '旧版映射/图谱/汇总/导出接口兼容', async () => {
  const auto = await request('POST', '/api/mapping/auto', { columns: dataset.columns }, { timeoutMs: 300000 });
  assert(auto.response.ok, `旧自动映射失败: ${auto.response.status} ${summarizePayload(auto.payload)}`);
  const confirm = await request('POST', '/api/mapping/confirm', { session_id: sessionId, mapping: mappingArray(mapping) }, { timeoutMs: 300000 });
  assert(confirm.response.ok, `旧确认映射失败: ${confirm.response.status} ${summarizePayload(confirm.payload)}`);
  const legacyGraph = await request('POST', '/api/graph/build', { session_id: sessionId, max_edges: 600 }, { timeoutMs: 300000 });
  assert(legacyGraph.response.ok, `旧建图失败: ${legacyGraph.response.status} ${summarizePayload(legacyGraph.payload)}`);
  const filter = await request('POST', '/api/graph/filter', { session_id: sessionId, filter: { direction: '进' } }, { timeoutMs: 300000 });
  assert(filter.response.ok, `旧筛选失败: ${filter.response.status} ${summarizePayload(filter.payload)}`);
  const summary = await request('GET', `/api/summary?session_id=${encodeURIComponent(sessionId)}`, undefined, { timeoutMs: 300000 });
  assert(summary.response.ok, `旧汇总失败: ${summary.response.status} ${summarizePayload(summary.payload)}`);
  const subject = await request('GET', `/api/subject/search?session_id=${encodeURIComponent(sessionId)}&q=`, undefined, { timeoutMs: 300000 });
  assert(subject.response.ok, `主体搜索失败: ${subject.response.status} ${summarizePayload(subject.payload)}`);
  const csv = await request('GET', `/api/export/csv?session_id=${encodeURIComponent(sessionId)}`, undefined, { timeoutMs: 300000 });
  assert(csv.response.ok && csv.payload.bytes > 0, `标准化CSV导出失败: ${csv.response.status} ${summarizePayload(csv.payload)}`);
  const graphCsv = await request('GET', `/api/export/graph?session_id=${encodeURIComponent(sessionId)}`, undefined, { timeoutMs: 300000 });
  assert(graphCsv.response.ok && graphCsv.payload.bytes > 0, `图谱CSV导出失败: ${graphCsv.response.status} ${summarizePayload(graphCsv.payload)}`);
  return {
    legacy_nodes: legacyGraph.payload.nodes?.length || 0,
    legacy_edges: legacyGraph.payload.edges?.length || 0,
    filter_nodes: filter.payload.nodes?.length || 0,
    export_csv_bytes: csv.payload.bytes,
    export_graph_bytes: graphCsv.payload.bytes,
    subjects: subject.payload.subjects?.length || 0,
  };
});

await runCase('SEC-001', '授权注销接口安全性检查', async () => {
  const before = await request('GET', '/api/license/status');
  assert(before.response.ok && before.payload.licensed === true, `安全检查前授权不可用: ${summarizePayload(before.payload)}`);
  const blocked = await request('POST', '/api/license/deactivate', undefined);
  assert(blocked.response.status === 400, `空 POST 注销应被拒绝，实际状态: ${blocked.response.status} ${summarizePayload(blocked.payload)}`);
  const after = await request('GET', '/api/license/status');
  assert(after.response.ok && after.payload.licensed === true, `空 POST 注销后授权丢失: ${summarizePayload(after.payload)}`);
  return { status: blocked.response.status, detail: blocked.payload.detail, licensed_after: after.payload.licensed };
});

const finishedAt = new Date();
const result = {
  started_at: startedAt.toISOString(),
  finished_at: finishedAt.toISOString(),
  base_url: BASE_URL,
  data_file: DATA_FILE,
  session_id: sessionId,
  cases,
  notes,
  totals: {
    pass: cases.filter((x) => x.status === 'PASS').length,
    warn: cases.filter((x) => x.status === 'WARN').length,
    fail: cases.filter((x) => x.status === 'FAIL').length,
  },
};

fs.writeFileSync(JSON_OUT, JSON.stringify(result, null, 2), 'utf8');

const bugRows = cases
  .filter((x) => x.status !== 'PASS')
  .map((x, i) => `| ${i + 1} | ${x.status} | ${x.id} | ${x.title} | ${String(x.issue || x.evidence?.warn || '').replace(/\|/g, '/')} |`);

const md = [
  '# ETL Flow 完整验收测试报告',
  '',
  `- 测试时间: ${startedAt.toLocaleString('zh-CN')} - ${finishedAt.toLocaleString('zh-CN')}`,
  `- 服务地址: ${BASE_URL}`,
  `- 测试数据: ${DATA_FILE}`,
  `- 会话 ID: ${sessionId || '未生成'}`,
  `- 结果统计: PASS ${result.totals.pass}, WARN ${result.totals.warn}, FAIL ${result.totals.fail}`,
  '',
  '## 缺陷和优化项',
  '',
  bugRows.length ? '| # | 等级 | 用例 | 功能 | 现象 |\n|---|---|---|---|---|\n' + bugRows.join('\n') : '未发现失败或警告项。',
  '',
  '## 用例结果',
  '',
  '| 用例 | 功能 | 结果 | 耗时(ms) | 关键证据 |',
  '|---|---|---|---:|---|',
  ...cases.map((x) => `| ${x.id} | ${x.title} | ${x.status} | ${x.duration_ms} | ${summarizePayload(x.evidence, 260).replace(/\|/g, '/')} |`),
  '',
  '## 备注',
  '',
  ...(notes.length ? notes.map((n) => `- ${n}`) : ['- 无']),
  '',
].join('\n');

fs.writeFileSync(MD_OUT, md, 'utf8');
console.log(`JSON_RESULT=${JSON_OUT}`);
console.log(`MD_REPORT=${MD_OUT}`);
