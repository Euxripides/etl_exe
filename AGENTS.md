# ETL Flow — Agent Guide

## Build & Run

All PowerShell scripts in `build/` assume `E:\codex\etl_exe` as project root (hardcoded; cannot run from other directories).

- **Full build** (clean install + test + vendor): `.\build\build_exe.ps1 [-ActivationHours N]`
- **Fast rebuild** (skip vendor/tests, reuses node_modules): `.\build\rebuild_fast.ps1`
- **Run after build**: `.\build\run_exe.ps1`
- **Manual backend build** (no frontend rebuild): `cd backend; go build -o "..\dist\etl-flow.exe" -ldflags="-s -w" .\cmd\etl-flow`
- **Single test package**: `cd backend; go test ./internal/flow/...`

The server listens on `127.0.0.1:15978` only. Health check: `GET /api/health`. All other API endpoints require a valid license.

## Architecture

**Monorepo** with two apps:
- `backend/` — Go 1.25 + Gin HTTP server (single binary, Windows amd64)
- `frontend/` — React 19 + Vite 8 + Ant Design 5 + @xyflow/react

Three `cmd/` entrypoints:
- `cmd/etl-flow` — main server (import, build flow graph, filter, export)
- `cmd/license-gen` — activation code generator (internal/server-side tool)
- `cmd/machine-code` — machine fingerprint viewer (debug tool)

**Frontend embedding**: Vite builds to `frontend/dist/`, which gets copied to `backend/internal/web/dist/` and embedded into the Go binary via `//go:embed`. At runtime, filesystem dist takes precedence (development mode), falling back to embedded dist (production mode).

## Data & State

- **No database.** All state is in-memory Go maps (sessions, flow sessions, mapping rules). Data is stored as files under `backend/data/`.
- Runtime config from `config/config.json` (relative to exe directory).
- License stored at `C:\ProgramData\ETLFlow\license.dat` (DPAPI-encrypted).

## Key Conventions

- **License middleware** (`LicenseRequired()`) calls `Status()` → `GenerateMachineID()` → `CollectHardwareInfo()` → external commands (wmic, getmac, reg). Machine ID is cached for 10 min; all commands have 10s timeout. If WMIC hangs, protected API endpoints become unresponsive.
- **Synchronous handlers**: All ETL work (file read, standardization, graph building) happens inline in the HTTP request goroutine. No background workers. Large files block the server. No read/write timeouts on `http.Server`.
- **Data re-read**: Every `/api/flow/build` and `/api/flow/edge-detail/imported` request re-reads all raw files from disk and re-standardizes every row. No caching of parsed rows between requests.
- **Session maps** (`sessions`, `flowSessions`) are unsynchronized plain maps — data race under concurrent access.

## Testing

Tests in `backend/internal/flow/` only. Run with: `go test ./internal/flow/...` or `go test -v ./internal/flow/...`.
Integration test (`userdata_test.go`) reads files from `../../testdata/`.

## Frontend Dev

```powershell
cd frontend
npm ci
npm run dev  # proxied to backend at 127.0.0.1:15978
```

## Release Packaging

`.\build\build_release.ps1` creates a ZIP with etl-flow.exe, tools, config, empty data dirs, and README.

## Service Startup Rules (AI Execution)

- **Never start long-running services in the foreground.** Do not run `etl-flow.exe`, `npm run dev`, `go run main.go`, or similar blocking commands directly.
- Do not use `Start-Process -NoNewWindow` for long-running services.
- Always start services in the background with stdout/stderr redirected to a log file.
- Startup commands must return control within 3–5 seconds.
- Service status is determined by PID, port listening, health check endpoint, or log tail — never by `Get-Content -Wait`/`tail -f`.
- Always stop the old process before restarting.
- All HTTP tests must set `TimeoutSec` (≤ 5s).

### Service Management Scripts

**CRITICAL: PowerShell.exe hangs forever when called by AI agents. The `start-etl-flow.ps1` script solves this by calling `Stop-Process -Id $PID` at the end to self-terminate. The agent may see a non-zero exit code — this is EXPECTED and means the script worked. The etl-flow service runs independently.**

| Action | Command |
|--------|---------|
| Build + Restart | `powershell -NoLogo -NonInteractive -NoProfile -File "E:\codex\etl_exe\scripts\rebuild-and-start.ps1"` |
| Start only | `powershell -NoLogo -NonInteractive -NoProfile -File "E:\codex\etl_exe\scripts\start-etl-flow.ps1"` |
| Stop | `powershell -NoLogo -NonInteractive -NoProfile -File "E:\codex\etl_exe\scripts\stop-etl-flow.ps1"` |
| Check | `cmd /c "powershell -NoLogo -NonInteractive -NoProfile -File E:\codex\etl_exe\scripts\check-etl-flow.ps1"` |

**Why Stop-Process self-terminate**: PowerShell.exe hangs forever when called by AI agent terminals. The start script calls `Stop-Process -Id $PID -Force` at the end to self-terminate. The agent may see an error/non-zero exit — this is EXPECTED, the etl-flow service started successfully and runs independently. For the `check` script, use `cmd /c` wrapper to guarantee exit.

## AI Context Build Rules

When AI tools (OpenCode, Mimo, Codex, Hermes) freeze during "Build · Big Pickle · OpenCode Zen · index" phases:

1. **Interrupt immediately** — press `Esc`. Do not wait for Big Pickle, Zen, index, or compression to finish.
2. **Confirm service is already running** — if `Health: {"status":"ok"}` was returned, do not restart.
3. **All commands must return within 10 seconds.** No long-running build, index, or scan operations.
4. **Avoid scanning large/target directories:**
   - Ignore scopes: `dist/`, `build/`, `release/`, `node_modules/`, `.git/`, `logs/`, `*.exe`, `*.dll`, `*.log`, `*.db`, `*.sqlite`, `*.csv`, `*.xlsx`, `*.xls`, `*.pdf`, images, video, audio files.
   - See `.opencodeignore` and `.mimoignore` in project root.
5. **Use `rg` for precise code search** — never `rg "" .` (empty pattern) or `Get-ChildItem -Recurse`.
6. **Log tail only** — `Get-Content <file> -Tail 80`. Never `-Wait`/`tail -f`.
7. **Session recovery**: when resuming a session with a healthy service, skip all startup and build steps — proceed directly to the task.
