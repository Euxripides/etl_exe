# DuckDB Offline Runtime

Place the Windows amd64 DuckDB CLI here before building an analysis-ready offline package:

```text
tools/duckdb/duckdb.exe
```

The Go server stays `CGO_ENABLED=0`; it calls this local CLI for the DuckDB analysis plane.
If this file is missing, the app still starts and `/api/health` reports `analysis_plane.available=false`.
