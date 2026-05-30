import { test } from '@playwright/test';
import * as fs from 'fs';
import * as path from 'path';

const BASE_URL = process.env.REBUILD_URL || 'http://127.0.0.1:15978';
const REPORTS_DIR = path.resolve(__dirname, '..', 'reports');

test('Monitor network and console errors during full flow', async ({ page }) => {
  const networkErrors: any[] = [];
  const consoleErrors: any[] = [];
  const forbiddenUrls: string[] = [];
  const cdnRequests: string[] = [];
  const pageErrors: string[] = [];

  fs.mkdirSync(path.join(REPORTS_DIR, 'screenshots'), { recursive: true });

  // Console monitoring
  page.on('console', msg => {
    if (msg.type() === 'error') {
      consoleErrors.push({
        type: 'console.error',
        text: msg.text(),
        timestamp: new Date().toISOString(),
      });
    }
  });

  // Page errors (uncaught exceptions)
  page.on('pageerror', err => {
    pageErrors.push({
      type: 'pageerror',
      text: err.message,
      stack: err.stack,
      timestamp: new Date().toISOString(),
    });
  });

  // Network monitoring
  page.on('requestfailed', request => {
    const url = request.url();
    networkErrors.push({
      type: 'requestfailed',
      url,
      failure: request.failure()?.errorText,
      timestamp: new Date().toISOString(),
    });
  });

  page.on('response', response => {
    const url = response.url();
    const status = response.status();

    // Track 404/500
    if (status === 404 || status === 500) {
      networkErrors.push({
        type: `HTTP_${status}`,
        url,
        status,
        timestamp: new Date().toISOString(),
      });
    }

    // Check for forbidden URLs
    const forbiddenPatterns = [
      '/api/ai/analyze',
      '/api/db',
      'openai',
      'deepseek',
      'chatgpt',
      'mysql',
      'postgres',
    ];

    for (const pattern of forbiddenPatterns) {
      if (url.toLowerCase().includes(pattern.toLowerCase())) {
        forbiddenUrls.push({
          pattern,
          url,
          status,
          timestamp: new Date().toISOString(),
        });
      }
    }

    // Check for CDN requests (external resources not on localhost)
    if (!url.includes('127.0.0.1') && !url.includes('localhost') && 
        (url.startsWith('http://') || url.startsWith('https://'))) {
      // Exclude common dev/bundler resources
      if (!url.includes('vite') && !url.includes('dev-server')) {
        cdnRequests.push({
          url,
          status,
          timestamp: new Date().toISOString(),
        });
      }
    }
  });

  // Navigate to app
  await page.goto(BASE_URL, { waitUntil: 'networkidle', timeout: 30000 });
  await page.waitForTimeout(3000);

  // Check activation
  const activationInput = page.locator('input[placeholder*="激活码"]');
  const isLicensed = !(await activationInput.isVisible({ timeout: 3000 }).catch(() => false));
  
  if (!isLicensed) {
    console.log('App not licensed - can only test activation page');
    await page.screenshot({ path: path.join(REPORTS_DIR, 'screenshots', '09_activation_page.png') });
    
    // Try clicking activate (to test error handling)
    try {
      await page.getByRole('button', { name: /激活/ }).first().click();
      await page.waitForTimeout(1000);
    } catch {}
  } else {
    console.log('App licensed - testing full flow');
    await page.screenshot({ path: path.join(REPORTS_DIR, 'screenshots', '09_main_page.png') });

    // Wait for page to fully load
    await page.waitForTimeout(2000);

    // Try to find and interact with various controls to trigger API calls
    const clickableButtons = page.locator('button:not([disabled])');
    const buttonCount = await clickableButtons.count();
    console.log(`Found ${buttonCount} clickable buttons`);

    // Click a few buttons to trigger potential errors
    for (let i = 0; i < Math.min(buttonCount, 10); i++) {
      try {
        const btn = clickableButtons.nth(i);
        const text = await btn.textContent();
        if (text && !/激活|Activate/i.test(text)) {
          console.log(`Clicking: ${text?.trim().substring(0, 50)}`);
          await btn.click({ timeout: 2000 });
          await page.waitForTimeout(1000);
        }
      } catch {}
    }

    // Try to navigate through the app's flow
    // Find import/collapse panels
    const collapseHeaders = page.locator('.ant-collapse-header');
    const collapseCount = await collapseHeaders.count();
    console.log(`Found ${collapseCount} collapse headers`);
    for (let i = 0; i < collapseCount; i++) {
      try {
        await collapseHeaders.nth(i).click({ timeout: 1000 });
        await page.waitForTimeout(500);
      } catch {}
    }

    await page.screenshot({ path: path.join(REPORTS_DIR, 'screenshots', '09_after_interaction.png') });
  }

  // Save all monitoring results
  const report = {
    timestamp: new Date().toISOString(),
    baseUrl: BASE_URL,
    isLicensed,
    networkErrors,
    consoleErrors,
    pageErrors,
    forbiddenUrls,
    cdnRequests,
    summary: {
      networkErrorCount: networkErrors.length,
      consoleErrorCount: consoleErrors.length,
      pageErrorCount: pageErrors.length,
      forbiddenUrlCount: forbiddenUrls.length,
      cdnRequestCount: cdnRequests.length,
      has404: networkErrors.some((e: any) => e.type === 'HTTP_404'),
      has500: networkErrors.some((e: any) => e.type === 'HTTP_500'),
      hasForbiddenApi: forbiddenUrls.length > 0,
      hasExternalRequests: cdnRequests.length > 0,
    },
  };

  fs.writeFileSync(
    path.join(REPORTS_DIR, 'network-errors.json'),
    JSON.stringify(report, null, 2),
  );

  fs.writeFileSync(
    path.join(REPORTS_DIR, 'console-errors.json'),
    JSON.stringify({ consoleErrors, pageErrors }, null, 2),
  );

  // Print summary
  console.log('\n=== MONITORING SUMMARY ===');
  console.log(`Network errors: ${networkErrors.length}`);
  console.log(`Console errors: ${consoleErrors.length}`);
  console.log(`Page errors: ${pageErrors.length}`);
  console.log(`Forbidden URLs: ${forbiddenUrls.length}`);
  console.log(`CDN requests: ${cdnRequests.length}`);

  if (networkErrors.length > 0) {
    console.log('\nNetwork errors:');
    networkErrors.forEach((e: any) => console.log(`  ${e.type}: ${e.url}`));
  }
  if (consoleErrors.length > 0) {
    console.log('\nConsole errors:');
    consoleErrors.forEach((e: any) => console.log(`  ${e.text}`));
  }
  if (forbiddenUrls.length > 0) {
    console.log('\n!!! FORBIDDEN URLS FOUND !!!');
    forbiddenUrls.forEach((e: any) => console.log(`  ${e.pattern}: ${e.url}`));
  }
});
