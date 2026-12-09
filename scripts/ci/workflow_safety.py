#!/usr/bin/env python3
"""Fail if a workflow uses pull_request_target or secrets in a PR workflow."""

from __future__ import annotations

import re
import sys
from pathlib import Path

TARGET = re.compile(r"(?m)^\s*pull_request_target\s*:")
PR = re.compile(r"(?m)^\s*pull_request\s*:")
SECRET = re.compile(r"secrets\.[A-Za-z_][A-Za-z0-9_]*")


def problems(text: str) -> list[str]:
    found = []
    if TARGET.search(text):
        found.append("uses pull_request_target")
    if PR.search(text) and SECRET.search(text):
        found.append("uses secrets.* in a pull_request workflow")
    return found


def scan(workflows: Path) -> list[str]:
    messages = []
    if not workflows.is_dir():
        return [f"missing workflow directory {workflows}"]
    files = sorted(workflows.glob("*.yml")) + sorted(workflows.glob("*.yaml"))
    if not files:
        return ["no workflow files"]
    for path in files:
        for problem in problems(path.read_text(encoding="utf-8")):
            messages.append(f"{path.as_posix()}: {problem}")
    return messages


def main() -> int:
    root = Path(__file__).resolve().parents[2]
    messages = scan(root / ".github" / "workflows")
    if messages:
        print("workflow-safety: failed")
        for message in messages:
            print(message)
        return 1
    print("workflow-safety: no pull_request_target and no secrets.* in pull_request workflows")
    return 0


if __name__ == "__main__":
    sys.exit(main())
