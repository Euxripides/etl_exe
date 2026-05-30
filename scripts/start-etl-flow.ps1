param(
  [int]$Port = 15978
)

$ExePath = "E:\codex\etl_exe\dist\etl-flow.exe"
$WorkDir = "E:\codex\etl_exe\dist"
$LogPath = "E:\codex\etl_exe\dist\etl-flow.log"
$ErrPath = "E:\codex\etl_exe\dist\etl-flow.err.log"

Get-Process etl-flow -ErrorAction SilentlyContinue | Stop-Process -Force

$pid_etl = (Start-Process `
  -FilePath $ExePath `
  -WorkingDirectory $WorkDir `
  -RedirectStandardOutput $LogPath `
  -RedirectStandardError $ErrPath `
  -WindowStyle Hidden `
  -PassThru).Id

Write-Host "Started PID=$pid_etl"
Write-Host "Log=$LogPath"
Write-Host "ErrLog=$ErrPath"

# 子进程已独立启动，强制终止当前 PowerShell
Stop-Process -Id $PID -Force
