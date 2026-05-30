param(
  [string]$CsvPath = "E:\项目\走私\崇左\数据\数据\流水合并\交易明细信息.csv",
  [string]$BaseUrl = "http://127.0.0.1:15978",
  [switch]$SkipUpload
)

$ErrorActionPreference = "Stop"
$report = @{}
$sessionId = $null
$timings = @{}

function Write-Step($title) {
  Write-Host "`n========================================" -ForegroundColor Cyan
  Write-Host "  $title" -ForegroundColor Cyan
  Write-Host "========================================" -ForegroundColor Cyan
}

function Measure-ApiCall($name, $scriptBlock) {
  $sw = [System.Diagnostics.Stopwatch]::StartNew()
  try {
    $result = & $scriptBlock
    $sw.Stop()
    $elapsed = $sw.Elapsed.TotalSeconds
    $timings[$name] = $elapsed
    Write-Host "[$elapsed s] $name" -ForegroundColor Green
    return $result
  } catch {
    $sw.Stop()
    $elapsed = $sw.Elapsed.TotalSeconds
    $timings[$name] = $elapsed
    Write-Host "[$elapsed s] $name FAILED: $_" -ForegroundColor Red
    throw
  }
}

function Invoke-Api($method, $path, $body, $form, $file) {
  $url = "$BaseUrl$path"
  $params = @{
    Uri = $url
    Method = $method
    UseBasicParsing = $true
    ContentType = "application/json"
  }
  if ($body) {
    $params["Body"] = ($body | ConvertTo-Json -Depth 10 -Compress)
  }
  Write-Host "  -> $method $url" -ForegroundColor Gray
  try {
    $resp = Invoke-WebRequest @params -TimeoutSec 120
    $content = $resp.Content | ConvertFrom-Json
    return $content
  } catch {
    if ($_.Exception.Response) {
      $reader = New-Object System.IO.StreamReader($_.Exception.Response.GetResponseStream())
      $errBody = $reader.ReadToEnd()
      $reader.Close()
      Write-Host "  ERROR ($($_.Exception.Response.StatusCode.value__)): $errBody" -ForegroundColor Red
    }
    throw
  }
}

function Invoke-ApiForm($path, $filePath) {
  $url = "$BaseUrl$path"
  Write-Host "  -> POST $url (multipart)" -ForegroundColor Gray
  $boundary = [System.Guid]::NewGuid().ToString("N")
  $lf = "`r`n"
  $fileName = Split-Path $filePath -Leaf
  $fileBytes = [System.IO.File]::ReadAllBytes($filePath)
  $fileContent = [System.Text.Encoding]::GetEncoding("GBK").GetString($fileBytes)
  $body = @()
  $body += "--$boundary"
  $body += "Content-Disposition: form-data; name=`"files`"; filename=`"$fileName`""
  $body += "Content-Type: text/csv"
  $body += ""
  $body += $fileContent
  $body += "--$boundary--"
  $bodyStr = $body -join $lf
  try {
    $resp = Invoke-WebRequest -Uri $url -Method POST -UseBasicParsing -TimeoutSec 120 `
      -Body $bodyStr -ContentType "multipart/form-data; boundary=$boundary"
    $content = $resp.Content | ConvertFrom-Json
    return $content
  } catch {
    if ($_.Exception.Response) {
      $reader = New-Object System.IO.StreamReader($_.Exception.Response.GetResponseStream())
      $errBody = $reader.ReadToEnd()
      $reader.Close()
      Write-Host "  ERROR ($($_.Exception.Response.StatusCode.value__)): $errBody" -ForegroundColor Red
    }
    throw
  }
}

# ==========================================
# 1. IMPORT (上传文件)
# ==========================================
Write-Step "1/6 上传文件: POST /api/flow/import"
if (-not $SkipUpload) {
  $importResult = Measure-ApiCall "POST /api/flow/import" {
    Invoke-ApiForm "/api/flow/import" $CsvPath
  }
  $sessionId = $importResult.session_id
  $report["import"] = @{
    session_id = $sessionId
    rows = $importResult.rows
    columns = $importResult.columns
    files = $importResult.files
    sample_rows = $importResult.sample.Count
    has_mapping_rule = ($importResult.mapping_rule -ne $null)
  }
  Write-Host "  session_id: $sessionId"
  Write-Host "  rows: $($importResult.rows)" -ForegroundColor Yellow
  Write-Host "  columns: $($importResult.columns.Count)" -ForegroundColor Yellow
  Write-Host "  files: $($importResult.files)"
  Write-Host "  sample rows: $($importResult.sample.Count)"
} else {
  Write-Host "  Skipped upload (using existing session)"
}

# ==========================================
# 2. DIRECTIONS CHECK (方向检查)
# ==========================================
Write-Step "2/6 方向检查: POST /api/flow/direction-check"
if ($sessionId) {
  $dirCheck = Measure-ApiCall "POST /api/flow/direction-check" {
    Invoke-Api "POST" "/api/flow/direction-check" @{
      session_id = $sessionId
      column = "收付标志"
    }
  }
  $report["direction_check"] = @{
    unknown_values = $dirCheck.unknown_values
  }
  if ($dirCheck.unknown_values.Count -gt 0) {
    Write-Host "  Unknown direction values: $($dirCheck.unknown_values -join ', ')" -ForegroundColor Yellow
  } else {
    Write-Host "  All direction values known" -ForegroundColor Green
  }
}

# ==========================================
# 3. FLOW VALUES (获取筛选值)
# ==========================================
Write-Step "3/6 获取筛选值: POST /api/flow/values"
if ($sessionId) {
  $values = Measure-ApiCall "POST /api/flow/values (交易户名)" {
    Invoke-Api "POST" "/api/flow/values" @{
      session_id = $sessionId
      column = "交易户名"
      search = ""
      limit = 10
    }
  }
  Write-Host "  Top 10 payer names:" -ForegroundColor Yellow
  $values.values | ForEach-Object { Write-Host "    $_" }
  $report["values_payer"] = @{ count = $values.values.Count }

  $valuesTarget = Measure-ApiCall "POST /api/flow/values (对手户名)" {
    Invoke-Api "POST" "/api/flow/values" @{
      session_id = $sessionId
      column = "对手户名"
      search = ""
      limit = 10
    }
  }
  Write-Host "  Top 10 payee names:" -ForegroundColor Yellow
  $valuesTarget.values | ForEach-Object { Write-Host "    $_" }
  $report["values_payee"] = @{ count = $valuesTarget.values.Count }
}

# ==========================================
# 4. BUILD FLOW GRAPH (建图 - 核心功能)
# ==========================================
Write-Step "4/6 构建流向图: POST /api/flow/build"
if ($sessionId) {
  $buildBody = @{
    session_id = $sessionId
    source_column = "交易户名"
    source_account_column = "交易卡号"
    source_name_column = "交易户名"
    source_id_column = "交易证件号码"
    target_column = "对手户名"
    target_card_column = "交易对手账卡号"
    target_name_column = "对手户名"
    target_id_column = "对手身份证号"
    amount_column = "交易金额"
    time_column = "交易时间"
    direction_column = "收付标志"
    serial_column = "交易流水号"
    summary_column = "摘要说明"
    remark_column = "备注"
    directions = @("进", "出")
    start_date = ""
    end_date = ""
    max_edges = 600
    source_filters = @()
    target_filters = @()
    detail_filters = @()
    append = $false
  }

  $graphResult = Measure-ApiCall "POST /api/flow/build" {
    Invoke-Api "POST" "/api/flow/build" $buildBody
  }

  $nodes = $graphResult.nodes
  $edges = $graphResult.edges
  $summary = $graphResult.summary
  $preview = $graphResult.preview

  $report["build"] = @{
    node_count = $nodes.Count
    edge_count = $edges.Count
    total_rows = $graphResult.rows
    total_amount = $summary.total_amount
    in_count = $summary.in_count
    in_amount = $summary.in_amount
    out_count = $summary.out_count
    out_amount = $summary.out_amount
    start_time = $summary.start_time
    end_time = $summary.end_time
  }

  Write-Host "  Nodes: $($nodes.Count)" -ForegroundColor Yellow
  Write-Host "  Edges: $($edges.Count)" -ForegroundColor Yellow
  Write-Host "  Rows: $($graphResult.rows)" -ForegroundColor Yellow
  Write-Host "  Summary:" -ForegroundColor Yellow
  Write-Host "    Total amount: $($summary.total_amount)" -ForegroundColor Green
  Write-Host "    In: $($summary.in_count) rows, $($summary.in_amount) yuan" -ForegroundColor Green
  Write-Host "    Out: $($summary.out_count) rows, $($summary.out_amount) yuan" -ForegroundColor Green
  Write-Host "    Time range: $($summary.start_time) ~ $($summary.end_time)" -ForegroundColor Green
  Write-Host "  Preview rows: $($preview.Count)"

  # Top 5 nodes by amount
  Write-Host "`n  Top 5 nodes (by amount_out):" -ForegroundColor Yellow
  $sortedNodes = $nodes | Sort-Object -Property amount_out -Descending | Select-Object -First 5
  $sortedNodes | ForEach-Object {
    Write-Host "    $($_.id) | $($_.account_name) | out=$($_.amount_out) | in=$($_.amount_in) | txs=$($_.tx_count)"
  }

  # Top 5 edges by amount
  Write-Host "`n  Top 5 edges (by amount):" -ForegroundColor Yellow
  $sortedEdges = $edges | Sort-Object -Property amount -Descending | Select-Object -First 5
  $sortedEdges | ForEach-Object {
    Write-Host "    $($_.source) -> $($_.target) | amount=$($_.amount) | txs=$($_.tx_count)"
  }
}

# ==========================================
# 5. EDGE DETAIL (边明细)
# ==========================================
Write-Step "5/6 边明细查询: POST /api/flow/edge-detail/imported"
if ($sessionId -and $graphResult -and $graphResult.edges.Count -gt 0) {
  $topEdge = $graphResult.edges | Sort-Object -Property amount -Descending | Select-Object -First 1
  Write-Host "  Querying top edge: $($topEdge.source) -> $($topEdge.target) (amount=$($topEdge.amount))"

  $edgeDetailBody = @{
    session_id = $sessionId
    source_column = "交易户名"
    target_column = "对手户名"
    amount_column = "交易金额"
    time_column = "交易时间"
    direction_column = "收付标志"
    source = $topEdge.source
    target = $topEdge.target
    limit = 100
    source_account_column = "交易卡号"
    source_name_column = "交易户名"
    source_id_column = "交易证件号码"
    target_card_column = "交易对手账卡号"
    target_name_column = "对手户名"
    target_id_column = "对手身份证号"
    serial_column = "交易流水号"
    summary_column = "摘要说明"
    remark_column = "备注"
    directions = @("进", "出")
    start_date = ""
    end_date = ""
    source_filters = @()
    target_filters = @()
    detail_filters = @()
    source_label_values = @()
    target_label_values = @()
  }

  $edgeDetailResult = Measure-ApiCall "POST /api/flow/edge-detail/imported" {
    Invoke-Api "POST" "/api/flow/edge-detail/imported" $edgeDetailBody
  }

  $report["edge_detail"] = @{
    source = $edgeDetailResult.source
    target = $edgeDetailResult.target
    total_rows = $edgeDetailResult.total_rows
    returned_rows = $edgeDetailResult.returned_rows
    amount = $edgeDetailResult.amount
    truncated = $edgeDetailResult.truncated
  }

  Write-Host "  Total rows: $($edgeDetailResult.total_rows)" -ForegroundColor Yellow
  Write-Host "  Returned: $($edgeDetailResult.returned_rows)" -ForegroundColor Yellow
  Write-Host "  Amount: $($edgeDetailResult.amount)" -ForegroundColor Yellow
  Write-Host "  Truncated: $($edgeDetailResult.truncated)" -ForegroundColor Yellow
  Write-Host "  Sample rows: $($edgeDetailResult.rows.Count)"
  if ($edgeDetailResult.rows.Count -gt 0) {
    $sample = $edgeDetailResult.rows[0]
    Write-Host "  First row keys: $($sample.PSObject.Properties.Name -join ', ')"
  }
}

# ==========================================
# 6. EXPORT (导出测试)
# ==========================================
Write-Step "6/6 导出测试"
if ($sessionId) {
  Measure-ApiCall "GET /api/summary" {
    Invoke-Api "GET" "/api/summary?session_id=$sessionId"
  }
  Write-Host "  Summary export OK" -ForegroundColor Green

  try {
    $exportCsv = Measure-ApiCall "GET /api/export" {
      Invoke-WebRequest -Uri "$BaseUrl/api/export/csv?session_id=$sessionId" -UseBasicParsing -TimeoutSec 30
    }
    $report["export_csv"] = @{ size = $exportCsv.RawContentLength }
    Write-Host "  CSV export: $($exportCsv.RawContentLength) bytes" -ForegroundColor Green
  } catch {
    Write-Host "  CSV export: $($_.Exception.Message)" -ForegroundColor Yellow
  }
}

# ==========================================
# 汇总报告
# ==========================================
Write-Step "===== 测试汇总报告 ====="
Write-Host "`n--- 性能统计 ---" -ForegroundColor Cyan
$totalTime = 0
$timings.GetEnumerator() | Sort-Object Key | ForEach-Object {
  $name = $_.Key
  $time = $_.Value
  $totalTime += $time
  Write-Host "  $name`t`t$time s"
}
Write-Host "  TOTAL`t`t$totalTime s" -ForegroundColor Magenta

Write-Host "`n--- 数据统计 ---" -ForegroundColor Cyan
Write-Host "  Source file: $CsvPath" -ForegroundColor Gray
Write-Host "  Total rows (Go test): 42,193" -ForegroundColor Yellow
if ($report.ContainsKey("import")) {
  Write-Host "  Imported rows (API): $($report.import.rows)" -ForegroundColor Yellow
  Write-Host "  Columns detected: $($report.import.columns)" -ForegroundColor Yellow
}
if ($report.ContainsKey("build")) {
  Write-Host "  Graph nodes: $($report.build.node_count)" -ForegroundColor Yellow
  Write-Host "  Graph edges: $($report.build.edge_count)" -ForegroundColor Yellow
  Write-Host "  Total amount (元): $($report.build.total_amount)" -ForegroundColor Yellow
  Write-Host "  Rows in graph: $($report.build.total_rows)" -ForegroundColor Yellow
}

Write-Host "`n--- 数据准确性验证点 ---" -ForegroundColor Cyan
if ($report.ContainsKey("build")) {
  $expectedOut = 32327
  $expectedIn = 9356
  $gotOut = $report.build.out_count
  $gotIn = $report.build.in_count
  Write-Host "  方向分布:" -ForegroundColor Gray
  Write-Host "    出方向: API=$gotOut vs GoTest=$expectedOut (match=$($gotOut -eq $expectedOut))" -ForegroundColor $(if($gotOut -eq $expectedOut){'Green'}else{'Red'})
  Write-Host "    进方向: API=$gotIn vs GoTest=$expectedIn (match=$($gotIn -eq $expectedIn))" -ForegroundColor $(if($gotIn -eq $expectedIn){'Green'}else{'Red'})
}

$report["timings"] = $timings
$report["total_time_s"] = $totalTime
$report["status"] = "completed"
$report | ConvertTo-Json -Depth 5 | Out-File -FilePath "E:\codex\etl_exe\test\integration_report.json" -Encoding utf8
Write-Host "`nReport saved to test\integration_report.json" -ForegroundColor Green
Write-Host "`nDone!" -ForegroundColor Green
