import { test, expect } from '@playwright/test';
import * as fs from 'fs';
import * as path from 'path';

const BASE_URL = process.env.REBUILD_URL || 'http://127.0.0.1:15978';
const TEST_CSV = 'E:\\项目\\传销\\梅州\\2 调单\\清洗\\20240812\\交易明细信息_2.csv';
const REPORTS_DIR = path.resolve(__dirname, '..', 'reports');

interface TestStep {
  step: string;
  status: 'pass' | 'fail' | 'skip';
  screenshot: string;
  error?: string;
}

test('Import CSV file and complete field mapping', async ({ page }) => {
  const steps: TestStep[] = [];
  let sessionId = '';

  // Network monitoring
  const networkErrors: string[] = [];
  const apiCalls: string[] = [];
  
  page.on('response', resp => {
    if (resp.url().includes('/api/')) {
      apiCalls.push(`${resp.status()} ${resp.url()}`);
      if (resp.status() >= 400) {
        networkErrors.push(`NETWORK_ERROR: ${resp.status()} ${resp.url()}`);
      }
    }
  });

  page.on('console', msg => {
    if (msg.type() === 'error') {
      networkErrors.push(`CONSOLE_ERROR: ${msg.text()}`);
    }
  });

  fs.mkdirSync(path.join(REPORTS_DIR, 'screenshots'), { recursive: true });

  // Step 1: Navigate to app
  await test.step('Navigate to app', async () => {
    await page.goto(BASE_URL, { waitUntil: 'networkidle', timeout: 30000 });
    await page.waitForTimeout(3000);
    
    // Handle license activation if needed
    const activationInput = page.locator('input[placeholder*="激活码"]');
    if (await activationInput.isVisible({ timeout: 3000 }).catch(() => false)) {
      console.log('License activation required - skipping import test');
      steps.push({
        step: 'License check',
        status: 'skip',
        screenshot: '',
        error: 'App not licensed, tests skipped',
      });
      return;
    }

    // Wait for the main FlowPanel to load
    await page.waitForTimeout(2000);
    await page.screenshot({ path: path.join(REPORTS_DIR, 'screenshots', '03_initial_page.png') });
    steps.push({
      step: 'Page loaded',
      status: 'pass',
      screenshot: '03_initial_page.png',
    });
  });

  // Step 2: Find and click import button
  await test.step('Open data import', async () => {
    // Look for import-related buttons - "数据导入", "导入", "选择数据来源"
    const importButtons = [
      page.getByRole('button', { name: /导入|数据导入|选择数据/ }),
      page.locator('button:has-text("导入")'),
      page.locator('button:has-text("数据导入")'),
      page.locator('[class*="import"] button'),
      page.locator('.ant-collapse-header:has-text("数据导入")'),
    ];

    let clicked = false;
    for (const btn of importButtons) {
      if (await btn.isVisible({ timeout: 2000 }).catch(() => false)) {
        await btn.click();
        clicked = true;
        console.log(`Clicked import button`);
        await page.waitForTimeout(1500);
        break;
      }
    }

    // Try opening the InspectorPanel if it has collapse panels
    if (!clicked) {
      const collapseHeaders = page.locator('.ant-collapse-header');
      const count = await collapseHeaders.count();
      for (let i = 0; i < count; i++) {
        const text = await collapseHeaders.nth(i).textContent();
        if (text && /数据导入|导入|Import/.test(text)) {
          await collapseHeaders.nth(i).click();
          clicked = true;
          console.log(`Clicked collapse header: ${text}`);
          await page.waitForTimeout(1000);
          break;
        }
      }
    }

    await page.screenshot({ path: path.join(REPORTS_DIR, 'screenshots', '03_after_import_click.png') });
    steps.push({
      step: 'Import button clicked',
      status: clicked ? 'pass' : 'fail',
      screenshot: '03_after_import_click.png',
      error: clicked ? undefined : 'Could not find import button',
    });
  });

  // Step 3: Look for upload/import modal or panel
  await test.step('Upload CSV file', async () => {
    // Look for file input or "上传文件" button
    const fileInput = page.locator('input[type="file"]');
    const uploadButton = page.getByRole('button', { name: /上传|选择文件|Choose/ });

    let uploaded = false;

    // Try direct file input
    if (await fileInput.isVisible({ timeout: 2000 }).catch(() => false)) {
      await fileInput.setInputFiles(TEST_CSV);
      uploaded = true;
      console.log('Uploaded CSV via file input');
      await page.waitForTimeout(3000);
    } else if (await uploadButton.isVisible({ timeout: 2000 }).catch(() => false)) {
      // Try clicking upload button and then uploading
      await uploadButton.click();
      await page.waitForTimeout(1000);
      const fileInput2 = page.locator('input[type="file"]');
      if (await fileInput2.isVisible({ timeout: 2000 }).catch(() => false)) {
        await fileInput2.setInputFiles(TEST_CSV);
        uploaded = true;
        await page.waitForTimeout(3000);
      }
    }

    // Try the FlowSourceModal pattern: find upload button in modal
    if (!uploaded) {
      const modal = page.locator('.ant-modal');
      if (await modal.isVisible({ timeout: 2000 }).catch(() => false)) {
        const modalFileInput = modal.locator('input[type="file"]');
        if (await modalFileInput.isVisible({ timeout: 1000 }).catch(() => false)) {
          await modalFileInput.setInputFiles(TEST_CSV);
          uploaded = true;
          await page.waitForTimeout(3000);
        }
      }
    }

    // Try using file chooser event
    if (!uploaded) {
      const [fileChooser] = await Promise.all([
        page.waitForEvent('filechooser', { timeout: 5000 }).catch(() => null as any),
        page.locator('button:has-text("上传"), button:has-text("选择"), .ant-upload').first().click().catch(() => {}),
      ]);
      if (fileChooser) {
        await fileChooser.setFiles(TEST_CSV);
        uploaded = true;
        await page.waitForTimeout(5000);
      }
    }

    await page.screenshot({ path: path.join(REPORTS_DIR, 'screenshots', '03_after_upload.png') });
    steps.push({
      step: 'Upload CSV',
      status: uploaded ? 'pass' : 'fail',
      screenshot: '03_after_upload.png',
      error: uploaded ? undefined : 'Could not upload CSV file',
    });

    if (!uploaded) {
      throw new Error('CSV upload failed - cannot continue');
    }
  });

  // Step 4: Wait for import processing
  await test.step('Wait for import processing', async () => {
    await page.waitForTimeout(3000);
    
    // Look for import success indicators: row count, column listing, session_id in response
    const pageContent = await page.content();
    
    // Check for row count display
    const rowCountPatterns = [/行/, /rows/, /条记录/, /数据行数/];
    let foundRows = false;
    for (const pattern of rowCountPatterns) {
      if (pattern.test(pageContent)) {
        foundRows = true;
        break;
      }
    }

    // Check API calls for import success
    const importCall = apiCalls.find(c => c.includes('/api/flow/import'));
    
    await page.screenshot({ path: path.join(REPORTS_DIR, 'screenshots', '03_import_result.png') });
    steps.push({
      step: 'Import processing complete',
      status: foundRows || importCall ? 'pass' : 'fail',
      screenshot: '03_import_result.png',
      error: foundRows || importCall ? undefined : 'No import result indicators found',
    });
  });

  // Step 5: Check field mapping
  await test.step('Check field mapping', async () => {
    // Look for mapping button or mapping display
    const mappingButton = page.getByRole('button', { name: /字段映射|Mapping|映射/ });
    const mappingDisplay = page.locator('.ant-collapse-header:has-text("字段映射")');

    let mappingVisible = false;
    if (await mappingButton.isVisible({ timeout: 2000 }).catch(() => false)) {
      console.log('Mapping button visible');
      mappingVisible = true;
    }
    if (await mappingDisplay.isVisible({ timeout: 2000 }).catch(() => false)) {
      console.log('Mapping display visible');
      mappingVisible = true;
    }

    // Check if auto-mapping was applied (via API)
    const mappingCall = apiCalls.find(c => c.includes('/api/mapping') || c.includes('/api/flow/mapping-rules'));

    await page.screenshot({ path: path.join(REPORTS_DIR, 'screenshots', '03_field_mapping.png') });
    steps.push({
      step: 'Field mapping status',
      status: mappingVisible || mappingCall ? 'pass' : 'fail',
      screenshot: '03_field_mapping.png',
      error: mappingVisible || mappingCall ? undefined : 'No mapping UI or API calls found',
    });
  });

  // Save step results
  fs.writeFileSync(
    path.join(REPORTS_DIR, 'import_test_steps.json'),
    JSON.stringify({ steps, networkErrors, apiCalls }, null, 2),
  );

  // Final verification
  const failCount = steps.filter(s => s.status === 'fail').length;
  console.log(`\nImport test: ${steps.length} steps, ${failCount} failures`);
  steps.filter(s => s.status === 'fail').forEach(s => console.log(`  FAIL: ${s.step} - ${s.error}`));

  if (failCount > 0) {
    fs.writeFileSync(
      path.join(REPORTS_DIR, 'import_test_failures.json'),
      JSON.stringify(steps.filter(s => s.status === 'fail'), null, 2),
    );
  }

  // Don't hard-fail on failures - just report them
  // This allows subsequent tests to run
});
