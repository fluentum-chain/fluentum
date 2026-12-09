#!/usr/bin/env python3
"""Fail a pull request that edits locked tests without the repository owner.

The trusted owner is fluentum-chain. A locked-path edit, rename, move, or
deletion passes without a second approval only when fluentum-chain is the
pull-request author, the event sender, and the head commit author, the head
commit is GitHub-verified, and the committer is fluentum-chain or GitHub's
web-flow account. The sender is checked on opened, reopened, synchronize,
and ready_for_review. Anyone else, including kellyadamtan, and any owner
commit that is not verified, needs an APPROVED review from fluentum-chain
whose commit id is the current head SHA. An approval of an older commit does
not count, and a later DISMISSED or CHANGES_REQUESTED review replaces it.
An empty author or sender fails closed. The locked-tests-ok label is not a
bypass. If the review list cannot be read, the job fails. The GitHub API is
read with the job token. This script does not write to the repository.
"""

from __future__ import annotations

import json
import os
import sys
import urllib.error
import urllib.request
from pathlib import Path

from paths import is_locked_test, norm

TRUSTED_OWNERS = frozenset({"fluentum-chain"})
# Commits created in the GitHub web UI are committed by this account.
GITHUB_COMMITTERS = frozenset({"web-flow", "github"})
DECISIVE_STATES = frozenset({"APPROVED", "CHANGES_REQUESTED", "DISMISSED"})
MAX_REVIEW_PAGES = 20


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


def _lower(value: str) -> str:
    return (value or "").strip().lower()


def change_is_trusted(
    author: str,
    pusher: str,
    commit_author: str,
    commit_committer: str,
    identity_readable: bool,
) -> bool:
    """True when author, sender, commit author, and committer are the owner.

    The GitHub web-flow committer is not treated as another person. A missing
    identity lookup is not trusted. Empty fields are not trusted.
    """
    if not identity_readable:
        return False
    people = [_lower(author), _lower(pusher), _lower(commit_author), _lower(commit_committer)]
    if not all(people):
        return False
    author_l, pusher_l, commit_author_l, committer = people
    if any(name not in TRUSTED_OWNERS for name in (author_l, pusher_l, commit_author_l)):
        return False
    if committer not in TRUSTED_OWNERS and committer not in GITHUB_COMMITTERS:
        return False
    return True


def review_login(review: dict) -> str:
    user = review.get("user") or {}
    if isinstance(user, dict) and user.get("login"):
        return _lower(user.get("login"))
    return _lower(review.get("login") or "")


def latest_decisive(reviews: list) -> dict[str, tuple[str, str]]:
    """Last APPROVED, CHANGES_REQUESTED, or DISMISSED review per login.

    COMMENT and PENDING reviews do not change that decision. The input order
    is the GitHub API order, oldest first.
    """
    latest: dict[str, tuple[str, str]] = {}
    for review in reviews or []:
        login = review_login(review)
        state = review.get("state") or ""
        commit_id = review.get("commit_id") or ""
        if login and state in DECISIVE_STATES:
            latest[login] = (state, commit_id)
    return latest


def trusted_approved_head(reviews: list, head_sha: str) -> bool:
    if not head_sha:
        return False
    latest = latest_decisive(reviews)
    for owner in TRUSTED_OWNERS:
        state, commit_id = latest.get(owner, ("", ""))
        if state == "APPROVED" and commit_id == head_sha:
            return True
    return False


def decision(
    files: list[tuple],
    author: str,
    is_pr: bool,
    head_sha: str = "",
    reviews: list | None = None,
    reviews_readable: bool = True,
    pusher: str = "",
    commit_author: str = "",
    commit_committer: str = "",
    identity_readable: bool = True,
    commit_verified: bool = False,
) -> tuple[str, str]:
    if not is_pr:
        return "skip", "locked-tests: not a pull request; the gate applies to pull requests"
    locked = []
    for item in files:
        if item and item[0] == "context":
            continue
        for name in names_in(item):
            if is_locked_test(norm(name)):
                locked.append(norm(name))
    if not locked:
        return "ok", "locked-tests: no locked test files in this pull request"
    if not _lower(author) or not _lower(pusher):
        return "fail", "locked-tests: pull request author or sender is empty; failing closed"
    if not reviews_readable:
        return "fail", "locked-tests: reviews could not be read; failing closed"
    if commit_verified and change_is_trusted(
        author, pusher, commit_author, commit_committer, identity_readable
    ):
        return (
            "ok",
            "locked-tests: fluentum-chain authored this verified change; "
            "a second approval is not required",
        )
    if trusted_approved_head(reviews or [], head_sha):
        return "ok", f"locked-tests: fluentum-chain approved {head_sha}"
    who = author or "unknown"
    return (
        "fail",
        "locked-tests: a locked path change from anyone other than fluentum-chain "
        "needs an APPROVED review by fluentum-chain on the current head SHA; "
        f"author={who}",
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


def gather_reviews(fetch_page, max_pages: int = MAX_REVIEW_PAGES) -> tuple[bool, list]:
    """Read every review page. A short page ends the list. A full final page fails closed."""
    reviews: list = []
    try:
        for page in range(1, max_pages + 1):
            batch = fetch_page(page)
            if not isinstance(batch, list):
                return False, []
            reviews.extend(batch)
            if len(batch) < 100:
                return True, reviews
        return False, []
    except (urllib.error.URLError, OSError, json.JSONDecodeError, KeyError, TypeError, ValueError):
        return False, []


def fetch_reviews(repo: str, number: str, token: str) -> tuple[bool, list]:
    """Return (readable, reviews). Unreadable results fail closed."""

    def fetch_page(page: int):
        url = (
            f"https://api.github.com/repos/{repo}/pulls/{number}/reviews"
            f"?per_page=100&page={page}"
        )
        return api_json(url, token)

    return gather_reviews(fetch_page)


def identity_from_commit(commit: dict) -> tuple[str, str, bool]:
    """Return (author login, committer login, verification.verified).

    verified is true only when commit.verification.verified is JSON true.
    A missing login is unknown, which is not trusted.
    """
    if not isinstance(commit, dict):
        return "unknown", "unknown", False
    author = ((commit.get("author") or {}).get("login")) or "unknown"
    committer = ((commit.get("committer") or {}).get("login")) or "unknown"
    verification = (commit.get("commit") or {}).get("verification") or {}
    verified = verification.get("verified") is True
    return author, committer, verified


def fetch_head_identity(repo: str, sha: str, token: str) -> tuple[bool, str, str, bool]:
    """Return (readable, author login, committer login, verified)."""
    if not sha:
        return False, "", "", False
    try:
        commit = api_json(f"https://api.github.com/repos/{repo}/commits/{sha}", token)
    except (urllib.error.URLError, OSError, json.JSONDecodeError, KeyError, TypeError, ValueError):
        return False, "", "", False
    author, committer, verified = identity_from_commit(commit)
    return True, author, committer, verified


def actor_from_event(payload: dict) -> tuple[str, str]:
    """Return (pull request author, event sender).

    The sender is the actor on opened, reopened, synchronize, and
    ready_for_review. It is not limited to synchronize.
    """
    pull = payload.get("pull_request") or {}
    author = ((pull.get("user") or {}).get("login")) or ""
    sender = ((payload.get("sender") or {}).get("login")) or ""
    return author, sender


def main() -> int:
    event = os.environ.get("GITHUB_EVENT_NAME", "")
    if event != "pull_request":
        status, message = decision([], "", False)
        print(message)
        return 0 if status == "skip" else 1
    payload_path = os.environ.get("GITHUB_EVENT_PATH", "")
    try:
        payload = json.loads(Path(payload_path).read_text(encoding="utf-8"))
        pull = payload["pull_request"]
        author, sender = actor_from_event(payload)
        token = os.environ["GITHUB_TOKEN"]
        repo = os.environ["GITHUB_REPOSITORY"]
        number = str(pull["number"])
        head_sha = (pull.get("head") or {}).get("sha") or ""
        files = pull_request_files(repo, number, token)
        reviews_readable, reviews = fetch_reviews(repo, number, token)
        identity_readable, commit_author, commit_committer, commit_verified = fetch_head_identity(
            repo, head_sha, token
        )
    except (OSError, json.JSONDecodeError, KeyError, TypeError, ValueError, urllib.error.URLError) as exc:
        print(f"locked-tests: could not read pull request data ({exc}); failing closed")
        return 1
    status, message = decision(
        files,
        author,
        True,
        head_sha=head_sha,
        reviews=reviews,
        reviews_readable=reviews_readable,
        pusher=sender,
        commit_author=commit_author,
        commit_committer=commit_committer,
        identity_readable=identity_readable,
        commit_verified=commit_verified,
    )
    print(message)
    return 0 if status == "ok" else 1


if __name__ == "__main__":
    sys.exit(main())
