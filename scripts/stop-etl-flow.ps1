Get-Process -Name "etl-flow" -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
Write-Output "etl-flow stopped"
Stop-Process -Id $PID -Force
