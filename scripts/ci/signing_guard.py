#!/usr/bin/env python3
"""Scan first-party Go for classical-only signing outside the hybrid package.

TODO(hybrid): set scripts/signing-guard-mode.txt to "enforce" when
crypto/hybrid implements hybrid signing. Until then the mode is "report".
"""

from __future__ import annotations

import re
import sys
from pathlib import Path

SKIP_DIRS = {".git", "vendor", "tools", "build", "testdata"}


def repo_root() -> Path:
    return Path(__file__).resolve().parents[2]


def load_lines(path: Path) -> list[str]:
    lines = []
    for raw in path.read_text(encoding="utf-8").splitlines():
        text = raw.strip()
        if not text or text.startswith("#"):
            continue
        lines.append(text)
    return lines


def load_mode(path: Path) -> str:
    modes = load_lines(path)
    if len(modes) != 1 or modes[0] not in {"report", "enforce"}:
        raise SystemExit(f"{path}: expected one mode, report or enforce")
    return modes[0]


def allowlist_prefixes(path: Path) -> tuple[str, ...]:
    prefixes = []
    for item in load_lines(path):
        prefixes.append(item.lstrip("./").rstrip("/") + "/")
    return tuple(prefixes)


def allowed(rel: str, prefixes: tuple[str, ...]) -> bool:
    rel = rel.lstrip("./")
    return any(rel == prefix.rstrip("/") or rel.startswith(prefix) for prefix in prefixes)


def scan(root: Path, patterns: list[re.Pattern[str]], prefixes: tuple[str, ...]) -> list[str]:
    findings = []
    for path in sorted(root.rglob("*.go")):
        if any(part in SKIP_DIRS for part in path.parts):
            continue
        if path.name.endswith("_test.go"):
            continue
        rel = path.relative_to(root).as_posix()
        if allowed(rel, prefixes):
            continue
        try:
            text = path.read_text(encoding="utf-8")
        except UnicodeError:
            continue
        for lineno, line in enumerate(text.splitlines(), 1):
            if any(pattern.search(line) for pattern in patterns):
                findings.append(f"{rel}:{lineno}: {line.strip()}")
    return findings


def main() -> int:
    root = repo_root()
    mode = load_mode(root / "scripts" / "signing-guard-mode.txt")
    prefixes = allowlist_prefixes(root / "scripts" / "signing-allowlist.txt")
    patterns = [re.compile(item) for item in load_lines(root / "scripts" / "classical-signing-patterns.txt")]
    findings = scan(root, patterns, prefixes)
    print(f"signing-guard: mode={mode}")
    if mode == "report":
        print("signing-guard: report mode is temporary; switch scripts/signing-guard-mode.txt to enforce")
    if not findings:
        print("signing-guard: no classical-only signing outside the allowlist")
        return 0
    print(f"signing-guard: {len(findings)} finding(s)")
    for item in findings:
        print(item)
    if mode == "enforce":
        print("signing-guard: enforce mode failed", file=sys.stderr)
        return 1
    print("signing-guard: report mode, not failing the build")
    return 0


if __name__ == "__main__":
    sys.exit(main())
