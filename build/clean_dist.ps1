$ErrorActionPreference = "Continue"
Write-Host "Cleaning build artifacts..."

$dirsToClean = @(
    "E:\codex\etl_exe\dist",
    "E:\codex\etl_exe\release",
    "E:\codex\etl_exe\frontend\dist",
    "E:\codex\etl_exe\backend\internal\web\dist"
)

foreach ($dir in $dirsToClean) {
    if (Test-Path $dir) {
        Remove-Item $dir -Recurse -Force
        Write-Host "Removed: $dir"
    }
}

Write-Host "Done"
