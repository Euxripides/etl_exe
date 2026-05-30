param(
  [int]$Port = 15978
)

Write-Output "Process:"
Get-Process -Name "etl-flow" -ErrorAction SilentlyContinue

Write-Output "Port:"
Get-NetTCPConnection -LocalPort $Port -ErrorAction SilentlyContinue

Write-Output "Health:"
try {
  $r = Invoke-WebRequest -Uri "http://127.0.0.1:$Port/api/health" -UseBasicParsing -TimeoutSec 5
  $r.Dispose()
} catch {
  Write-Output "Health check failed"
}

[Environment]::Exit(0)
