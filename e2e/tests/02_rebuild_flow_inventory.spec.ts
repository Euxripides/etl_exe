import { test } from '@playwright/test';
import * as fs from 'fs';
import * as path from 'path';

const BASE_URL = process.env.REBUILD_URL || 'http://127.0.0.1:15978';
const REPORTS_DIR = path.resolve(__dirname, '..', 'reports');

test('Inventory rebuilt project features via browser', async ({ page }) => {
  const features: any = {
    pages: [],
    controls: [],
    apiCalls: [],
    errors: [],
  };

  fs.mkdirSync(path.join(REPORTS_DIR, 'screenshots'), { recursive: true });

  // Monitor API calls
  page.on('response', resp => {
    if (resp.url().includes('/api/')) {
      features.apiCalls.push({
        url: resp.url(),
        method: resp.request().method(),
        status: resp.status(),
      });
    }
  });

  // Monitor errors
  page.on('console', msg => {
    if (msg.type() === 'error') {
      features.errors.push({ type: 'console', text: msg.text() });
    }
  });
  page.on('pageerror', err => {
    features.errors.push({ type: 'page', text: err.message });
  });

  // Navigate and wait
  await page.goto(BASE_URL, { waitUntil: 'networkidle', timeout: 30000 });
  await page.waitForTimeout(3000);

  // Check license state
  const isLicensed = !(await page.locator('input[placeholder*="激活码"]').isVisible({ timeout: 3000 }).catch(() => false));
  features.licensed = isLicensed;

  if (!isLicensed) {
    features.pages.push({ name: 'activation', status: 'visible' });
    await page.screenshot({ path: path.join(REPORTS_DIR, 'screenshots', '02_activation.png'), fullPage: true });
  } else {
    features.pages.push({ name: 'flow', status: 'visible' });
    await page.screenshot({ path: path.join(REPORTS_DIR, 'screenshots', '02_flow_page.png'), fullPage: true });

    // Detect visible components
    // ReactFlow
    const hasReactFlow = await page.locator('.react-flow').isVisible({ timeout: 3000 }).catch(() => false);
    features.components = {};
    features.components.reactFlow = hasReactFlow;

    // Inspector panel
    const hasInspector = await page.locator('.inspector-collapse').isVisible().catch(() => false);
    features.components.inspectorPanel = hasInspector;

    // Style toolbar
    const hasToolbar = await page.locator('.flow-settings-bar').isVisible().catch(() => false);
    features.components.styleToolbar = hasToolbar;

    // Collapse panels
    const collapseHeaders = await page.locator('.ant-collapse-header').allTextContents();
    features.collapsePanels = collapseHeaders;

    // Count nodes/edges
    const nodeCount = await page.locator('.react-flow__node').count();
    const edgeCount = await page.locator('.react-flow__edge').count();
    features.nodeCount = nodeCount;
    features.edgeCount = edgeCount;

    // Try clicking "选择来源数据" button directly
    const sourceBtn = page.locator('button:has-text("选择来源数据")').first();
    if (await sourceBtn.isVisible({ timeout: 2000 }).catch(() => false)) {
      console.log('"选择来源数据" button found');
      
      // Click it
      await sourceBtn.click();
      await page.waitForTimeout(1500);
      
      // Check if modal appeared
      const modalVisible = await page.locator('.ant-modal:visible').isVisible().catch(() => false);
      console.log(`Modal appeared after click: ${modalVisible}`);
      features.sourceModalOpened = modalVisible;
      
      if (modalVisible) {
        await page.screenshot({ path: path.join(REPORTS_DIR, 'screenshots', '02_source_modal.png') });
        
        // Close the modal
        await page.locator('.ant-modal-close').first().click();
        await page.waitForTimeout(500);
      } else {
        await page.screenshot({ path: path.join(REPORTS_DIR, 'screenshots', '02_no_modal.png') });
      }
    }

    // Try clicking "字段映射 / 模板说明" button
    const mappingBtn = page.locator('button:has-text("字段映射")').first();
    if (await mappingBtn.isVisible({ timeout: 2000 }).catch(() => false)) {
      console.log('"字段映射 / 模板说明" button found');
      
      await mappingBtn.click();
      await page.waitForTimeout(1500);
      
      const mappingModalVisible = await page.locator('.ant-modal:visible').isVisible().catch(() => false);
      console.log(`Mapping modal appeared: ${mappingModalVisible}`);
      features.mappingModalOpened = mappingModalVisible;
      
      if (mappingModalVisible) {
        await page.screenshot({ path: path.join(REPORTS_DIR, 'screenshots', '02_mapping_modal.png') });
        await page.locator('.ant-modal-close').first().click();
        await page.waitForTimeout(500);
      }
    }
  }

  fs.writeFileSync(
    path.join(REPORTS_DIR, 'rebuild-inventory.json'),
    JSON.stringify(features, null, 2),
  );

  console.log('\n=== REBUILT PROJECT INVENTORY ===');
  console.log(JSON.stringify(features, null, 2));
});
