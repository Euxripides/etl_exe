#!/usr/bin/env node

import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const LOG_FILE = path.join(ROOT, 'dist', 'data', 'logs', 'app.log');
const CONSOLE_LOG_FILE = path.join(ROOT, 'dist', 'etl-flow.log');
const OUT_DIR = path.join(ROOT, 'output', 'manual-api-monitor');
const SESSION_FILE = path.join(OUT_DIR, 'current-session.json');

function ensureOutDir() {
  fs.mkdirSync(OUT_DIR, { recursive: true });
}

function startSession() {
  ensureOutDir();
  const session = {
    id: new Date().toISOString().replace(/[:.]/g, '-'),
    started_at: new Date().toISOString(),
    log_file: LOG_FILE,
  };
  fs.writeFileSync(SESSION_FILE, JSON.stringify(session, null, 2), 'utf8');
  console.log(JSON.stringify(session, null, 2));
}

function readSession() {
  if (!fs.existsSync(SESSION_FILE)) {
    throw new Error(`No active session marker: ${SESSION_FILE}`);
  }
  return JSON.parse(fs.readFileSync(SESSION_FILE, 'utf8'));
}

function parseLogs(startedAt) {
  const startMs = Date.parse(startedAt);
  const lines = [];
  if (fs.existsSync(LOG_FILE)) {
    lines.push(...fs.readFileSync(LOG_FILE, 'utf8').split(/\r?\n/));
  }
  if (fs.existsSync(CONSOLE_LOG_FILE)) {
    lines.push(...fs.readFileSync(CONSOLE_LOG_FILE, 'utf8').split(/\r?\n/));
  }
  const rows = [];
  for (const line of lines) {
    if (!line.trim()) continue;
    const parsedConsole = parseConsoleLogLine(line, startMs);
    if (parsedConsole) {
      rows.push(parsedConsole);
      continue;
    }
    let item;
    try {
      item = JSON.parse(line);
    } catch {
      continue;
    }
    if (item.message !== 'api_request') continue;
    const ts = Date.parse(item.time || item.timestamp || '');
    if (Number.isFinite(ts) && ts < startMs) continue;
    rows.push({
      time: item.time || item.timestamp || '',
      method: item.method || '',
      path: item.path || '',
      query: item.query || '',
      status: Number(item.status || 0),
      bytes: Number(item.bytes || 0),
      duration_ms: Number(item.duration_ms || 0),
      errors: item.errors || '',
      level: item.level || '',
    });
  }
  return rows;
}

function stripAnsi(value) {
  return value.replace(/\x1b\[[0-9;]*m/g, '');
}

function parseConsoleLogLine(line, startMs) {
  const clean = stripAnsi(line);
  if (!clean.includes('api_request')) return null;
  const timeMatch = clean.match(/^(\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2})/);
  if (!timeMatch) return null;
  const ts = Date.parse(timeMatch[1].replace(' ', 'T') + '+08:00');
  if (Number.isFinite(ts) && ts < startMs) return null;
  const get = (key) => {
    const re = new RegExp(`${key}=([^\\s]+)`);
    const m = clean.match(re);
    return m ? m[1] : '';
  };
  const method = get('method');
  const path = get('path');
  if (!method || !path) return null;
  return {
    time: timeMatch[1],
    method,
    path,
    query: get('query'),
    status: Number(get('status') || 0),
    bytes: Number(get('bytes') || 0),
    duration_ms: Number(get('duration_ms') || 0),
    errors: get('errors'),
    level: clean.includes(' ERR ') ? 'error' : clean.includes(' WRN ') ? 'warn' : 'info',
  };
}

function percentile(values, p) {
  if (!values.length) return 0;
  const sorted = [...values].sort((a, b) => a - b);
  const idx = Math.min(sorted.length - 1, Math.max(0, Math.ceil((p / 100) * sorted.length) - 1));
  return sorted[idx];
}

function summarize(rows) {
  const byApi = new Map();
  for (const row of rows) {
    const key = `${row.method} ${row.path}`;
    if (!byApi.has(key)) {
      byApi.set(key, {
        api: key,
        count: 0,
        ok: 0,
        errors: 0,
        durations: [],
        max_ms: 0,
        last_status: 0,
      });
    }
    const item = byApi.get(key);
    item.count++;
    item.last_status = row.status;
    if (row.status >= 400 || row.errors) {
      item.errors++;
    } else {
      item.ok++;
    }
    item.durations.push(row.duration_ms);
    item.max_ms = Math.max(item.max_ms, row.duration_ms);
  }
  return [...byApi.values()]
    .map((item) => ({
      api: item.api,
      count: item.count,
      ok: item.ok,
      errors: item.errors,
      avg_ms: Math.round(item.durations.reduce((a, b) => a + b, 0) / item.durations.length),
      p95_ms: percentile(item.durations, 95),
      max_ms: item.max_ms,
      last_status: item.last_status,
    }))
    .sort((a, b) => b.max_ms - a.max_ms || b.count - a.count);
}

function writeSummary() {
  ensureOutDir();
  const session = readSession();
  const rows = parseLogs(session.started_at);
  const apiSummary = summarize(rows);
  const slow = [...rows].sort((a, b) => b.duration_ms - a.duration_ms).slice(0, 20);
  const errors = rows.filter((row) => row.status >= 400 || row.errors);
  const result = {
    session,
    finished_at: new Date().toISOString(),
    total_requests: rows.length,
    error_requests: errors.length,
    api_summary: apiSummary,
    slow_requests: slow,
    errors,
  };
  const jsonPath = path.join(OUT_DIR, `${session.id}-summary.json`);
  const mdPath = path.join(OUT_DIR, `${session.id}-summary.md`);
  fs.writeFileSync(jsonPath, JSON.stringify(result, null, 2), 'utf8');
  fs.writeFileSync(mdPath, renderMarkdown(result), 'utf8');
  console.log(`JSON_SUMMARY=${jsonPath}`);
  console.log(`MD_SUMMARY=${mdPath}`);
}

function renderMarkdown(result) {
  const lines = [
    '# Manual API Monitor Summary',
    '',
    `- Started: ${result.session.started_at}`,
    `- Finished: ${result.finished_at}`,
    `- Total requests: ${result.total_requests}`,
    `- Error requests: ${result.error_requests}`,
    '',
    '## API Summary',
    '',
    '| API | Count | OK | Errors | Avg ms | P95 ms | Max ms | Last status |',
    '|---|---:|---:|---:|---:|---:|---:|---:|',
    ...result.api_summary.map((x) => `| ${x.api} | ${x.count} | ${x.ok} | ${x.errors} | ${x.avg_ms} | ${x.p95_ms} | ${x.max_ms} | ${x.last_status} |`),
    '',
    '## Slow Requests',
    '',
    '| Time | API | Status | Duration ms | Query |',
    '|---|---|---:|---:|---|',
    ...result.slow_requests.map((x) => `| ${x.time} | ${x.method} ${x.path} | ${x.status} | ${x.duration_ms} | ${String(x.query || '').replace(/\|/g, '/')} |`),
    '',
    '## Errors',
    '',
    result.errors.length
      ? '| Time | API | Status | Duration ms | Errors |\n|---|---|---:|---:|---|\n' + result.errors.map((x) => `| ${x.time} | ${x.method} ${x.path} | ${x.status} | ${x.duration_ms} | ${String(x.errors || '').replace(/\|/g, '/')} |`).join('\n')
      : 'No API errors recorded.',
    '',
  ];
  return lines.join('\n');
}

const command = process.argv[2] || 'summary';
if (command === 'start') {
  startSession();
} else if (command === 'summary') {
  writeSummary();
} else {
  console.error('Usage: node scripts/manual_api_monitor.mjs start|summary');
  process.exit(1);
}
