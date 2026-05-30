import { test } from '@playwright/test';
import * as fs from 'fs';
import * as path from 'path';

const BASE_URL = process.env.REBUILD_URL || 'http://127.0.0.1:15978';
const REPORTS_DIR = path.resolve(__dirname, '..', 'reports');

test('Test graph filters on rebuilt project', async ({ page }) => {
  const filterResults: any[] = [];

  fs.mkdirSync(path.join(REPORTS_DIR, 'screenshots'), { recursive: true });

  await page.goto(BASE_URL, { waitUntil: 'networkidle', timeout: 30000 });
  await page.waitForTimeout(3000);

  // Check license
  const activationInput = page.locator('input[placeholder*="激活码"]');
  if (await activationInput.isVisible({ timeout: 3000 }).catch(() => false)) {
    console.log('App not licensed - skipping filter tests');
    return;
  }

  // Open filter panel if it exists
  const filterCollapse = page.locator('.ant-collapse-header:has-text("筛选"), .ant-collapse-header:has-text("过滤"), .ant-collapse-header:has-text("Filter")');
  if (await filterCollapse.isVisible({ timeout: 2000 }).catch(() => false)) {
    await filterCollapse.first().click();
    await page.waitForTimeout(1000);
  }

  await page.screenshot({ path: path.join(REPORTS_DIR, 'screenshots', '06_filter_panel.png'), fullPage: true });

  // Test filter inputs
  const filters = [
    { name: '交易方账户筛选', selector: 'input[placeholder*="交易方"], input[placeholder*="付款方"]' },
    { name: '交易方户名筛选', selector: 'input[placeholder*="户名"]' },
    { name: '交易对手账户筛选', selector: 'input[placeholder*="对手"], input[placeholder*="收款方"]' },
    { name: '交易对手户名筛选', selector: 'input[placeholder*="对手户名"]' },
    { name: '流水号筛选', selector: 'input[placeholder*="流水号"]' },
    { name: '摘要说明筛选', selector: 'input[placeholder*="摘要"]' },
    { name: '备注筛选', selector: 'input[placeholder*="备注"]' },
    { name: '金额筛选', selector: 'input[placeholder*="金额"]' },
    { name: '时间筛选', selector: 'input[placeholder*="时间"], input[placeholder*="日期"]' },
    { name: '主体筛选', selector: 'input[placeholder*="主体"]' },
  ];

  for (const filter of filters) {
    console.log(`\nTesting filter: ${filter.name}`);
    try {
      const input = page.locator(filter.selector).first();
      if (await input.isVisible({ timeout: 1000 }).catch(() => false)) {
        // Type something in the filter
        await input.fill('测试');
        await page.waitForTimeout(500);
        
        // Try to click filter/search button
        const filterBtn = page.getByRole('button', { name: /筛选|过滤|搜索|Search/ }).first();
        if (await filterBtn.isVisible({ timeout: 1000 }).catch(() => false)) {
          await filterBtn.click();
          await page.waitForTimeout(1000);
        }

        filterResults.push({
          filter: filter.name,
          status: 'found',
          interacted: true,
        });
        console.log(`  OK - interacted`);
      } else {
        filterResults.push({
          filter: filter.name,
          status: 'not_found',
          interacted: false,
        });
        console.log(`  NOT FOUND`);
      }
    } catch (e: any) {
      filterResults.push({
        filter: filter.name,
        status: 'error',
        error: e.message,
        interacted: false,
      });
      console.log(`  ERROR: ${e.message}`);
    }
  }

  // Try reset button
  try {
    const resetBtn = page.getByRole('button', { name: /重置|Reset|清空/ }).first();
    if (await resetBtn.isVisible({ timeout: 1000 }).catch(() => false)) {
      await resetBtn.click();
      console.log('Reset button clicked');
      filterResults.push({ filter: '重置按钮', status: 'found_and_clicked' });
    }
  } catch {}

  // Save results
  fs.writeFileSync(
    path.join(REPORTS_DIR, 'filter_test_results.json'),
    JSON.stringify(filterResults, null, 2),
  );

  console.log(`\nFilter test complete: ${filterResults.length} filters tested`);
});
