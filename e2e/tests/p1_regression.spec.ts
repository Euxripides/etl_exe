import { test } from '@playwright/test';
import * as fs from 'fs';
import * as path from 'path';

const BASE_URL = 'http://127.0.0.1:15978';
const TEST_CSV = 'E:\\项目\\传销\\梅州\\2 调单\\清洗\\20240812\\交易明细信息_2.csv';
const REPORTS_DIR = path.resolve(__dirname, '..', 'reports');

test.setTimeout(300000);

test('P1 regression test', async ({ page }) => {
  const netErrors: string[] = [];
  const consoleErrors: string[] = [];
  const results: any = {};

  page.on('response', r => { if ([404,500].includes(r.status())) netErrors.push(`${r.status()} ${r.url()}`); });
  page.on('console', m => { if (m.type() === 'error') consoleErrors.push(m.text()); });
  page.on('pageerror', e => consoleErrors.push(e.message));

  fs.mkdirSync(REPORTS_DIR, { recursive: true });
  fs.mkdirSync(path.join(REPORTS_DIR, 'screenshots'), { recursive: true });
  const shot = (name: string) => page.screenshot({ path: path.join(REPORTS_DIR, 'screenshots', name) }).catch(() => {});

  function save() {
    results._netErrors = netErrors;
    results._consoleErrors = consoleErrors;
    fs.writeFileSync(path.join(REPORTS_DIR, 'p1_regression_results.json'), JSON.stringify(results, null, 2));
  }

  // ===== NAVIGATE =====
  await page.goto(BASE_URL, { waitUntil: 'domcontentloaded', timeout: 20000 });
  await page.waitForTimeout(2000);
  const isLicensed = !(await page.locator('input[placeholder*="激活码"]').isVisible({ timeout: 3000 }).catch(() => false));
  if (!isLicensed) { results.licensed = false; save(); return; }

  // ===== IMPORT =====
  console.log('--- IMPORT ---');
  await page.locator('button:has-text("选择来源数据")').first().click();
  await page.waitForTimeout(1000);
  await page.locator('button:has-text("选择文件")').click();
  const [fc] = await Promise.all([page.waitForEvent('filechooser', { timeout: 10000 }), page.locator('button:has-text("选择文件")').click().catch(() => {})]);
  if (!fc) { results.import = 'FAIL: filechooser'; save(); return; }
  await fc.setFiles(TEST_CSV);
  await page.waitForTimeout(2000);
  await page.waitForTimeout(1000);

  const importResp = await Promise.all([
    page.waitForResponse(r => r.url().includes('/api/flow/import'), { timeout: 60000 }),
    page.locator('button:has-text("导入数据")').click(),
  ]);
  const importBody = await importResp[0].json();
  const sessionId = importBody.session_id;
  results.import = { ok: true, rows: importBody.rows, cols: importBody.columns?.length };
  console.log(`Import: ${importBody.rows} rows`);

  // Wait briefly for UI update
  await page.locator('.ant-modal:visible').waitFor({ state: 'hidden', timeout: 10000 }).catch(() => {});
  await page.waitForTimeout(2000);

  // ===== BUILD GRAPH (via direct API with auto-mapping) =====
  console.log('--- BUILD ---');
  let buildBody: any = null;
  const columns = importBody.columns || [];

  // Build auto-mapping from column names
  const mapping: Record<string, string> = {};
  for (const col of columns) {
    const c = col.toLowerCase();
    if (/金额/.test(col)) mapping.amount_column = col;
    if (/时间|日期/.test(col)) mapping.time_column = col;
    if (/方向|收支|进出/.test(col)) mapping.direction_column = col;
    if (/流水号/.test(col)) mapping.serial_column = col;
    if (/摘要/.test(col)) mapping.summary_column = col;
    if (/备注/.test(col)) mapping.remark_column = col;
    if (/付款方.*账号|付款账号|付款方.{0,2}$|来源/.test(col)) mapping.source_account_column = col;
    if (/付款方.*户名|付款户名/.test(col)) mapping.source_name_column = col;
    if (/收款方.*账号|收款账号|收款方.{0,2}$|目标/.test(col)) mapping.target_card_column = col;
    if (/收款方.*户名|收款户名/.test(col)) mapping.target_name_column = col;
  }
  
  // Fallback: use first two non-amount columns as source/target
  const nonMappingCols = columns.filter((c: string) => !Object.values(mapping).includes(c));
  if (!mapping.source_name_column && nonMappingCols.length > 0) mapping.source_column = nonMappingCols[0];
  if (!mapping.target_name_column && nonMappingCols.length > 1) mapping.target_column = nonMappingCols[1];

  const buildPayload = { session_id: sessionId, ...mapping };
  console.log('Build payload mapping:', JSON.stringify(mapping));

  try {
    const buildResp = await page.evaluate(async (payload: any) => {
      const r = await fetch('http://127.0.0.1:15978/api/flow/build', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      });
      return { status: r.status, body: await r.text() };
    }, buildPayload);
    
    if (buildResp.status === 200) {
      buildBody = JSON.parse(buildResp.body);
      results.graph = { ok: true, nodes: buildBody.nodes?.length, edges: buildBody.edges?.length, rows: buildBody.rows };
      console.log(`Graph API: ${buildBody.nodes?.length} nodes, ${buildBody.edges?.length} edges, ${buildBody.rows} rows`);
    } else {
      results.graph = { ok: false, status: buildResp.status, body: buildResp.body.substring(0, 300) };
      console.log(`Build failed: ${buildResp.status} ${buildResp.body.substring(0, 300)}`);
    }
  } catch (e: any) {
    results.graph = { ok: false, error: e.message };
  }

  if (buildBody) {
    results.graph = { ok: true, nodes: buildBody.nodes?.length, edges: buildBody.edges?.length };
    console.log(`Graph: ${buildBody.nodes?.length} nodes, ${buildBody.edges?.length} edges`);
  } else {
    // Fallback: try legacy build API
    console.log('Build button failed, trying direct API');
    try {
      buildBody = await page.evaluate(async (sid: string) => {
        const r = await fetch('http://127.0.0.1:15978/api/graph/build', {
          method: 'POST', headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ session_id: sid }),
        });
        return await r.json();
      }, sessionId);
      results.graph = { ok: true, nodes: buildBody.nodes?.length, edges: buildBody.edges?.length, method: 'direct_api' };
    } catch {
      results.graph = { ok: false, reason: 'both methods failed' };
    }
  }

  // Give canvas a few seconds to try rendering (non-blocking)
  await page.waitForTimeout(3000);
  await shot('regression_01_overview.png');

  // Check if any nodes rendered
  const renderedNodes = await page.locator('.react-flow__node').count();
  results.canvasNodes = renderedNodes;
  console.log(`Rendered nodes: ${renderedNodes}`);

  // ===== P1-003: EXPORT =====
  console.log('--- P1-003: EXPORT ---');
  const exportBtns = page.locator('button:has-text("导出")');
  const expCount = await exportBtns.count();
  results.P1_003 = { buttonsVisible: expCount };

  if (expCount > 0) {
    for (let i = 0; i < expCount; i++) {
      const text = await exportBtns.nth(i).textContent();
      if (text && /导出|Export/.test(text)) {
        results.P1_003.buttonText = text;
        const downloadP = page.waitForEvent('download', { timeout: 10000 }).catch(() => null);
        await exportBtns.nth(i).click();
        await page.waitForTimeout(2000);
        const download = await downloadP;
        results.P1_003.download = download ? { filename: download.suggestedFilename() } : { triggered: false };
        break;
      }
    }
  }
  await shot('regression_02_export.png');

  // ===== P1-005: EDGE DETAIL ====
  console.log('--- P1-005: EDGE DETAIL ---');
  const edges = page.locator('.react-flow__edge');
  const edgeCount = await edges.count();
  results.P1_005 = { edgesVisible: edgeCount };

  if (edgeCount > 0) {
    try {
      await edges.first().click({ timeout: 3000 });
      await page.waitForTimeout(2000);
      const detailModal = page.locator('.ant-modal:visible, .ant-drawer:visible');
      results.P1_005.modalOpened = await detailModal.isVisible({ timeout: 3000 }).catch(() => false);
      
      if (results.P1_005.modalOpened) {
        const rows = await page.locator('.ant-table-row').count();
        results.P1_005.detailRows = rows;
        results.P1_005.hasPagination = await page.locator('.ant-pagination').isVisible().catch(() => false);
        await shot('regression_03_edge_detail.png');
        await page.locator('.ant-modal-close, .ant-drawer-close').first().click({ timeout: 1000 }).catch(() => {});
        await page.waitForTimeout(500);
      }
    } catch (e: any) {
      results.P1_005.error = e.message;
    }
  }

  // ===== P1-007: SUBJECT SEARCH (API) =====
  console.log('--- P1-007: SUBJECT SEARCH ---');
  try {
    const searchR = await page.evaluate(async (sid) => {
      const r = await fetch(`http://127.0.0.1:15978/api/subject/search?session_id=${sid}&q=`);
      return { status: r.status, hasData: r.status === 200 };
    }, sessionId);
    results.P1_007 = { apiStatus: searchR.status, apiWorking: searchR.status === 200 };
    if (searchR.status === 200) {
      const body = await page.evaluate(async (sid) => {
        const r = await fetch(`http://127.0.0.1:15978/api/subject/search?session_id=${sid}&q=`);
        return await r.json();
      }, sessionId);
      results.P1_007.subjectCount = body.subjects?.length || 0;
    }
  } catch (e: any) {
    results.P1_007 = { error: e.message };
  }

  // ===== P1-010: FILTER VALUES (API) =====
  console.log('--- P1-010: FILTER VALUES ---');
  try {
    const valsR = await page.evaluate(async (sid) => {
      const r = await fetch('http://127.0.0.1:15978/api/flow/values', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ session_id: sid, column: '', search: '', limit: 10 }),
      });
      return { status: r.status };
    }, sessionId);
    results.P1_010 = { apiStatus: valsR.status };

    // Test with a specific column if we have columns
    const cols = importBody.columns?.[0];
    if (cols) {
      const valsR2 = await page.evaluate(async (sid: string, col: string) => {
        const r = await fetch('http://127.0.0.1:15978/api/flow/values', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ session_id: sid, column: col, search: '', limit: 10 }),
        });
        const body = await r.json();
        return { status: r.status, valueCount: body.values?.length };
      }, sessionId, cols);
      results.P1_010.withColumn = valsR2;
    }
  } catch (e: any) {
    results.P1_010 = { error: e.message };
  }

  // ===== P1-008: DIRECTION RULES (API) =====
  console.log('--- P1-008: DIRECTION RULES ---');
  try {
    const dirR = await page.evaluate(async () => {
      const r = await fetch('http://127.0.0.1:15978/api/flow/direction-rules', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ aliases: { 'inbound': '进', 'outbound': '出' } }),
      });
      return { status: r.status };
    });
    results.P1_008 = { saveStatus: dirR.status, working: dirR.status === 200 };
  } catch (e: any) {
    results.P1_008 = { error: e.message };
  }

  // ===== P1-011: ADD NODE ====
  console.log('--- P1-011: ADD NODE ---');
  try {
    const addBtn = page.locator('button.graph-add-node-btn').first();
    if (await addBtn.isVisible({ timeout: 3000 }).catch(() => false)) {
      await addBtn.click();
      await page.waitForTimeout(1500);
      results.P1_011 = { modalOpened: await page.locator('.ant-modal:visible').isVisible({ timeout: 2000 }).catch(() => false) };
      await shot('regression_04_add_node.png');
      await page.locator('.ant-modal-close, .ant-btn:has-text("取消")').first().click({ timeout: 1000 }).catch(() => {});
      await page.waitForTimeout(500);
    } else {
      results.P1_011 = { buttonFound: false };
    }
  } catch (e: any) {
    results.P1_011 = { error: e.message };
  }

  // ===== FINAL =====
  await shot('regression_05_final.png');
  save();

  console.log('\n=== RESULTS ===');
  Object.entries(results).forEach(([k, v]) => {
    if (k.startsWith('P1_') || k === 'graph' || k === 'import' || k === 'canvasNodes') {
      console.log(`${k}: ${JSON.stringify(v)}`);
    }
  });
  console.log(`Net errors: ${netErrors.length} | Console errors: ${consoleErrors.length}`);
  netErrors.forEach(e => console.log(`  NET: ${e}`));
  consoleErrors.forEach(e => console.log(`  CONSOLE: ${e}`));
});
