const fs = require('fs');
const path = require('path');
const http = require('http');

const csvPath = process.argv[2] || 'E:\\项目\\传销\\梅州\\2 调单\\清洗\\20240812\\交易明细信息_2.csv';
const host = '127.0.0.1';
const port = 15978;

function httpReq(method, urlPath, body, contentType) {
  return new Promise((resolve, reject) => {
    const opts = { hostname: host, port, path: urlPath, method, headers: {} };
    if (body && contentType) {
      opts.headers['Content-Type'] = contentType;
    }
    if (body && !contentType) {
      opts.headers['Content-Type'] = 'application/json';
      body = JSON.stringify(body);
    }
    const req = http.request(opts, (res) => {
      let data = '';
      res.on('data', chunk => data += chunk);
      res.on('end', () => {
        try { resolve({ status: res.statusCode, body: JSON.parse(data) }); }
        catch { resolve({ status: res.statusCode, text: data }); }
      });
    });
    req.on('error', reject);
    if (body) req.write(typeof body === 'string' ? body : JSON.stringify(body));
    req.end();
  });
}

async function importCsv() {
  const boundary = '----BOUNDARY' + Date.now();
  const fileContent = fs.readFileSync(csvPath);
  const fileName = path.basename(csvPath);
  
  let multipart = '';
  multipart += '--' + boundary + '\r\n';
  multipart += 'Content-Disposition: form-data; name="files"; filename="' + fileName + '"\r\n';
  multipart += 'Content-Type: application/octet-stream\r\n\r\n';
  
  const head = Buffer.from(multipart);
  const tail = Buffer.from('\r\n--' + boundary + '--\r\n');
  const body = Buffer.concat([head, fileContent, tail]);
  
  return new Promise((resolve, reject) => {
    const req = http.request({
      hostname: host, port, path: '/api/flow/import', method: 'POST',
      headers: { 'Content-Type': 'multipart/form-data; boundary=' + boundary, 'Content-Length': body.length },
    }, (res) => {
      let data = '';
      res.on('data', chunk => data += chunk);
      res.on('end', () => resolve({ status: res.statusCode, body: JSON.parse(data) }));
    });
    req.on('error', reject);
    req.write(body);
    req.end();
  });
}

async function main() {
  // Step 1: Import
  console.log('=== IMPORT ===');
  const importResult = await importCsv();
  console.log(`Status: ${importResult.status}`);
  console.log(`Rows: ${importResult.body.rows}`);
  console.log(`Columns: ${importResult.body.columns?.length}`);
  console.log(`SessionID: ${importResult.body.session_id}`);
  
  const sessionId = importResult.body.session_id;
  const columns = importResult.body.columns || [];
  
  // Step 2: Build graph with correct mapping
  console.log('\n=== BUILD ===');
  const buildPayload = {
    session_id: sessionId,
    source_name_column: '交易方户名',
    source_account_column: '交易账号',
    source_id_column: '交易方证件号码',
    target_name_column: '对手户名',
    target_card_column: '交易对手账卡号',
    target_id_column: '对手身份证号',
    amount_column: '交易金额',
    time_column: '交易时间',
    direction_column: '收付标志',
    serial_column: '交易流水号',
    summary_column: '摘要说明',
    remark_column: '备注',
  };
  const buildResult = await httpReq('POST', '/api/flow/build', buildPayload);
  console.log(`Status: ${buildResult.status}`);
  if (buildResult.body) {
    console.log(`Nodes: ${buildResult.body.nodes?.length}`);
    console.log(`Edges: ${buildResult.body.edges?.length}`);
    console.log(`Rows: ${buildResult.body.rows}`);
    if (buildResult.body.detail) console.log(`Detail: ${JSON.stringify(buildResult.body.detail)}`);
  } else {
    console.log(`Response: ${buildResult.text}`);
  }
  
  // Step 4: Test filter values
  console.log('\n=== P1-010: FILTER VALUES ===');
  const valsResult = await httpReq('POST', '/api/flow/values', { session_id: sessionId, column: columns[0] || '', search: '', limit: 5 });
  console.log(`Status: ${valsResult.status}, Values: ${valsResult.body?.values?.length || 0}`);

  // Step 5: Test subject search
  console.log('\n=== P1-007: SUBJECT SEARCH ===');
  const subjResult = await httpReq('GET', '/api/subject/search?session_id=' + sessionId + '&q=');
  console.log(`Status: ${subjResult.status}, Subjects: ${subjResult.body?.subjects?.length || 0}`);

  // Step 6: Test direction rules
  console.log('\n=== P1-008: DIRECTION RULES ===');
  const dirResult = await httpReq('POST', '/api/flow/direction-rules', { aliases: { inbound: '进', outbound: '出' } });
  console.log(`Status: ${dirResult.status}, Body: ${JSON.stringify(dirResult.body)}`);

  // Step 7: Test history list
  console.log('\n=== P1-009: HISTORY ===');
  const histResult = await httpReq('GET', '/api/flow/history');
  console.log(`Status: ${histResult.status}, Items: ${histResult.body?.items?.length || 0}`);

  // Step 8: Test edge detail
  console.log('\n=== P1-005: EDGE DETAIL (API) ===');
  if (buildResult.body?.edges?.length > 0) {
    const edge = buildResult.body.edges[0];
    const edgeResult = await httpReq('GET', '/api/flow/edge-detail?job_id=' + sessionId + '&source=' + encodeURIComponent(edge.source) + '&target=' + encodeURIComponent(edge.target) + '&limit=5');
    console.log(`Status: ${edgeResult.status}, Rows: ${edgeResult.body?.total_rows || 0}`);
  }
  if (buildResult.body?.edges?.length > 1) {
    const edge2 = buildResult.body.edges[1];
    const edgeResult2 = await httpReq('GET', '/api/flow/edge-detail?job_id=' + sessionId + '&source=' + encodeURIComponent(edge2.source) + '&target=' + encodeURIComponent(edge2.target) + '&limit=5');
    console.log(`Edge 2: Status: ${edgeResult2.status}, Rows: ${edgeResult2.body?.total_rows || 0}`);
  }

  // Step 9: Test export
  console.log('\n=== P1-003: EXPORT (API) ===');
  const exportCsvResult = await httpReq('GET', '/api/export/csv?session_id=' + sessionId);
  console.log(`Export CSV: Status: ${exportCsvResult.status}, Size: ${exportCsvResult.text ? exportCsvResult.text.length : 'N/A'} bytes`);
  
  const exportGraphResult = await httpReq('GET', '/api/export/graph?session_id=' + sessionId);
  console.log(`Export Graph: Status: ${exportGraphResult.status}, Size: ${exportGraphResult.text ? exportGraphResult.text.length : 'N/A'} bytes`);

  // Step 10: Test edge-detail POST endpoint
  console.log('\n=== P1-005: EDGE DETAIL POST ===');
  if (buildResult.body?.edges?.length > 0) {
    const edge = buildResult.body.edges[0];
    const edgePostPayload = {
      session_id: sessionId,
      source_account_column: '交易账号',
      source_name_column: '交易方户名',
      target_card_column: '交易对手账卡号',
      target_name_column: '对手户名',
      amount_column: '交易金额',
      time_column: '交易时间',
      direction_column: '收付标志',
      serial_column: '交易流水号',
      summary_column: '摘要说明',
      remark_column: '备注',
      source: edge.source,
      target: edge.target,
      limit: 5,
    };
    const edgePostResult = await httpReq('POST', '/api/flow/edge-detail/imported', edgePostPayload);
    console.log(`Edge detail POST: Status: ${edgePostResult.status}, Rows: ${edgePostResult.body?.total_rows || edgePostResult.body?.returned_rows || 0}`);
  }

  console.log('\n=== DONE ===');
}

main().catch(e => console.error('FATAL:', e.message));
