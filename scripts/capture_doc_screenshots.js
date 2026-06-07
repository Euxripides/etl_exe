const path = require('path');
const fs = require('fs');
const { chromium } = require('playwright');

const root = path.resolve(__dirname, '..');
const outDir = path.join(root, 'docs', 'manual_screenshots');
fs.mkdirSync(outDir, { recursive: true });
for (const file of fs.readdirSync(outDir)) {
  if (file.endsWith('.png') || file.endsWith('.txt')) fs.rmSync(path.join(outDir, file), { force: true });
}

async function screenshot(page, name, fullPage = false) {
  await page.screenshot({ path: path.join(outDir, name), fullPage });
}

async function safeClick(locator) {
  await locator.click({ timeout: 8000 });
  await locator.page().waitForTimeout(500);
}

async function importDemo(page) {
  const demoPath = path.join(root, 'docs', 'manual_demo', 'demo_flow.csv');
  await safeClick(page.getByRole('button', { name: /选择来源数据/ }));
  await screenshot(page, '03-source-modal-empty.png');
  await page.locator('textarea').fill(demoPath);
  await screenshot(page, '04-source-modal-path.png');
  await page.locator('.source-card').nth(1).getByRole('button', { name: '导入数据' }).click();
  await page.waitForSelector('text=/6\\s*行已导入|已导入\\s*6\\s*条|6\\s*条数据库数据/', { timeout: 30000 });
  await page.waitForTimeout(800);
  await screenshot(page, '05-imported-summary.png');
}

async function buildGraph(page) {
  await safeClick(page.getByRole('button', { name: /字段映射/ }));
  await page.waitForSelector('.ant-modal:has-text("字段映射")', { timeout: 8000 });
  await screenshot(page, '06-mapping-modal.png');
  await safeClick(page.locator('.ant-modal-close').last());

  await screenshot(page, '07-filter-build-panel.png');
  await safeClick(page.getByRole('button', { name: /计算并生成图/ }));
  await page.waitForSelector('.react-flow__node', { timeout: 30000 });
  await page.waitForTimeout(1500);
  await screenshot(page, '08-generated-graph.png');
}

async function captureDetails(page) {
  const firstNode = page.locator('.react-flow__node').first();
  await firstNode.click();
  await page.waitForSelector('.ant-drawer:has-text("主体详情")', { timeout: 8000 });
  await screenshot(page, '09-subject-detail.png');
  await page.locator('.ant-drawer-close').first().click();
  await page.waitForTimeout(500);

  await page.locator('.inspector-edge-toggle').click();
  await page.waitForTimeout(500);
  const edgeLabel = page.locator('.directional-edge-label, .react-flow__edge-text').first();
  if (await edgeLabel.count()) {
    await edgeLabel.click({ force: true });
  } else {
    await page.evaluate(() => {
      const edge = document.querySelector('.react-flow__edge');
      edge?.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, clientX: 820, clientY: 448 }));
    });
  }
  await page.waitForSelector('.edge-floating-panel', { timeout: 8000 });
  await screenshot(page, '10-edge-style-panel.png');
  await safeClick(page.getByRole('button', { name: /详细数据/ }));
  await page.waitForSelector('.ant-modal:has-text("线条详细数据")', { timeout: 10000 });
  await screenshot(page, '11-edge-detail-modal.png');
  await page.keyboard.press('Escape');
  await page.waitForTimeout(500);
}

async function captureMenus(page) {
  await screenshot(page, '12-global-toolbar.png');
  const penetration = page.locator('.graph-switch-field:has-text("数据穿透") button');
  if (await penetration.count()) {
    await penetration.click();
    await page.waitForTimeout(1000);
    await screenshot(page, '13-data-penetration-on.png');
  }
  const exportButton = page.locator('.react-flow__controls button[title="导出图谱"], .react-flow__controls button').last();
  await exportButton.click({ force: true });
  await page.waitForTimeout(500);
  await screenshot(page, '14-export-menu.png');
}

(async () => {
  const browser = await chromium.launch({ headless: true });

  const activation = await browser.newPage({ viewport: { width: 1180, height: 820 }, deviceScaleFactor: 1 });
  await activation.route('**/api/license/status', async (route) => {
    await route.fulfill({
      contentType: 'application/json',
      body: JSON.stringify({
        licensed: false,
        reason: 'LICENSE_REQUIRED',
        machineCode: 'DEMO-MACHINE-CODE-8F15-BD90-4140',
        matchScore: 0,
        maxScore: 0,
      }),
    });
  });
  await activation.goto('http://127.0.0.1:15978', { waitUntil: 'networkidle' });
  await screenshot(activation, '01-activation.png');
  await activation.close();

  const page = await browser.newPage({ viewport: { width: 1440, height: 920 }, deviceScaleFactor: 1 });
  page.setDefaultTimeout(10000);
  await page.goto('http://127.0.0.1:15978', { waitUntil: 'networkidle' });
  await screenshot(page, '02-main-empty.png');
  await importDemo(page);
  await buildGraph(page);
  await captureDetails(page);
  await captureMenus(page);
  fs.writeFileSync(path.join(outDir, 'page-text.txt'), await page.locator('body').innerText(), 'utf8');
  await browser.close();
})();
