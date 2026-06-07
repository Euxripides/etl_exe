param(
    [int]$ActivationHours = 24,
    [string]$MachineCode = "",
    [switch]$Rebuild,
    [switch]$IncludeTools,
    [switch]$IncludeTestActivation
)

$ErrorActionPreference = "Stop"

$ProjectRoot = "E:\codex\etl_exe"
$DistDir = Join-Path $ProjectRoot "dist"
$ReleaseDir = Join-Path $ProjectRoot "release"
$BuildScript = Join-Path $ProjectRoot "build\build_exe.ps1"

if ($Rebuild -or -not (Test-Path -LiteralPath (Join-Path $DistDir "etl-flow.exe"))) {
    $buildArgs = @(
        "-NoLogo", "-NonInteractive", "-NoProfile", "-File", $BuildScript,
        "-ActivationHours", $ActivationHours
    )
    if ($MachineCode) { $buildArgs += @("-MachineCode", $MachineCode) }
    if (-not $IncludeTestActivation) { $buildArgs += "-NoTestActivation" }
    & powershell @buildArgs
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
}

$version = "1.0.0"
$verFile = Join-Path $ProjectRoot "VERSION"
if (Test-Path -LiteralPath $verFile) {
    $version = (Get-Content -LiteralPath $verFile -Raw).Trim()
}

$timestamp = Get-Date -Format "yyyyMMdd-HHmmss"
$releaseName = "etl-flow-v${version}-${timestamp}"
$relDir = Join-Path $ReleaseDir $releaseName
$zipFile = Join-Path $ReleaseDir "${releaseName}.zip"

if (Test-Path -LiteralPath $relDir) { Remove-Item -LiteralPath $relDir -Recurse -Force }
New-Item -ItemType Directory -Path $relDir -Force | Out-Null

Write-Host "==== Release Package ===="
Write-Host "Release: $releaseName"

Copy-Item -LiteralPath (Join-Path $DistDir "etl-flow.exe") -Destination $relDir -Force

$duckDbDistDir = Join-Path $DistDir "tools\duckdb"
$duckDbProjectDir = Join-Path $ProjectRoot "tools\duckdb"
$duckDbDist = Join-Path $duckDbDistDir "duckdb.exe"
$duckDbProject = Join-Path $duckDbProjectDir "duckdb.exe"
$duckDbSource = $null
if (Test-Path -LiteralPath $duckDbDist) {
    $duckDbSource = $duckDbDistDir
} elseif (Test-Path -LiteralPath $duckDbProject) {
    $duckDbSource = $duckDbProjectDir
}
if ($duckDbSource) {
    $duckDbDest = Join-Path $relDir "tools\duckdb"
    New-Item -ItemType Directory -Path $duckDbDest -Force | Out-Null
    Copy-Item -Path (Join-Path $duckDbSource "*") -Destination $duckDbDest -Recurse -Force
} else {
    Write-Host "DuckDB CLI not included; place duckdb.exe under tools\duckdb before building an analysis-ready offline package."
}

$cfgDir = Join-Path $relDir "config"
New-Item -ItemType Directory -Path $cfgDir -Force | Out-Null
$cfgFile = Join-Path $DistDir "config\config.json"
if (-not (Test-Path -LiteralPath $cfgFile)) {
    $cfgFile = Join-Path $ProjectRoot "backend\config\config.json"
}
Copy-Item -LiteralPath $cfgFile -Destination $cfgDir -Force

foreach ($dir in @("analysis", "control", "logs", "outputs", "rule_samples", "uploads")) {
    New-Item -ItemType Directory -Path (Join-Path (Join-Path $relDir "data") $dir) -Force | Out-Null
}

# Copy frontend dist as filesystem fallback (belt-and-suspenders for offline use)
$frontendDistDir = Join-Path $ProjectRoot "frontend\dist"
if (Test-Path -LiteralPath $frontendDistDir) {
    $relDistDir = Join-Path $relDir "dist"
    New-Item -ItemType Directory -Path $relDistDir -Force | Out-Null
    Get-ChildItem -LiteralPath $frontendDistDir | Copy-Item -Destination $relDistDir -Recurse -Force
    Write-Host "Frontend dist filesystem fallback included."
}

# Copy convenience scripts
foreach ($script in @("run.bat", "stop.bat")) {
    $scriptPath = Join-Path $DistDir $script
    if (Test-Path -LiteralPath $scriptPath) {
        Copy-Item -LiteralPath $scriptPath -Destination $relDir -Force
    }
}

# Copy DuckDB extensions for offline use
$duckDbExtSource = Join-Path $ProjectRoot "tools\duckdb\extensions"
if (Test-Path -LiteralPath $duckDbExtSource) {
    $destExtDir = Join-Path $relDir "tools\duckdb\extensions"
    Copy-Item -Path (Join-Path $duckDbExtSource "*") -Destination $destExtDir -Recurse -Force
    Write-Host "DuckDB extensions included."
}

$readme = Join-Path $ProjectRoot "README.md"
if (Test-Path -LiteralPath $readme) {
    Copy-Item -LiteralPath $readme -Destination $relDir -Force
}

if ($IncludeTools) {
    $toolsDir = Join-Path $relDir "tools"
    New-Item -ItemType Directory -Path $toolsDir -Force | Out-Null
    foreach ($tool in @("license-gen.exe", "license-tool.exe", "machine-code.exe")) {
        $toolPath = Join-Path (Join-Path $ProjectRoot "tools") $tool
        if (Test-Path -LiteralPath $toolPath) {
            Copy-Item -LiteralPath $toolPath -Destination $toolsDir -Force
        }
    }
}

if ($IncludeTestActivation) {
    $activation = Join-Path $DistDir "activation-test.act"
    if (Test-Path -LiteralPath $activation) {
        Copy-Item -LiteralPath $activation -Destination $relDir -Force
    }
}

if (-not (Test-Path -LiteralPath $ReleaseDir)) {
    New-Item -ItemType Directory -Path $ReleaseDir -Force | Out-Null
}
if (Test-Path -LiteralPath $zipFile) { Remove-Item -LiteralPath $zipFile -Force }

Add-Type -AssemblyName "System.IO.Compression.FileSystem"
[System.IO.Compression.ZipFile]::CreateFromDirectory($relDir, $zipFile)
Remove-Item -LiteralPath $relDir -Recurse -Force

$zipInfo = Get-Item -LiteralPath $zipFile
$zipSizeMB = [Math]::Round($zipInfo.Length / 1MB, 2)
Write-Host "Release created: $zipFile"
Write-Host "Size: $zipSizeMB MB"
Write-Host "Default package excludes internal tools and test activations."
