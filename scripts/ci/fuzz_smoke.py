#!/usr/bin/env python3
"""Run a short fuzz smoke test for any Fuzz* targets in signing packages.

Signing packages are crypto/ and consensus/. If none of those packages
contain a Fuzz function yet, the job exits 0. The hybrid implementation
lands on another branch.
"""

from __future__ import annotations

import subprocess
import sys
from pathlib import Path


def packages_with_fuzz(root: Path) -> list[str]:
    found = []
    for base in ("crypto", "consensus"):
        start = root / base
        if not start.is_dir():
            continue
        for directory, dirnames, filenames in os_walk(start):
            dirnames[:] = [name for name in dirnames if name not in {".git", "testdata"}]
            go_files = [name for name in filenames if name.endswith(".go")]
            if not go_files:
                continue
            blob = "\n".join((directory / name).read_text(encoding="utf-8", errors="replace") for name in go_files)
            if "func Fuzz" not in blob:
                continue
            rel = directory.relative_to(root).as_posix()
            found.append("./" + rel)
    return found


def os_walk(start: Path):
    import os
    return os.walk(start)


def main() -> int:
    root = Path(__file__).resolve().parents[2]
    packages = packages_with_fuzz(root)
    if not packages:
        print("fuzz-smoke: no Fuzz* targets in crypto/ or consensus/; nothing to run")
        return 0
    command = ["go", "test", "-fuzz=Fuzz", "-fuzztime=10s", *packages]
    print("fuzz-smoke:", " ".join(command))
    completed = subprocess.run(command, cwd=root)
    return completed.returncode


if __name__ == "__main__":
    sys.exit(main())
