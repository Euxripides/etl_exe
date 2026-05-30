param(
  [int]$Port = 15978
)

$ErrorActionPreference = "SilentlyContinue"

# 1) 构建
Set-Location "E:\codex\etl_exe\backend"
go build -o "..\dist\etl-flow.exe" -ldflags="-s -w" .\cmd\etl-flow
if ($LASTEXITCODE -ne 0) {
  Write-Host "BUILD FAILED"
  [Environment]::Exit(1)
}

# 2) 杀旧进程
Get-Process etl-flow | Stop-Process -Force

# 3) 启动
$p = Start-Process `
  -FilePath "E:\codex\etl_exe\dist\etl-flow.exe" `
  -WorkingDirectory "E:\codex\etl_exe\dist" `
  -RedirectStandardOutput "E:\codex\etl_exe\dist\etl-flow.log" `
  -RedirectStandardError "E:\codex\etl_exe\dist\etl-flow.err.log" `
  -WindowStyle Hidden `
  -PassThru

Write-Host "Started PID=$($p.Id)"

# 4) 健康检查
for ($i = 0; $i -lt 15; $i++) {
  try {
    $r = Invoke-WebRequest -Uri "http://127.0.0.1:$Port/api/health" -UseBasicParsing -TimeoutSec 2
    if ($r.StatusCode -eq 200) {
      $r.Dispose()
      Write-Host "Health OK: http://127.0.0.1:$Port/api/health"
      [Environment]::Exit(0)
    }
    $r.Dispose()
  } catch { }
  Start-Sleep -Seconds 1
}

Write-Host "Health check failed"
[Environment]::Exit(1)
