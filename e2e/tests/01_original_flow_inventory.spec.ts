import { test } from '@playwright/test';
import * as fs from 'fs';
import * as path from 'path';

const TESTDATA = JSON.parse(
  fs.readFileSync(path.resolve(__dirname, '..', 'fixtures', 'testdata-path.json'), 'utf-8'),
);

test('Collect controls from original project', async ({ page }) => {
  const reportsDir = path.resolve(__dirname, '..', 'reports');
  fs.mkdirSync(reportsDir, { recursive: true });
  fs.mkdirSync(path.join(reportsDir, 'screenshots'), { recursive: true });

  await page.goto(TESTDATA.originalBaseUrl, { waitUntil: 'networkidle', timeout: 30000 });
  await page.waitForTimeout(3000);

  await page.screenshot({ path: path.join(reportsDir, 'screenshots', 'original_initial.png'), fullPage: true });

  const controls = await page.evaluate(() => {
    const results: any[] = [];
    const processed = new Set<Element>();

    const selectors = [
      'button', 'input', 'textarea', 'select',
      '[role="button"]', '[role="menuitem"]', '[role="tab"]',
      '.ant-btn', '.ant-select', '.ant-switch',
      '.ant-checkbox-wrapper', '.ant-radio-wrapper',
      '.react-flow__controls-button',
    ];

    for (const sel of selectors) {
      document.querySelectorAll(sel).forEach(el => {
        if (processed.has(el)) return;
        processed.add(el);
        const rect = el.getBoundingClientRect();
        const visible = rect.width > 0 && rect.height > 0 && rect.top < window.innerHeight;
        const text = (el as HTMLElement).innerText?.trim().substring(0, 100) || '';
        results.push({
          type: sel,
          text,
          tag: el.tagName.toLowerCase(),
          visible,
          disabled: (el as HTMLButtonElement).disabled || false,
          className: (el as HTMLElement).className?.substring(0, 200),
        });
      });
    }
    return results;
  });

  const visible = controls.filter((c: any) => c.visible);
  const buttons = visible.filter((c: any) => c.tag === 'button' && c.text);

  console.log(`Original project: ${controls.length} total controls, ${visible.length} visible`);
  console.log(`Visible buttons: ${buttons.length}`);
  buttons.forEach((b: any) => console.log(`  - "${b.text}"`));

  fs.writeFileSync(
    path.join(reportsDir, 'original-controls.json'),
    JSON.stringify({ url: TESTDATA.originalBaseUrl, totalControls: controls.length, visibleControls: visible.length, buttons: buttons.map((b: any) => b.text), controls: visible }, null, 2),
  );
});
