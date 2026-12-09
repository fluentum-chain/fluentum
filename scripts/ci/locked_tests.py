#!/usr/bin/env python3
"""Fail a pull request that edits locked tests without a code-owner gate.

The human path is a pull request whose author is a code owner of every
locked file, plus either the label locked-tests-ok or an approving review
from a code owner. The GitHub API is read with the job token. This script
does not write to the repository.
"""

from __future__ import annotations

import json
import os
import sys
import urllib.request
from pathlib import Path

from paths import is_locked_test, norm

LABEL = "locked-tests-ok"


def parse_codeowners(text: str) -> list[tuple[str, list[str]]]:
    rules = []
    for raw in text.splitlines():
        line = raw.split("#", 1)[0].strip()
        if not line:
            continue
        parts = line.split()
        owners = [part[1:] for part in parts[1:] if part.startswith("@")]
        rules.append((parts[0], owners))
    return rules


def match_pattern(pattern: str, path: str) -> bool:
    rel = norm(path)
    pat = pattern.lstrip("/")
    if pat == "*":
        return True
    if pat.endswith("/"):
        prefix = pat
        return rel.startswith(prefix) or rel + "/" == prefix
    if "*" in pat:
        from fnmatch import fnmatch
        return fnmatch(rel, pat) or fnmatch(rel, pat.lstrip("/"))
    return rel == pat or rel.startswith(pat + "/")


def owners_for(path: str, rules: list[tuple[str, list[str]]]) -> list[str]:
    matched: list[str] = []
    for pattern, owners in rules:
        if match_pattern(pattern, path):
            matched = owners
    return matched


def entry_from_api(item: dict) -> tuple[str, str, str]:
    """Keep both names. A rename's previous_filename is the old path."""
    return (
        item.get("status", "modified"),
        item.get("filename") or "",
        item.get("previous_filename") or "",
    )


def names_in(item: tuple) -> list[str]:
    """Current path and, when present, the path before a rename."""
    names = []
    if len(item) > 1 and item[1]:
        names.append(item[1])
    if len(item) > 2 and item[2]:
        names.append(item[2])
    return names


def decision(
    files: list[tuple],
    author: str,
    rules: list[tuple[str, list[str]]],
    labels: set[str],
    approvers: set[str],
    is_pr: bool,
) -> tuple[str, str]:
    if not is_pr:
        return "skip", "locked-tests: not a pull request; the gate applies to pull requests"
    locked = []
    for item in files:
        if item and item[0] == "context":
            continue
        for name in names_in(item):
            if is_locked_test(name):
                locked.append(name)
    if not locked:
        return "ok", "locked-tests: no locked test files in this pull request"
    needed = set()
    for path in locked:
        owners = {owner.lower() for owner in owners_for(path, rules)}
        if not owners:
            return "fail", f"locked-tests: {path} has no code owner"
        needed.update(owners)
    author_ok = author.lower() in needed
    label_ok = LABEL in labels
    approval_ok = any(name.lower() in needed for name in approvers)
    if author_ok and (label_ok or approval_ok):
        how = "label" if label_ok else "approval"
        return "ok", f"locked-tests: code owner {author} passed via {how}"
    return (
        "fail",
        "locked-tests: edits require a code-owner author and "
        f"the {LABEL} label or a code-owner approval; author={author or 'unknown'}",
    )


def api_json(url: str, token: str):
    request = urllib.request.Request(
        url,
        headers={
            "Accept": "application/vnd.github+json",
            "Authorization": f"Bearer {token}",
            "X-GitHub-Api-Version": "2022-11-28",
            "User-Agent": "fluentum-locked-tests",
        },
    )
    with urllib.request.urlopen(request) as response:
        return json.load(response)


def pull_request_files(repo: str, number: str, token: str) -> list[tuple[str, str]]:
    files = []
    page = 1
    while True:
        url = f"https://api.github.com/repos/{repo}/pulls/{number}/files?per_page=100&page={page}"
        batch = api_json(url, token)
        if not batch:
            break
        for item in batch:
            files.append(entry_from_api(item))
        if len(batch) < 100:
            break
        page += 1
    return files


def approving_reviewers(repo: str, number: str, token: str) -> set[str]:
    url = f"https://api.github.com/repos/{repo}/pulls/{number}/reviews?per_page=100"
    reviews = api_json(url, token)
    latest: dict[str, str] = {}
    for review in reviews:
        user = (review.get("user") or {}).get("login")
        if user:
            latest[user] = review.get("state", "")
    return {user for user, state in latest.items() if state == "APPROVED"}


def main() -> int:
    root = Path(__file__).resolve().parents[2]
    rules = parse_codeowners((root / ".github" / "CODEOWNERS").read_text(encoding="utf-8"))
    event = os.environ.get("GITHUB_EVENT_NAME", "")
    if event != "pull_request":
        status, message = decision([], "", rules, set(), set(), False)
        print(message)
        return 0 if status == "skip" else 1
    payload_path = os.environ.get("GITHUB_EVENT_PATH", "")
    payload = json.loads(Path(payload_path).read_text(encoding="utf-8"))
    pull = payload["pull_request"]
    author = (pull.get("user") or {}).get("login", "")
    labels = {label.get("name", "") for label in pull.get("labels", [])}
    token = os.environ["GITHUB_TOKEN"]
    repo = os.environ["GITHUB_REPOSITORY"]
    number = str(pull["number"])
    files = pull_request_files(repo, number, token)
    approvers = approving_reviewers(repo, number, token)
    status, message = decision(files, author, rules, labels, approvers, True)
    print(message)
    return 0 if status == "ok" else 1


if __name__ == "__main__":
    sys.exit(main())
