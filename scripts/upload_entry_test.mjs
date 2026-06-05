import fs from 'node:fs';

const BASE_URL = 'http://127.0.0.1:15978';
const DATA_FILE = 'D:\\app\\桌面\\交易明细信息.xlsx';

async function request(method, path, body, timeoutMs = 300000) {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), timeoutMs);
  try {
    const response = await fetch(`${BASE_URL}${path}`, { method, body, signal: controller.signal });
    const payload = await response.json();
    return { response, payload };
  } finally {
    clearTimeout(timer);
  }
}

async function poll(sessionId) {
  const deadline = Date.now() + 10 * 60 * 1000;
  while (Date.now() < deadline) {
    await new Promise((resolve) => setTimeout(resolve, 800));
    const { response, payload } = await request('GET', `/api/flow/import-progress/${encodeURIComponent(sessionId)}`, undefined, 5000);
    if (!response.ok) throw new Error(`progress ${response.status}: ${JSON.stringify(payload)}`);
    if (payload.status === 'error') throw new Error(payload.error || 'import error');
    if (payload.status === 'done') return payload;
  }
  throw new Error('upload import timeout');
}

const started = Date.now();
const blob = await fs.openAsBlob(DATA_FILE);
const form = new FormData();
form.append('files', blob, '交易明细信息.xlsx');
const { response, payload } = await request('POST', '/api/flow/import', form, 300000);
if (!response.ok || !payload.session_id) {
  throw new Error(`upload failed ${response.status}: ${JSON.stringify(payload)}`);
}
const progress = await poll(payload.session_id);
console.log(JSON.stringify({
  status: 'PASS',
  session_id: payload.session_id,
  rows: progress.result?.rows,
  files: progress.result?.files,
  duration_ms: Date.now() - started,
}, null, 2));
