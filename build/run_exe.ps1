$ErrorActionPreference = "Stop"

$ProjectRoot = "E:\codex\etl_exe"
$ExePath = Join-Path $ProjectRoot "dist\etl-flow.exe"
$LogDir = Join-Path $ProjectRoot "dist\data\logs"

if (-not (Test-Path $ExePath)) {
    Write-Host "ERROR: $ExePath not found. Run build_exe.ps1 first."
    exit 1
}

# Stop old process
Write-Host "Stopping old etl-flow.exe..."
Get-Process -Name "etl-flow" -ErrorAction SilentlyContinue | Stop-Process -Force

# Ensure log dir
if (-not (Test-Path $LogDir)) {
    New-Item -ItemType Directory -Path $LogDir -Force | Out-Null
}

Write-Host "Starting etl-flow.exe..."
Write-Host "Port: 15978"
Write-Host "URL: http://127.0.0.1:15978"
Write-Host "Data: $ProjectRoot\backend\data"

$timestamp = Get-Date -Format "yyyy-MM-dd HH:mm:ss"
"[$timestamp] Starting etl-flow.exe" | Out-File -FilePath "$LogDir\run.log" -Append

$proc = Start-Process -FilePath $ExePath -WindowStyle Hidden -PassThru `
    -WorkingDirectory (Join-Path $ProjectRoot "dist") `
    -RedirectStandardOutput "$LogDir\stdout.log" `
    -RedirectStandardError "$LogDir\stderr.log"

Write-Host "PID: $($proc.Id)"
Write-Host "Logs: $LogDir"

Start-Sleep 2

try {
    $resp = Invoke-WebRequest -Uri "http://127.0.0.1:15978/api/health" -TimeoutSec 5 -UseBasicParsing
    if ($resp.StatusCode -eq 200) {
        Write-Host "OK: Health check passed"
    } else {
        Write-Host "WARN: Health check returned $($resp.StatusCode)"
    }
} catch {
    Write-Host "WARN: Health check failed. Check http://127.0.0.1:15978 manually."
}
