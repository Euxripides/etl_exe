import { test } from '@playwright/test';
import * as fs from 'fs';
import * as path from 'path';

const TESTDATA = JSON.parse(
  fs.readFileSync(path.resolve(__dirname, '..', 'fixtures', 'testdata-path.json'), 'utf-8'),
);

test('Build graph and verify', async ({ page }) => {
  const results: any = {
    tests: [],
  };

  const reportsDir = path.resolve(__dirname, '..', 'reports');
  fs.mkdirSync(path.join(reportsDir, 'screenshots'), { recursive: true });

  await page.goto(TESTDATA.rebuildBaseUrl, { waitUntil: 'networkidle', timeout: 30000 });
  await page.waitForTimeout(3000);

  // Check license
  const activationInput = page.locator('input[placeholder*="激活码"]');
  if (await activationInput.isVisible({ timeout: 3000 }).catch(() => false)) {
    console.log('App not licensed - skipping graph build test');
    results.summary = 'NOT LICENSED';
    fs.writeFileSync(path.join(reportsDir, 'graph_build_results.json'), JSON.stringify(results, null, 2));
    return;
  }

  const networkCalls: string[] = [];
  page.on('response', resp => {
    if (resp.url().includes('/api/')) {
      networkCalls.push(`${resp.status()} ${resp.url()}`);
    }
  });

  // Step 1: Find and click "计算并生成图" button
  const buildButton = page.getByRole('button', { name: /计算并生成图|生成图|Build|构图|计算/ });
  
  if (await buildButton.isVisible({ timeout: 5000 }).catch(() => false)) {
    console.log('Build button found');
    results.tests.push({ step: 'find_build_button', status: 'pass' });

    // Click to build graph
    await buildButton.click();
    console.log('Clicked build button');
    results.tests.push({ step: 'click_build_button', status: 'pass' });

    // Wait for loading
    await page.waitForTimeout(3000);

    // Check if loading indicator appeared
    const loadingIndicator = page.locator('.ant-spin, .ant-btn-loading');
    const hadLoading = await loadingIndicator.isVisible({ timeout: 2000 }).catch(() => false);
    results.tests.push({ step: 'loading_indicator', status: hadLoading ? 'pass' : 'not_seen' });

    // Wait for graph to render
    await page.waitForTimeout(5000);

    // Check for graph on canvas
    const flowCanvas = page.locator('.react-flow');
    const canvasFound = await flowCanvas.isVisible({ timeout: 5000 }).catch(() => false);
    results.tests.push({ step: 'canvas_visible', status: canvasFound ? 'pass' : 'fail' });

    // Count nodes and edges
    const nodes = page.locator('.react-flow__node');
    const edges = page.locator('.react-flow__edge');
    const nodeCount = await nodes.count();
    const edgeCount = await edges.count();

    console.log(`Graph: ${nodeCount} nodes, ${edgeCount} edges`);
    results.nodeCount = nodeCount;
    results.edgeCount = edgeCount;
    results.tests.push({ 
      step: 'node_count', 
      status: nodeCount > 0 ? 'pass' : 'fail',
      count: nodeCount,
    });
    results.tests.push({ 
      step: 'edge_count', 
      status: edgeCount > 0 ? 'pass' : 'fail',
      count: edgeCount,
    });

    await page.screenshot({ path: path.join(reportsDir, 'screenshots', '04_graph_built.png') });
    results.tests.push({ step: 'screenshot_taken', status: 'pass' });

    // Check for right panel statistics
    const summaryPanel = page.locator('[class*="summary"], [class*="statistics"], [class*="统计"]');
    if (await summaryPanel.isVisible({ timeout: 2000 }).catch(() => false)) {
      console.log('Summary/statistics panel found');
      results.tests.push({ step: 'summary_panel', status: 'pass' });
    } else {
      results.tests.push({ step: 'summary_panel', status: 'not_found' });
    }

    // Check that API was called
    const buildApi = networkCalls.find(c => c.includes('/api/flow/build') || c.includes('/api/graph/build'));
    results.tests.push({
      step: 'api_call',
      status: buildApi ? 'pass' : 'fail',
      apiResponse: buildApi,
    });

  } else {
    console.log('Build button NOT found - graph may already be present');
    results.tests.push({ step: 'find_build_button', status: 'not_found' });

    // Check if graph already exists on canvas
    const nodes = page.locator('.react-flow__node');
    const nodeCount = await nodes.count();
    if (nodeCount > 0) {
      console.log(`Graph already present: ${nodeCount} nodes`);
      results.alreadyBuilt = true;
      results.nodeCount = nodeCount;
    }
  }

  // Record all API calls
  results.apiCalls = networkCalls;

  // Check for JS errors (blank area check)
  const flowArea = page.locator('.react-flow');
  if (await flowArea.isVisible({ timeout: 2000 }).catch(() => false)) {
    const flowBox = await flowArea.boundingBox();
    results.flowAreaSize = flowBox ? { width: flowBox.width, height: flowBox.height } : null;
    results.tests.push({ 
      step: 'flow_area_size', 
      status: flowBox && flowBox.width > 100 && flowBox.height > 100 ? 'pass' : 'fail',
      size: flowBox,
    });
  }

  fs.writeFileSync(
    path.join(reportsDir, 'graph_build_results.json'),
    JSON.stringify(results, null, 2),
  );

  console.log('\nGraph build test complete');
  console.log(JSON.stringify(results, null, 2));
});
