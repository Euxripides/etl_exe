@echo off
taskkill /f /im etl-flow.exe >nul 2>&1
start "" "E:\codex\etl_exe\dist\etl-flow.exe"
echo Started etl-flow.exe
