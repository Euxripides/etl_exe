import { test, expect } from '@playwright/test';
import * as fs from 'fs';
import * as path from 'path';

const BASE_URL = process.env.REBUILD_URL || 'http://127.0.0.1:15978';
const REPORTS_DIR = path.resolve(__dirname, '..', 'reports');

interface ControlInfo {
  type: string;
  text: string;
  selector: string;
  visible: boolean;
  disabled: boolean;
  className: string;
  id: string;
  tagName: string;
}

test('Collect all controls from rebuilt project flow page', async ({ page }) => {
  const controls: ControlInfo[] = [];
  const errors: string[] = [];

  // Collect console errors
  page.on('console', msg => {
    if (msg.type() === 'error') {
      errors.push(`CONSOLE_ERROR: ${msg.text()}`);
    }
  });

  page.on('pageerror', err => {
    errors.push(`PAGE_ERROR: ${err.message}`);
  });

  // Navigate and wait for the app to load
  await page.goto(BASE_URL, { waitUntil: 'networkidle', timeout: 30000 });
  await page.waitForTimeout(3000);

  // Check if license activation screen is shown
  const activationInput = page.locator('input[placeholder*="激活码"]');
  if (await activationInput.isVisible({ timeout: 5000 }).catch(() => false)) {
    console.log('License activation screen detected - app is not licensed');
    // Take screenshot of activation screen
    await page.screenshot({ path: path.join(REPORTS_DIR, 'screenshots', '00_license_activation.png') });
    controls.push({
      type: 'page',
      text: 'LICENSE_ACTIVATION_SCREEN',
      selector: 'activation-page',
      visible: true,
      disabled: false,
      className: '',
      id: '',
      tagName: 'div',
    });
  } else {
    console.log('License activated, proceeding to flow page');
  }

  // Wait for the main app to render
  await page.waitForTimeout(2000);

  // Extract all interactive elements
  const extractedControls = await page.evaluate(() => {
    const results: ControlInfo[] = [];
    const selectors = [
      'button',
      'input',
      'textarea',
      'select',
      '[role="button"]',
      '[role="menuitem"]',
      '[role="tab"]',
      '.ant-btn',
      '.ant-select',
      '.ant-switch',
      '.ant-checkbox-wrapper',
      '.ant-radio-wrapper',
      '[class*="clickable"]',
      'svg[class*="icon"]',
      '.react-flow__controls-button',
      '.react-flow__minimap',
    ];

    const processed = new Set<Element>();

    for (const sel of selectors) {
      const elements = document.querySelectorAll(sel);
      elements.forEach(el => {
        if (processed.has(el)) return;
        processed.add(el);

        const rect = el.getBoundingClientRect();
        const isVisible = rect.width > 0 && rect.height > 0 && 
                          rect.top < window.innerHeight && 
                          rect.left < window.innerWidth;

        const text = (el as HTMLElement).innerText?.trim().substring(0, 100) || 
                     (el as HTMLInputElement).placeholder || 
                     (el as HTMLInputElement).value || '';
        
        results.push({
          type: sel,
          text: text,
          selector: el.tagName.toLowerCase() + 
                    (el.id ? `#${el.id}` : '') + 
                    (el.className ? `.${(el.className as string).split(' ').slice(0, 3).join('.')}` : ''),
          visible: isVisible,
          disabled: (el as HTMLButtonElement).disabled || el.getAttribute('aria-disabled') === 'true',
          className: (el as HTMLElement).className?.substring(0, 200),
          id: el.id || '',
          tagName: el.tagName.toLowerCase(),
        });
      });
    }
    return results;
  });

  controls.push(...extractedControls);

  // Count by type
  const visibleControls = controls.filter(c => c.visible);
  console.log(`Total controls found: ${controls.length}`);
  console.log(`Visible controls: ${visibleControls.length}`);
  
  const types = visibleControls.reduce((acc: Record<string, number>, c) => {
    acc[c.tagName] = (acc[c.tagName] || 0) + 1;
    return acc;
  }, {});
  console.log('Controls by tag:', JSON.stringify(types, null, 2));

  // Save controls to report file
  const report = {
    url: BASE_URL,
    timestamp: new Date().toISOString(),
    totalControls: controls.length,
    visibleControls: visibleControls.length,
    controlsByType: types,
    controls: visibleControls,
    errors: errors,
  };

  fs.mkdirSync(REPORTS_DIR, { recursive: true });
  fs.mkdirSync(path.join(REPORTS_DIR, 'screenshots'), { recursive: true });
  fs.writeFileSync(
    path.join(REPORTS_DIR, 'rebuild-controls.json'),
    JSON.stringify(report, null, 2),
  );

  // Take full page screenshot
  await page.screenshot({ 
    path: path.join(REPORTS_DIR, 'screenshots', '00_controls_collected.png'),
    fullPage: true,
  });

  // List all buttons with their text
  const buttons = visibleControls.filter(c => c.tagName === 'button');
  console.log(`\nVisible buttons (${buttons.length}):`);
  buttons.forEach(b => console.log(`  - "${b.text}" [${b.disabled ? 'DISABLED' : 'enabled'}]`));

  // Verify we found something
  expect(controls.length).toBeGreaterThan(0);
});
