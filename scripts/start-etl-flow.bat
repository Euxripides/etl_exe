@echo off
powershell -NoLogo -NonInteractive -NoProfile -ExecutionPolicy Bypass -File "E:\codex\etl_exe\scripts\start-etl-flow.ps1" %*
