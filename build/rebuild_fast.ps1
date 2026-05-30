param(
    [int]$ActivationHours = 24,
    [string]$Customer = "Test User",
    [string]$MachineCode = "",
    [string]$KeyFile = "",
    [switch]$NoTestActivation
)

$ErrorActionPreference = "Stop"
$ProjectRoot = "E:\codex\etl_exe"
$BuildScript = Join-Path $ProjectRoot "build\build_exe.ps1"

Write-Host "==== Fast Rebuild ===="
Write-Host "Project: $ProjectRoot"

powershell -NoLogo -NonInteractive -NoProfile -File $BuildScript `
    -ActivationHours $ActivationHours `
    -Customer $Customer `
    -MachineCode $MachineCode `
    -KeyFile $KeyFile `
    -SkipNpmCi `
    -SkipTests `
    -SkipVendor `
    -NoClean `
    -NoTestActivation:$NoTestActivation

if ($LASTEXITCODE -ne 0) {
    exit $LASTEXITCODE
}

Write-Host "Fast rebuild complete."
