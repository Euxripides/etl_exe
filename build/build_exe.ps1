param(
    [int]$ActivationHours = 24,
    [string]$Customer = "Test User",
    [string]$MachineCode = "",
    [string]$KeyFile = "",
    [switch]$SkipNpmCi,
    [switch]$SkipTests,
    [switch]$SkipVendor,
    [switch]$NoClean,
    [switch]$NoTestActivation
)

$ErrorActionPreference = "Stop"

$ProjectRoot = "E:\codex\etl_exe"
$BackendDir = Join-Path $ProjectRoot "backend"
$FrontendDir = Join-Path $ProjectRoot "frontend"
$DistDir = Join-Path $ProjectRoot "dist"
$ToolsDir = Join-Path $ProjectRoot "tools"
$SecretsDir = Join-Path $ProjectRoot "secrets"
$KeyBase = Join-Path $SecretsDir "ed25519_key"
$WebEmbedDir = Join-Path $BackendDir "internal\web\dist"

function Invoke-Step {
    param(
        [string]$Name,
        [scriptblock]$Block
    )
    Write-Host ""
    Write-Host "== $Name =="
    & $Block
}

function Require-Path {
    param([string]$Path)
    if (-not (Test-Path -LiteralPath $Path)) {
        throw "Missing required path: $Path"
    }
}

function Read-PublicKeyHex {
    $candidates = @()
    if ($KeyFile) {
        if ($KeyFile.EndsWith(".priv")) {
            $candidates += ($KeyFile.Substring(0, $KeyFile.Length - 5) + ".pub")
        } else {
            $candidates += ($KeyFile + ".pub")
        }
    }
    $candidates += (Join-Path $SecretsDir "ed25519_key.pub")

    foreach ($path in $candidates) {
        if (Test-Path -LiteralPath $path) {
            $value = (Get-Content -LiteralPath $path -Raw).Trim()
            if ($value -match '^[0-9a-fA-F]{64}$') {
                return $value.ToLowerInvariant()
            }
            throw "Invalid public key hex in $path"
        }
    }
    throw "Missing public key. Run license-gen genkey or let this script generate secrets\ed25519_key.*"
}

function Get-PrivateKeyPath {
    if ($KeyFile) {
        if ($KeyFile.EndsWith(".priv")) { return $KeyFile }
        return ($KeyFile + ".priv")
    }
    return (Join-Path $SecretsDir "ed25519_key.priv")
}

Write-Host "==== ETL Flow Build Start ===="
Write-Host "Project: $ProjectRoot"
Write-Host "Activation hours: $ActivationHours"

Set-Location $ProjectRoot
Require-Path $BackendDir
Require-Path $FrontendDir

Invoke-Step "Check toolchain" {
    go version
    node -v
    npm -v
}

Invoke-Step "Prepare directories" {
    if (-not $NoClean) {
        if (Test-Path -LiteralPath $DistDir) { Remove-Item -LiteralPath $DistDir -Recurse -Force }
        if (Test-Path -LiteralPath $WebEmbedDir) { Remove-Item -LiteralPath $WebEmbedDir -Recurse -Force }
    }
    New-Item -ItemType Directory -Path $DistDir -Force | Out-Null
    New-Item -ItemType Directory -Path $ToolsDir -Force | Out-Null
    New-Item -ItemType Directory -Path $SecretsDir -Force | Out-Null
    New-Item -ItemType Directory -Path $WebEmbedDir -Force | Out-Null
}

Invoke-Step "Install frontend packages" {
    Set-Location $FrontendDir
    if ($SkipNpmCi -and (Test-Path -LiteralPath (Join-Path $FrontendDir "node_modules"))) {
        Write-Host "Skip npm ci; node_modules already exists."
    } else {
        npm ci
    }
}

Invoke-Step "Build frontend assets" {
    Set-Location $FrontendDir
    npm run build
    Copy-Item -Path (Join-Path $FrontendDir "dist\*") -Destination $WebEmbedDir -Recurse -Force
}

Invoke-Step "Prepare Go vendor cache" {
    Set-Location $BackendDir
    if ($SkipVendor -and (Test-Path -LiteralPath (Join-Path $BackendDir "vendor"))) {
        Write-Host "Skip go mod vendor; backend/vendor already exists."
    } else {
        go mod tidy
        go mod vendor
    }
}

Invoke-Step "Ensure license keys" {
    Set-Location $BackendDir
    $privateKey = Get-PrivateKeyPath
    $publicKey = $privateKey.Substring(0, $privateKey.Length - 5) + ".pub"
    if ((Test-Path -LiteralPath $privateKey) -and (Test-Path -LiteralPath $publicKey)) {
        Write-Host "Using existing license key pair: $privateKey"
    } else {
        Write-Host "Generating license key pair: $KeyBase"
        go run -mod=vendor .\cmd\license-gen -mode genkey -key $KeyBase
    }
}

$PublicKeyHex = Read-PublicKeyHex
$LdFlags = "-s -w -X etl-flow/internal/license.publicKeyHex=$PublicKeyHex"

if (-not $SkipTests) {
    Invoke-Step "Run backend tests" {
        Set-Location $BackendDir
        go test -mod=vendor ./internal/...
    }
}

Invoke-Step "Build Windows executables" {
    Set-Location $BackendDir
    $env:GOOS = "windows"
    $env:GOARCH = "amd64"
    go build -mod=vendor -trimpath -ldflags="$LdFlags" -o (Join-Path $DistDir "etl-flow.exe") .\cmd\etl-flow
    go build -mod=vendor -trimpath -ldflags="$LdFlags" -o (Join-Path $ToolsDir "license-gen.exe") .\cmd\license-gen
    go build -mod=vendor -trimpath -ldflags="$LdFlags" -o (Join-Path $ToolsDir "license-tool.exe") .\cmd\license-tool
    go build -mod=vendor -trimpath -ldflags="$LdFlags" -o (Join-Path $ToolsDir "machine-code.exe") .\cmd\machine-code
}

Invoke-Step "Copy runtime files" {
    $ConfigDir = Join-Path $DistDir "config"
    New-Item -ItemType Directory -Path $ConfigDir -Force | Out-Null
    Copy-Item -LiteralPath (Join-Path $BackendDir "config\config.json") -Destination $ConfigDir -Force
    $DuckDBSource = Join-Path $ToolsDir "duckdb"
    if (Test-Path -LiteralPath (Join-Path $DuckDBSource "duckdb.exe")) {
        $DuckDBDest = Join-Path $DistDir "tools\duckdb"
        New-Item -ItemType Directory -Path $DuckDBDest -Force | Out-Null
        Copy-Item -LiteralPath (Join-Path $DuckDBSource "duckdb.exe") -Destination $DuckDBDest -Force
    } else {
        Write-Host "DuckDB CLI not found at tools\duckdb\duckdb.exe; analysis plane will report unavailable until bundled."
    }
    foreach ($dir in @("logs", "outputs", "rule_samples", "uploads")) {
        New-Item -ItemType Directory -Path (Join-Path (Join-Path $DistDir "data") $dir) -Force | Out-Null
    }
}

if (-not $NoTestActivation -and $MachineCode.Trim() -ne "") {
    Invoke-Step "Generate machine-bound test activation" {
        $LicenseGen = Join-Path $ToolsDir "license-gen.exe"
        $TestActivation = Join-Path $DistDir "activation-test.act"
        & $LicenseGen `
            -mode activation `
            -customer $Customer `
            -activation-id ("ACT-TEST-" + (Get-Date -Format "yyyyMMddHHmmss")) `
            -machine $MachineCode.Trim() `
            -valid-hours $ActivationHours `
            -license-expires "2099-12-31T23:59:59+08:00" `
            -key (Get-PrivateKeyPath) `
            -out $TestActivation
    }
} elseif (-not $NoTestActivation) {
    Write-Host ""
    Write-Host "Skip test activation: pass -MachineCode to generate a machine-bound activation file."
}

Set-Location $ProjectRoot

$ExePath = Join-Path $DistDir "etl-flow.exe"
Require-Path $ExePath

$SizeMB = [Math]::Round((Get-Item -LiteralPath $ExePath).Length / 1MB, 2)
$BuildTime = Get-Date -Format "yyyy-MM-dd HH:mm:ss"

Write-Host ""
Write-Host "==== Build Complete ===="
Write-Host "Time: $BuildTime"
Write-Host "Exe: $ExePath"
Write-Host "Size: $SizeMB MB"
Write-Host "Tools: $ToolsDir"
Write-Host "Public key: $PublicKeyHex"
Write-Host "Offline runtime files are staged in: $DistDir"
