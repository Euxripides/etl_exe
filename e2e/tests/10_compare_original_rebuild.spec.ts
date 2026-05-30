import { test } from '@playwright/test';
import * as fs from 'fs';
import * as path from 'path';

const TESTDATA = JSON.parse(
  fs.readFileSync(path.resolve(__dirname, '..', 'fixtures', 'testdata-path.json'), 'utf-8'),
);

test('Compare original and rebuilt projects', async ({ browser }) => {
  const results: any = {
    original: {},
    rebuild: {},
    comparison: {},
  };

  const reportsDir = path.resolve(__dirname, '..', 'reports');
  fs.mkdirSync(path.join(reportsDir, 'screenshots'), { recursive: true });

  // Test original project
  const originalCtx = await browser.newContext();
  const originalPage = await originalCtx.newPage();

  try {
    await originalPage.goto(TESTDATA.originalBaseUrl, { waitUntil: 'networkidle', timeout: 20000 });
    await originalPage.waitForTimeout(3000);

    // Check page structure
    const hasLeftMenu = await originalPage.locator('.ant-layout-sider, [class*="sider"]').isVisible().catch(() => false);
    const hasReactFlow = await originalPage.locator('.react-flow').isVisible().catch(() => false);
    const menuItems = await originalPage.locator('.ant-menu-item').allTextContents().catch(() => []);

    results.original.hasLeftMenu = hasLeftMenu;
    results.original.hasReactFlow = hasReactFlow;
    results.original.menuItems = menuItems;
    results.original.url = originalPage.url();

    // Navigate to flow page if on clean page
    if (menuItems.some(item => item.includes('资金流向图'))) {
      const flowMenuItem = originalPage.locator('.ant-menu-item:has-text("资金流向图")');
      if (await flowMenuItem.isVisible({ timeout: 2000 }).catch(() => false)) {
        await flowMenuItem.click();
        await originalPage.waitForTimeout(2000);
        results.original.navigatedToFlow = true;
      }
    }

    // Collect controls on flow page
    const originalControls = await originalPage.evaluate(() => {
      const buttons: string[] = [];
      document.querySelectorAll('button').forEach(b => {
        const text = (b as HTMLElement).innerText?.trim();
        if (text && b.getBoundingClientRect().width > 0) {
          buttons.push(text);
        }
      });
      return buttons;
    });
    results.original.buttons = originalControls;
    results.original.buttonCount = originalControls.length;

    await originalPage.screenshot({ 
      path: path.join(reportsDir, 'screenshots', '10_original.png'), 
      fullPage: true,
    });
  } catch (e: any) {
    results.original.error = e.message;
  }
  await originalCtx.close();

  // Test rebuilt project
  const rebuildCtx = await browser.newContext();
  const rebuildPage = await rebuildCtx.newPage();

  try {
    await rebuildPage.goto(TESTDATA.rebuildBaseUrl, { waitUntil: 'networkidle', timeout: 20000 });
    await rebuildPage.waitForTimeout(3000);

    // Check if licensed
    const isLicensed = !(await rebuildPage.locator('input[placeholder*="激活码"]').isVisible({ timeout: 3000 }).catch(() => false));
    results.rebuild.licensed = isLicensed;

    const hasReactFlow = await rebuildPage.locator('.react-flow').isVisible().catch(() => false);
    results.rebuild.hasReactFlow = hasReactFlow;

    const rebuildControls = await rebuildPage.evaluate(() => {
      const buttons: string[] = [];
      document.querySelectorAll('button').forEach(b => {
        const text = (b as HTMLElement).innerText?.trim();
        if (text && b.getBoundingClientRect().width > 0) {
          buttons.push(text);
        }
      });
      return buttons;
    });
    results.rebuild.buttons = rebuildControls;
    results.rebuild.buttonCount = rebuildControls.length;

    await rebuildPage.screenshot({ 
      path: path.join(reportsDir, 'screenshots', '10_rebuild.png'), 
      fullPage: true,
    });
  } catch (e: any) {
    results.rebuild.error = e.message;
  }
  await rebuildCtx.close();

  // Comparison
  results.comparison = {
    pageStructure: {
      originalHasLeftMenu: results.original.hasLeftMenu,
      rebuildHasLeftMenu: results.rebuild.hasReactFlow ? false : undefined, // rebuilt doesn't have menu
      match: results.original.hasLeftMenu !== results.rebuild.hasReactFlow, // expected different
    },
    buttonComparison: {
      originalButtonCount: results.original.buttonCount || 0,
      rebuildButtonCount: results.rebuild.buttonCount || 0,
      rebuiltButtons: results.rebuild.buttons || [],
      originalButtons: results.original.buttons || [],
    },
    hasReactFlow: {
      original: results.original.hasReactFlow,
      rebuild: results.rebuild.hasReactFlow,
      match: results.original.hasReactFlow === results.rebuild.hasReactFlow,
    },
  };

  fs.writeFileSync(
    path.join(reportsDir, 'compare-matrix.json'),
    JSON.stringify(results, null, 2),
  );

  console.log('\n=== COMPARISON RESULTS ===');
  console.log(JSON.stringify(results.comparison, null, 2));
});
