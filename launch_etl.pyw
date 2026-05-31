"""ETL Flow process launcher — completely detached from any terminal.

Uses DETACHED_PROCESS | CREATE_NEW_PROCESS_GROUP to escape ConPTY tracking.
Runs via pythonw.exe (no console), exits in <0.5s regardless of etl-flow.exe state.
"""
import subprocess
import os
import sys
import time

EXE = r"E:\codex\etl_exe\dist\etl-flow.exe"
LOG = r"E:\codex\etl_exe\dist\etl-flow.log"
EXE_DIR = os.path.dirname(EXE)


def main():
    # 1. Kill any existing instance
    subprocess.run(
        ["taskkill", "/f", "/im", "etl-flow.exe"],
        stdout=subprocess.DEVNULL,
        stderr=subprocess.DEVNULL,
        timeout=5,
    )
    time.sleep(0.5)

    # 2. Launch detached — NO console, NO terminal tracking
    with open(LOG, "a", encoding="utf-8", buffering=1) as log:
        log.write(f"\n=== Started at {time.strftime('%Y-%m-%d %H:%M:%S')} ===\n")
        log.flush()
        subprocess.Popen(
            [EXE],
            creationflags=subprocess.DETACHED_PROCESS
            | subprocess.CREATE_NEW_PROCESS_GROUP,  # 0x8 | 0x200 = 520
            stdout=log,
            stderr=subprocess.STDOUT,
            stdin=subprocess.DEVNULL,
            cwd=EXE_DIR,
            close_fds=True,
        )


if __name__ == "__main__":
    main()
