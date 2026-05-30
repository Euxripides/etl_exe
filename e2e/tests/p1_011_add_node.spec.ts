import { test } from '@playwright/test';
import * as fs from 'fs';
import * as path from 'path';

test('P1-011: Add node modal', async ({ page }) => {
  const REPORT = path.resolve(__dirname, '..', 'reports');
  const result: any = {};

  await page.goto('http://127.0.0.1:15978', { waitUntil: 'domcontentloaded', timeout: 20000 });
  await page.waitForTimeout(2000);

  // Skip if not licensed
  if (await page.locator('input[placeholder*="激活码"]').isVisible({ timeout: 3000 }).catch(() => false)) {
    result.skipped = 'not licensed';
    fs.writeFileSync(path.join(REPORT, 'p1_011_add_node.json'), JSON.stringify(result));
    return;
  }

  // Find add node button (graph-add-node-btn class)
  const addBtn = page.locator('button.graph-add-node-btn').first();
  if (await addBtn.isVisible({ timeout: 5000 }).catch(() => false)) {
    await addBtn.click();
    await page.waitForTimeout(1500);

    const modal = page.locator('.ant-modal:visible');
    result.modalOpened = await modal.isVisible({ timeout: 3000 }).catch(() => false);

    if (result.modalOpened) {
      // Check form fields exist
      const inputs = modal.locator('input');
      result.inputCount = await inputs.count();

      await page.screenshot({ path: path.join(REPORT, 'screenshots', 'p1_011_add_node.png') });

      // Close modal
      await page.locator('.ant-modal-close, .ant-btn:has-text("取消")').first().click({ timeout: 2000 }).catch(() => {});
      await page.waitForTimeout(500);

      result.closedOk = !(await page.locator('.ant-modal:visible').isVisible({ timeout: 1000 }).catch(() => false));
    }
  } else {
    result.buttonFound = false;
  }

  console.log(`P1-011: ${JSON.stringify(result)}`);
  fs.writeFileSync(path.join(REPORT, 'p1_011_add_node.json'), JSON.stringify(result));
});
