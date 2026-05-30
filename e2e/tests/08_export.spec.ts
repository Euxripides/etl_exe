import { test } from '@playwright/test';
import * as fs from 'fs';
import * as path from 'path';

const BASE_URL = process.env.REBUILD_URL || 'http://127.0.0.1:15978';
const REPORTS_DIR = path.resolve(__dirname, '..', 'reports');

test('Test export functionality', async ({ page }) => {
  const results: any[] = [];
  
  fs.mkdirSync(path.join(REPORTS_DIR, 'screenshots'), { recursive: true });

  await page.goto(BASE_URL, { waitUntil: 'networkidle', timeout: 30000 });
  await page.waitForTimeout(3000);

  // Check license
  const activationInput = page.locator('input[placeholder*="激活码"]');
  if (await activationInput.isVisible({ timeout: 3000 }).catch(() => false)) {
    console.log('App not licensed - skipping export tests');
    return;
  }

  await page.screenshot({ path: path.join(REPORTS_DIR, 'screenshots', '08_export_initial.png'), fullPage: true });

  // Look for export buttons
  const exportButtons = [
    { name: '导出图谱', selector: 'button:has-text("导出图谱"), button:has-text("导出图")' },
    { name: '导出明细', selector: 'button:has-text("导出明细"), button:has-text("导出CSV"), button:has-text("导出数据")' },
    { name: '导出筛选结果', selector: 'button:has-text("导出筛选"), button:has-text("导出结果")' },
    { name: '导出全部', selector: 'button:has-text("导出"), button:has-text("Export")' },
  ];

  for (const expBtn of exportButtons) {
    console.log(`\nLooking for export: ${expBtn.name}`);
    try {
      const btn = page.locator(expBtn.selector).first();
      if (await btn.isVisible({ timeout: 2000 }).catch(() => false)) {
        const text = await btn.textContent();
        console.log(`  Found: "${text?.trim()}"`);
        
        // Set up download listener
        const downloadPromise = page.waitForEvent('download', { timeout: 5000 }).catch(() => null);
        
        await btn.click();
        await page.waitForTimeout(2000);

        const download = await downloadPromise;
        if (download) {
          console.log(`  Download triggered: ${download.suggestedFilename()}`);
          results.push({
            export: expBtn.name,
            status: 'download_triggered',
            filename: download.suggestedFilename(),
          });
        } else {
          // Check for success message
          const successMsg = page.locator('.ant-message-success');
          if (await successMsg.isVisible({ timeout: 2000 }).catch(() => false)) {
            console.log('  Success message appeared');
            results.push({ export: expBtn.name, status: 'success_message' });
          } else {
            console.log('  No download or message detected');
            results.push({ export: expBtn.name, status: 'no_effect' });
          }
        }

        await page.waitForTimeout(1000);
      } else {
        console.log('  Not found');
        results.push({ export: expBtn.name, status: 'button_not_found' });
      }
    } catch (e: any) {
      console.log(`  Error: ${e.message}`);
      results.push({ export: expBtn.name, status: 'error', error: e.message });
    }
  }

  // Also look for export in toolbar/style toolbar
  const toolbarExports = page.locator('[class*="toolbar"] button:has-text("导出"), [class*="style"] button:has-text("导出")');
  if (await toolbarExports.first().isVisible({ timeout: 1000 }).catch(() => false)) {
    const count = await toolbarExports.count();
    console.log(`\nFound ${count} export buttons in toolbar`);
  }

  await page.screenshot({ path: path.join(REPORTS_DIR, 'screenshots', '08_post_export.png') });

  fs.writeFileSync(
    path.join(REPORTS_DIR, 'export_test_results.json'),
    JSON.stringify(results, null, 2),
  );

  console.log(`\nExport test complete: ${results.length} exports tested`);
});
