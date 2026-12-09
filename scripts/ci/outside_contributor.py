#!/usr/bin/env python3
"""Require a test change when an outside contributor edits production Go.

Docs-only pull requests are exempt. Push events are not pull requests, so
the check passes and says so.
"""

from __future__ import annotations

import json
import os
import sys
from pathlib import Path

from paths import is_docs, is_production_go, is_test_go

INSIDE = {"OWNER", "MEMBER", "COLLABORATOR"}


def is_outside(is_fork: bool, association: str) -> bool:
    if is_fork:
        return True
    return association.upper() not in INSIDE


def decision(files: list[tuple], outside: bool, is_pr: bool) -> tuple[str, str]:
    if not is_pr:
        return "skip", "outside-contributor: not a pull request; the gate applies to pull requests"
    rows = [(item[0], item[1]) for item in files]
    if rows and all(is_docs(path) for _, path in rows):
        return "ok", "outside-contributor: docs-only pull request"
    if not outside:
        return "ok", "outside-contributor: author is a member, owner, or collaborator on this repo"
    production = [path for status, path in rows if status != "unchanged" and is_production_go(path)]
    tests = [path for status, path in rows if status in {"added", "modified", "renamed"} and is_test_go(path)]
    if production and not tests:
        return (
            "fail",
            "outside-contributor: production Go changed without adding or modifying a _test.go file",
        )
    return "ok", "outside-contributor: test requirement satisfied"


def main() -> int:
    if os.environ.get("GITHUB_EVENT_NAME", "") != "pull_request":
        print(decision([], False, False)[1])
        return 0
    payload = json.loads(Path(os.environ["GITHUB_EVENT_PATH"]).read_text(encoding="utf-8"))
    pull = payload["pull_request"]
    head = pull.get("head") or {}
    repo = head.get("repo") or {}
    fork = bool(repo.get("fork"))
    association = pull.get("author_association") or ""
    token = os.environ["GITHUB_TOKEN"]
    repository = os.environ["GITHUB_REPOSITORY"]
    number = str(pull["number"])
    from locked_tests import pull_request_files

    files = pull_request_files(repository, number, token)
    status, message = decision(files, is_outside(fork, association), True)
    print(message)
    return 0 if status == "ok" else 1


if __name__ == "__main__":
    sys.exit(main())
