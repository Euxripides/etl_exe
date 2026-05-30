# E2E Tests for 资金流向图 (Fund Flow Graph)

Automated browser tests comparing original project vs rebuilt project.

## Setup

```bash
cd e2e
npm ci
npx playwright install chromium
```

## Running Tests

```bash
# All tests
npx playwright test

# Specific test
npx playwright test tests/03_import_and_mapping.spec.ts

# With UI
npx playwright test --ui
```

## Test Files

| File | Purpose |
|------|---------|
| 00_collect_controls.spec.ts | Collect all controls from page |
| 01_original_flow_inventory.spec.ts | Inventory original project features |
| 02_rebuild_flow_inventory.spec.ts | Inventory rebuilt project features |
| 03_import_and_mapping.spec.ts | Test import + field mapping flow |
| 04_build_graph.spec.ts | Test graph building flow |
| 05_buttons_click.spec.ts | Click all buttons, detect no-effect |
| 06_filters.spec.ts | Test all filter controls |
| 07_node_edge_detail.spec.ts | Test node/edge interaction |
| 08_export.spec.ts | Test export functionality |
| 09_network_console.spec.ts | Monitor network/console errors |
| 10_compare_original_rebuild.spec.ts | Compare both projects |
