import { test } from '@playwright/test';
import * as fs from 'fs';
import * as path from 'path';

const BASE_URL = process.env.REBUILD_URL || 'http://127.0.0.1:15978';
const REPORTS_DIR = path.resolve(__dirname, '..', 'reports');

test('Test node and edge interactions on rebuilt project', async ({ page }) => {
  const results: any[] = [];
  
  fs.mkdirSync(path.join(REPORTS_DIR, 'screenshots'), { recursive: true });

  await page.goto(BASE_URL, { waitUntil: 'networkidle', timeout: 30000 });
  await page.waitForTimeout(3000);

  // Check license
  const activationInput = page.locator('input[placeholder*="激活码"]');
  if (await activationInput.isVisible({ timeout: 3000 }).catch(() => false)) {
    console.log('App not licensed - skipping node/edge tests');
    return;
  }

  await page.screenshot({ path: path.join(REPORTS_DIR, 'screenshots', '07_initial.png'), fullPage: true });

  // Check if graph canvas exists
  const flowCanvas = page.locator('.react-flow, [class*="react-flow"]');
  if (!(await flowCanvas.isVisible({ timeout: 3000 }).catch(() => false))) {
    console.log('No graph canvas found - graph may not be built yet');
    results.push({ test: 'graph_canvas', status: 'not_found' });
  } else {
    console.log('Graph canvas found');
    results.push({ test: 'graph_canvas', status: 'found' });

    // Try clicking nodes
    const nodes = page.locator('.react-flow__node');
    const nodeCount = await nodes.count();
    console.log(`Found ${nodeCount} nodes on canvas`);

    if (nodeCount > 0) {
      // Click first node
      await nodes.first().click();
      await page.waitForTimeout(1500);
      await page.screenshot({ path: path.join(REPORTS_DIR, 'screenshots', '07_node_clicked.png') });

      // Check if node detail appeared (drawer or panel)
      const nodeDetail = page.locator('.ant-drawer, [class*="subject-detail"], [class*="node-detail"]');
      if (await nodeDetail.isVisible({ timeout: 2000 }).catch(() => false)) {
        console.log('Node detail appeared');
        results.push({ test: 'node_click_detail', status: 'pass' });

        // Close detail
        try {
          await page.locator('.ant-drawer-close').first().click({ timeout: 1000 });
          await page.waitForTimeout(500);
        } catch {}
      } else {
        console.log('No node detail appeared');
        results.push({ test: 'node_click_detail', status: 'no_detail' });
      }
    } else {
      results.push({ test: 'node_click', status: 'no_nodes' });
    }

    // Try clicking edges
    const edges = page.locator('.react-flow__edge, [class*="react-flow__edge"]');
    const edgeCount = await edges.count();
    console.log(`Found ${edgeCount} edges on canvas`);

    if (edgeCount > 0) {
      await edges.first().click();
      await page.waitForTimeout(1500);
      await page.screenshot({ path: path.join(REPORTS_DIR, 'screenshots', '07_edge_clicked.png') });

      // Check for edge detail modal
      const edgeModal = page.locator('.ant-modal:visible, [class*="edge-detail"]');
      if (await edgeModal.isVisible({ timeout: 2000 }).catch(() => false)) {
        console.log('Edge detail modal appeared');
        results.push({ test: 'edge_click_detail', status: 'pass' });

        // Check for pagination
        const pagination = page.locator('.ant-pagination');
        if (await pagination.isVisible({ timeout: 1000 }).catch(() => false)) {
          results.push({ test: 'edge_detail_pagination', status: 'found' });
        }

        // Check for export button in modal
        const exportBtn = page.locator('.ant-modal button:has-text("导出"), .ant-modal button:has-text("Export")');
        if (await exportBtn.isVisible({ timeout: 1000 }).catch(() => false)) {
          results.push({ test: 'edge_detail_export', status: 'found' });
        }

        // Check for search in modal
        const searchInput = page.locator('.ant-modal input[placeholder*="搜索"], .ant-modal input[placeholder*="Search"]');
        if (await searchInput.isVisible({ timeout: 1000 }).catch(() => false)) {
          results.push({ test: 'edge_detail_search', status: 'found' });
        }

        // Close modal
        try {
          await page.locator('.ant-modal-close').first().click({ timeout: 1000 });
          await page.waitForTimeout(500);
        } catch {}
      } else {
        results.push({ test: 'edge_click_detail', status: 'no_detail' });
      }
    } else {
      results.push({ test: 'edge_click', status: 'no_edges' });
    }

    // Test canvas interactions
    // Click blank area to deselect
    try {
      await flowCanvas.click({ position: { x: 10, y: 10 } });
      await page.waitForTimeout(500);
      results.push({ test: 'canvas_deselect', status: 'pass' });
    } catch {
      results.push({ test: 'canvas_deselect', status: 'error' });
    }

    // Test zoom controls
    const zoomIn = page.locator('.react-flow__controls-zoomin');
    const zoomOut = page.locator('.react-flow__controls-zoomout');
    const fitView = page.locator('.react-flow__controls-fitview');

    if (await zoomIn.isVisible({ timeout: 1000 }).catch(() => false)) {
      await zoomIn.click();
      results.push({ test: 'zoom_in', status: 'pass' });
    }
    if (await zoomOut.isVisible({ timeout: 1000 }).catch(() => false)) {
      await zoomOut.click();
      results.push({ test: 'zoom_out', status: 'pass' });
    }
    if (await fitView.isVisible({ timeout: 1000 }).catch(() => false)) {
      await fitView.click();
      results.push({ test: 'fit_view', status: 'pass' });
    }

    // Test minimap
    const minimap = page.locator('.react-flow__minimap');
    if (await minimap.isVisible({ timeout: 1000 }).catch(() => false)) {
      results.push({ test: 'minimap', status: 'found' });
    }
  }

  // Save results
  fs.writeFileSync(
    path.join(REPORTS_DIR, 'node_edge_test_results.json'),
    JSON.stringify(results, null, 2),
  );

  console.log(`\nNode/edge test complete: ${results.length} tests`);
});
