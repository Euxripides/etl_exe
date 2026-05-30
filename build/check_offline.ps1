Write-Host "=== 离线检查 ==="
$items = @{
    "Backend vendor" = "E:\codex\etl_exe\backend\vendor"
    "Frontend node_modules" = "E:\codex\etl_exe\frontend\node_modules"
    "Frontend dist" = "E:\codex\etl_exe\frontend\dist"
    "Main exe" = "E:\codex\etl_exe\dist\etl-flow.exe"
}

foreach ($name in $items.Keys) {
    $path = $items[$name]
    if (Test-Path $path) {
        Write-Host "[OK] $name: $path"
    } else {
        Write-Host "[MISSING] $name: $path"
    }
}

Write-Host "=== 检查完毕 ==="
