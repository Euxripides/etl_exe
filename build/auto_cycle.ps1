param(
    [int]$ActivationHours = 24,
    [string]$MachineCode = "",
    [switch]$SkipTests,
    [switch]$NoRelease,
    [switch]$IncludeTools,
    [switch]$Watch
)

$ErrorActionPreference = "Stop"

$ProjectRoot = "E:\codex\etl_exe"
$BuildScript = Join-Path $ProjectRoot "build\build_exe.ps1"
$ReleaseScript = Join-Path $ProjectRoot "build\build_release.ps1"
$DistDir = Join-Path $ProjectRoot "dist"
$ExePath = Join-Path $DistDir "etl-flow.exe"
$LogDir = Join-Path $DistDir "data\logs"

function Invoke-ScriptFile {
    param([string[]]$Args)
    & powershell @Args
    if ($LASTEXITCODE -ne 0) {
        throw "Command failed: powershell $($Args -join ' ')"
    }
}

function Stop-RunningServer {
    $procs = Get-Process -Name "etl-flow" -ErrorAction SilentlyContinue
    foreach ($proc in $procs) {
        Stop-Process -Id $proc.Id -Force
    }
}

function Test-BuiltExe {
    if (-not (Test-Path -LiteralPath $ExePath)) {
        throw "Missing exe: $ExePath"
    }
    New-Item -ItemType Directory -Path $LogDir -Force | Out-Null

    Stop-RunningServer
    $stdout = Join-Path $LogDir "auto-cycle-stdout.log"
    $stderr = Join-Path $LogDir "auto-cycle-stderr.log"
    $proc = Start-Process -FilePath $ExePath `
        -WorkingDirectory $DistDir `
        -WindowStyle Hidden `
        -PassThru `
        -RedirectStandardOutput $stdout `
        -RedirectStandardError $stderr

    try {
        $ok = $false
        for ($i = 0; $i -lt 5; $i++) {
            Start-Sleep -Seconds 1
            try {
                $resp = Invoke-WebRequest -Uri "http://127.0.0.1:15978/api/health" -TimeoutSec 5 -UseBasicParsing
                if ($resp.StatusCode -eq 200) {
                    $ok = $true
                    break
                }
            } catch {
            }
        }
        if (-not $ok) {
            throw "Health check failed for $ExePath"
        }
        Write-Host "Health check passed."
    } finally {
        if (-not $proc.HasExited) {
            Stop-Process -Id $proc.Id -Force
        }
    }
}

function Invoke-Cycle {
    Write-Host ""
    Write-Host "==== Auto Cycle Start: $(Get-Date -Format 'yyyy-MM-dd HH:mm:ss') ===="

    $buildArgs = @(
        "-NoLogo", "-NonInteractive", "-NoProfile", "-File", $BuildScript,
        "-ActivationHours", $ActivationHours,
        "-NoTestActivation"
    )
    if ($MachineCode) { $buildArgs += @("-MachineCode", $MachineCode) }
    if ($SkipTests) { $buildArgs += "-SkipTests" }
    Invoke-ScriptFile -Args $buildArgs

    Test-BuiltExe

    if (-not $NoRelease) {
        $releaseArgs = @(
            "-NoLogo", "-NonInteractive", "-NoProfile", "-File", $ReleaseScript,
            "-ActivationHours", $ActivationHours
        )
        if ($IncludeTools) { $releaseArgs += "-IncludeTools" }
        Invoke-ScriptFile -Args $releaseArgs
    }

    Write-Host "==== Auto Cycle Complete ===="
}

Invoke-Cycle

if ($Watch) {
    Write-Host ""
    Write-Host "Watch mode enabled. Press Ctrl+C to stop."

    $paths = @(
        (Join-Path $ProjectRoot "backend\cmd"),
        (Join-Path $ProjectRoot "backend\internal"),
        (Join-Path $ProjectRoot "backend\config"),
        (Join-Path $ProjectRoot "frontend\src")
    )

    $watchers = @()
    $eventNames = @()
    for ($i = 0; $i -lt $paths.Count; $i++) {
        $path = $paths[$i]
        if (-not (Test-Path -LiteralPath $path)) { continue }
        $watcher = New-Object System.IO.FileSystemWatcher
        $watcher.Path = $path
        $watcher.IncludeSubdirectories = $true
        $watcher.NotifyFilter = [System.IO.NotifyFilters]'FileName, LastWrite, DirectoryName'
        $watcher.EnableRaisingEvents = $true
        foreach ($eventName in @("Changed", "Created", "Deleted", "Renamed")) {
            $sourceId = "etl-flow.$i.$eventName"
            Register-ObjectEvent -InputObject $watcher -EventName $eventName -SourceIdentifier $sourceId | Out-Null
            $eventNames += $sourceId
        }
        $watchers += $watcher
    }

    try {
        while ($true) {
            $event = Wait-Event -Timeout 1
            if ($null -eq $event) { continue }
            Get-Event | Remove-Event
            Start-Sleep -Seconds 2
            try {
                Invoke-Cycle
            } catch {
                Write-Host "Cycle failed: $($_.Exception.Message)"
            }
        }
    } finally {
        foreach ($sourceId in $eventNames) {
            Unregister-Event -SourceIdentifier $sourceId -ErrorAction SilentlyContinue
        }
        foreach ($watcher in $watchers) {
            $watcher.Dispose()
        }
    }
}
