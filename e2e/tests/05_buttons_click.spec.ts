import { test, expect } from '@playwright/test';
import * as fs from 'fs';
import * as path from 'path';

const BASE_URL = process.env.REBUILD_URL || 'http://127.0.0.1:15978';
const REPORTS_DIR = path.resolve(__dirname, '..', 'reports');

interface ButtonResult {
  text: string;
  selector: string;
  beforeUrl: string;
  afterUrl: string;
  domChanged: boolean;
  modalAppeared: boolean;
  newNetworkRequests: number;
  consoleErrors: string[];
  status: 'CLICK_NO_EFFECT' | 'CLICK_SUCCESS' | 'CLICK_CONSOLE_ERROR' | 'CLICK_NETWORK_ERROR' | 'CLICK_SKIPPED';
  screenshot: string;
}

test('Click all buttons and detect no-effect', async ({ page }) => {
  const results: ButtonResult[] = [];
  const allConsoleErrors: string[] = [];
  const allNetworkErrors: string[] = [];

  fs.mkdirSync(path.join(REPORTS_DIR, 'screenshots'), { recursive: true });

  // Network request counter
  let networkRequestCount = 0;
  page.on('request', () => { networkRequestCount++; });
  page.on('response', resp => {
    if (resp.status() >= 400) {
      allNetworkErrors.push(`NETWORK_ERROR: ${resp.status()} ${resp.url()}`);
    }
  });
  page.on('console', msg => {
    if (msg.type() === 'error') {
      allConsoleErrors.push(msg.text());
    }
  });

  // Navigate and wait for app
  await page.goto(BASE_URL, { waitUntil: 'networkidle', timeout: 30000 });
  await page.waitForTimeout(3000);

  // Check for license screen
  const activationInput = page.locator('input[placeholder*="激活码"]');
  if (await activationInput.isVisible({ timeout: 3000 }).catch(() => false)) {
    console.log('App is not licensed - only testing activation page buttons');
  }

  await page.screenshot({ path: path.join(REPORTS_DIR, 'screenshots', '05_initial.png'), fullPage: true });

  // Collect all visible buttons
  const buttons = await page.evaluate(() => {
    const btns: { text: string; selector: string }[] = [];
    const allButtons = document.querySelectorAll('button, [role="button"], .ant-btn');
    allButtons.forEach((btn, i) => {
      const rect = btn.getBoundingClientRect();
      if (rect.width > 0 && rect.height > 0 && rect.top < window.innerHeight) {
        const text = (btn as HTMLElement).innerText?.trim().substring(0, 80);
        if (text) {
          btns.push({
            text,
            selector: `button:nth-of-type(${i + 1}), [role="button"]:nth-of-type(${i + 1})`,
          });
        }
      }
    });
    return btns;
  });

  console.log(`Found ${buttons.length} visible buttons to test`);

  // Test each button
  for (let i = 0; i < Math.min(buttons.length, 50); i++) {
    const btn = buttons[i];
    console.log(`\n--- Button ${i + 1}/${buttons.length}: "${btn.text}" ---`);

    const stepErrors: string[] = [];
    const beforeUrl = page.url();
    const beforeRequests = networkRequestCount;

    // Get before DOM state
    const beforeHash = await page.evaluate(() => document.body.innerHTML.length);
    
    // Take before screenshot
    const beforePath = path.join(REPORTS_DIR, 'screenshots', `05_btn_${i}_before.png`);
    await page.screenshot({ path: beforePath });

    // Try to click the button
    let clickSucceeded = false;
    try {
      // Find the button by text
      const buttonLocator = page.getByRole('button', { name: new RegExp(btn.text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&').substring(0, 30)) });
      if (await buttonLocator.isVisible({ timeout: 2000 }).catch(() => false)) {
        await buttonLocator.click({ timeout: 3000 });
        clickSucceeded = true;
        console.log('  Clicked by role button');
      } else {
        // Try by text content
        const textButton = page.locator(`button:has-text("${btn.text.substring(0, 20)}")`).first();
        if (await textButton.isVisible({ timeout: 1000 }).catch(() => false)) {
          await textButton.click({ timeout: 3000 });
          clickSucceeded = true;
          console.log('  Clicked by text content');
        }
      }
    } catch (e: any) {
      stepErrors.push(`CLICK_FAILED: ${e.message}`);
      console.log(`  Click failed: ${e.message}`);
    }

    // Wait for potential effects
    await page.waitForTimeout(1000);

    // Check results
    const afterUrl = page.url();
    const afterRequests = networkRequestCount;
    const afterHash = await page.evaluate(() => document.body.innerHTML.length);
    const domChanged = Math.abs(afterHash - beforeHash) > 100;

    // Check for modal appearance
    const modalAppeared = await page.locator('.ant-modal:visible, .ant-drawer:visible').isVisible().catch(() => false);
    
    // Check for console errors during this button
    const consoleErrorCount = allConsoleErrors.length;
    
    // Take after screenshot
    const afterPath = path.join(REPORTS_DIR, 'screenshots', `05_btn_${i}_after.png`);
    await page.screenshot({ path: afterPath });

    // Determine status
    let status: ButtonResult['status'] = 'CLICK_NO_EFFECT';
    if (!clickSucceeded) {
      status = 'CLICK_SKIPPED';
    } else if (afterUrl !== beforeUrl) {
      status = 'CLICK_SUCCESS';
      console.log('  URL changed');
    } else if (modalAppeared) {
      status = 'CLICK_SUCCESS';
      console.log('  Modal appeared');
      // Close the modal
      try {
        await page.locator('.ant-modal-close, .ant-drawer-close').first().click({ timeout: 1000 });
        await page.waitForTimeout(500);
      } catch {}
    } else if (afterRequests > beforeRequests) {
      status = 'CLICK_SUCCESS';
      console.log(`  Network requests: ${afterRequests - beforeRequests} new`);
    } else if (domChanged) {
      status = 'CLICK_SUCCESS';
      console.log('  DOM changed');
    }

    results.push({
      text: btn.text,
      selector: btn.selector,
      beforeUrl,
      afterUrl,
      domChanged,
      modalAppeared,
      newNetworkRequests: afterRequests - beforeRequests,
      consoleErrors: stepErrors,
      status,
      screenshot: `05_btn_${i}_after.png`,
    });

    console.log(`  Result: ${status}`);
  }

  // Summary
  const noEffect = results.filter(r => r.status === 'CLICK_NO_EFFECT');
  const failures = results.filter(r => r.status === 'CLICK_CONSOLE_ERROR' || r.status === 'CLICK_NETWORK_ERROR');
  const success = results.filter(r => r.status === 'CLICK_SUCCESS');

  console.log(`\n=== BUTTON CLICK SUMMARY ===`);
  console.log(`Total tested: ${results.length}`);
  console.log(`CLICK_SUCCESS: ${success.length}`);
  console.log(`CLICK_NO_EFFECT: ${noEffect.length}`);
  console.log(`CLICK_ERROR: ${failures.length}`);
  
  if (noEffect.length > 0) {
    console.log(`\nNo-effect buttons:`);
    noEffect.forEach(r => console.log(`  - "${r.text}"`));
  }

  // Save results
  fs.writeFileSync(
    path.join(REPORTS_DIR, 'failed-actions.json'),
    JSON.stringify({
      timestamp: new Date().toISOString(),
      totalButtons: results.length,
      successCount: success.length,
      noEffectCount: noEffect.length,
      errorCount: failures.length,
      noEffectButtons: noEffect.map(r => ({ text: r.text, selector: r.selector })),
      failedButtons: failures.map(r => ({ text: r.text, error: r.consoleErrors })),
      allResults: results,
    }, null, 2),
  );

  fs.writeFileSync(
    path.join(REPORTS_DIR, 'network-errors.json'),
    JSON.stringify(allNetworkErrors, null, 2),
  );

  fs.writeFileSync(
    path.join(REPORTS_DIR, 'console-errors.json'),
    JSON.stringify(allConsoleErrors, null, 2),
  );
});
