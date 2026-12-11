#!/usr/bin/env python3
"""Run a short fuzz smoke test for any Fuzz* targets in signing packages.

Signing packages are crypto/ and consensus/. If none of those packages
contain a Fuzz function, the job exits 0.

go test -fuzz accepts one target in one package. Each Fuzz function is
run on its own for 10 seconds.
"""

from __future__ import annotations

import re
import subprocess
import sys
from pathlib import Path

FUZZ_FUNC = re.compile(r"^func\s+(Fuzz[A-Za-z0-9_]+)\s*\(", re.MULTILINE)


def fuzz_targets(root: Path) -> list[tuple[str, str]]:
    """Return (package, FuzzName) pairs. One entry per Fuzz function."""
    found: list[tuple[str, str]] = []
    for base in ("crypto", "consensus"):
        start = root / base
        if not start.is_dir():
            continue
        for directory, dirnames, filenames in os_walk(start):
            # os.walk yields str on Python older than 3.12 even when top is a Path.
            directory = Path(directory)
            dirnames[:] = [name for name in dirnames if name not in {".git", "testdata"}]
            go_files = [name for name in filenames if name.endswith(".go")]
            if not go_files:
                continue
            blob = "\n".join((directory / name).read_text(encoding="utf-8", errors="replace") for name in go_files)
            names = FUZZ_FUNC.findall(blob)
            if not names:
                continue
            package = "./" + directory.relative_to(root).as_posix()
            for name in names:
                found.append((package, name))
    return found


def fuzz_commands(targets: list[tuple[str, str]]) -> list[list[str]]:
    """One go test invocation per target, not one invocation for the package."""
    return [["go", "test", f"-fuzz={name}", "-fuzztime=10s", package] for package, name in targets]


def os_walk(start: Path):
    import os
    return os.walk(start)


def main() -> int:
    root = Path(__file__).resolve().parents[2]
    targets = fuzz_targets(root)
    if not targets:
        print("fuzz-smoke: no Fuzz* targets in crypto/ or consensus/; nothing to run")
        return 0
    code = 0
    for command in fuzz_commands(targets):
        print("fuzz-smoke:", " ".join(command))
        completed = subprocess.run(command, cwd=root)
        if completed.returncode != 0:
            code = completed.returncode
    return code


if __name__ == "__main__":
    sys.exit(main())
