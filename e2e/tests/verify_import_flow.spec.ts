import { test } from '@playwright/test';
import * as fs from 'fs';
import * as path from 'path';

const BASE_URL = process.env.REBUILD_URL || 'http://127.0.0.1:15978';
const TEST_CSV = 'E:\\项目\\传销\\梅州\\2 调单\\清洗\\20240812\\交易明细信息_2.csv';
const REPORTS_DIR = path.resolve(__dirname, '..', 'reports');

test('Verify full import + build flow', async ({ page }) => {
  const logs: string[] = [];
  const apiCalls: string[] = [];

  page.on('response', resp => {
    if (resp.url().includes('/api/')) {
      apiCalls.push(`${resp.status()} ${resp.request().method()} ${resp.url()}`);
    }
  });
  page.on('console', msg => {
    if (msg.type() === 'error') logs.push(`CONSOLE: ${msg.text()}`);
  });

  fs.mkdirSync(path.join(REPORTS_DIR, 'screenshots'), { recursive: true });

  // Step 1: Navigate
  await page.goto(BASE_URL, { waitUntil: 'networkidle', timeout: 30000 });
  await page.waitForTimeout(3000);

  const isLicensed = !(await page.locator('input[placeholder*="激活码"]').isVisible({ timeout: 3000 }).catch(() => false));
  if (!isLicensed) {
    console.log('NOT LICENSED - cannot test');
    return;
  }

  // Step 2: Open source modal
  const sourceBtn = page.locator('button:has-text("选择来源数据")').first();
  await sourceBtn.click();
  await page.waitForTimeout(1000);

  const modal = page.locator('.ant-modal:visible');
  if (!(await modal.isVisible().catch(() => false))) {
    console.log('FAIL: Source modal not visible');
    fs.writeFileSync(path.join(REPORTS_DIR, 'import_flow_result.json'), JSON.stringify({ status: 'FAIL', reason: 'modal not visible' }));
    return;
  }
  console.log('OK: Source modal opened');

  // Step 3: Upload CSV using file chooser
  const uploadBtn = modal.locator('button:has-text("选择文件")');
  if (!(await uploadBtn.isVisible({ timeout: 2000 }).catch(() => false))) {
    console.log('FAIL: Upload button not visible');
    return;
  }

  const [fileChooser] = await Promise.all([
    page.waitForEvent('filechooser', { timeout: 10000 }),
    uploadBtn.click(),
  ]);
  await fileChooser.setFiles(TEST_CSV);
  await page.waitForTimeout(2000);
  console.log('OK: CSV file selected');

  // Check file name appears
  const fileDisplay = modal.locator('.selected-files');
  const fileText = await fileDisplay.textContent();
  console.log(`File display: ${fileText}`);

  // Step 4: Click "导入数据" button
  const importBtn = modal.locator('button:has-text("导入数据")');
  if (!(await importBtn.isEnabled({ timeout: 2000 }).catch(() => false))) {
    console.log('FAIL: Import button disabled');
    fs.writeFileSync(path.join(REPORTS_DIR, 'import_flow_result.json'), JSON.stringify({ status: 'FAIL', reason: 'import button disabled' }));
    return;
  }

  // Listen for API response
  const importPromise = page.waitForResponse(
    resp => resp.url().includes('/api/flow/import') && resp.request().method() === 'POST',
    { timeout: 30000 },
  ).catch(() => null);

  await importBtn.click();
  console.log('OK: Import button clicked');

  // Wait for modal to close and processing to start
  const importResponse = await importPromise;
  if (!importResponse) {
    console.log('WARN: No import API response detected within timeout');
  } else {
    const body = await importResponse.json();
    console.log(`Import response: rows=${body.rows}, columns=${body.columns?.length}, session_id=${body.session_id}`);
  }

  // Wait for processing
  await page.waitForTimeout(5000);

  // Step 5: Check if import summary updated
  const summaryText = await page.locator('.graph-mini-stat').textContent().catch(() => '');
  console.log(`Summary after import: ${summaryText}`);

  // Step 6: Check if filter panel appeared
  const filterCollapse = page.locator('.ant-collapse-header:has-text("筛选分析")');
  const filterVisible = await filterCollapse.isVisible({ timeout: 5000 }).catch(() => false);
  console.log(`Filter panel visible: ${filterVisible}`);

  // Step 7: Look for build button
  const buildBtn = page.locator('button:has-text("计算并生成图")');
  const buildVisible = await buildBtn.isVisible({ timeout: 5000 }).catch(() => false);
  console.log(`Build button visible: ${buildVisible}`);

  if (buildVisible) {
    // Step 8: Click build
    const buildPromise = page.waitForResponse(
      resp => resp.url().includes('/api/flow/build') && resp.request().method() === 'POST',
      { timeout: 60000 },
    ).catch(() => null);

    await buildBtn.click();
    console.log('OK: Build button clicked');

    const buildResponse = await buildPromise;
    if (buildResponse) {
      const body = await buildResponse.json();
      const nodeCount = body.nodes?.length || 0;
      const edgeCount = body.edges?.length || 0;
      const rowCount = body.rows || 0;
      console.log(`Build response: nodes=${nodeCount}, edges=${edgeCount}, rows=${rowCount}`);

      // Wait for graph to render
      await page.waitForTimeout(3000);
      const renderedNodes = await page.locator('.react-flow__node').count();
      console.log(`Rendered nodes: ${renderedNodes}`);
    } else {
      console.log('WARN: No build response');
    }
  }

  await page.screenshot({ path: path.join(REPORTS_DIR, 'screenshots', 'import_flow_result.png'), fullPage: true });

  // Record results
  const result = {
    status: 'DONE',
    apiCalls: apiCalls.filter(c => c.includes('/api/flow/')),
    logs,
    summaryAfterImport: summaryText,
    filterPanelVisible: filterVisible,
    buildButtonVisible: buildVisible,
  };
  console.log('\n=== RESULT ===');
  console.log(JSON.stringify(result, null, 2));
  fs.writeFileSync(path.join(REPORTS_DIR, 'import_flow_result.json'), JSON.stringify(result, null, 2));
});
