param(
    [Parameter(Mandatory = $true)]
    [string]$MachineCode,
    [string]$Customer = "Customer",
    [int]$ActivationHours = 24,
    [string]$LicenseExpires = "2099-12-31T23:59:59+08:00",
    [string]$Out = "",
    [string]$KeyFile = ""
)

$ErrorActionPreference = "Stop"

$ProjectRoot = "E:\codex\etl_exe"
$ToolsDir = Join-Path $ProjectRoot "tools"
$LicenseGen = Join-Path $ToolsDir "license-gen.exe"
$BuildScript = Join-Path $ProjectRoot "build\build_exe.ps1"

if ($Out -eq "") {
    $stamp = Get-Date -Format "yyyyMMdd-HHmmss"
    $Out = Join-Path $ProjectRoot "dist\activation-$stamp.act"
}

if (-not (Test-Path -LiteralPath $LicenseGen)) {
    powershell -NoLogo -NonInteractive -NoProfile -File $BuildScript -SkipNpmCi -SkipTests -SkipVendor -NoClean -NoTestActivation
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
}

$args = @(
    "-mode", "activation",
    "-customer", $Customer,
    "-machine", $MachineCode.Trim(),
    "-valid-hours", $ActivationHours,
    "-license-expires", $LicenseExpires,
    "-out", $Out
)
if ($KeyFile) {
    $args += @("-key", $KeyFile)
}

& $LicenseGen @args
if ($LASTEXITCODE -ne 0) {
    exit $LASTEXITCODE
}

Write-Host "Activation file generated: $Out"
