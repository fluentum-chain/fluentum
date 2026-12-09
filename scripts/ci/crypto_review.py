#!/usr/bin/env python3
"""Flag pull requests that touch crypto, consensus, or key material.

This job does not fail the build. Review is enforced by CODEOWNERS plus
required reviews, which are repository settings. See docs/owner-steps.md.
"""

from __future__ import annotations

import os
import sys
from pathlib import Path

from paths import needs_crypto_review


def paths_in(files: list[tuple]) -> list[str]:
    """Current path and, when present, the path before a rename."""
    names = []
    for item in files:
        if len(item) > 1 and item[1]:
            names.append(item[1])
        if len(item) > 2 and item[2]:
            names.append(item[2])
    return names


def decision(files: list[str], is_pr: bool) -> tuple[str, str]:
    if not is_pr:
        return "skip", "crypto-review: not a pull request; no flag"
    flagged = [path for path in files if needs_crypto_review(path)]
    if not flagged:
        return "clear", "crypto-review: CRYPTO_REVIEW=not-required"
    listed = ", ".join(flagged)
    return "flag", f"crypto-review: CRYPTO_REVIEW=required paths={listed}"


def main() -> int:
    if os.environ.get("GITHUB_EVENT_NAME", "") != "pull_request":
        print(decision([], False)[1])
        return 0
    import json

    payload = json.loads(Path(os.environ["GITHUB_EVENT_PATH"]).read_text(encoding="utf-8"))
    pull = payload["pull_request"]
    from locked_tests import pull_request_files

    files = pull_request_files(
        os.environ["GITHUB_REPOSITORY"],
        str(pull["number"]),
        os.environ["GITHUB_TOKEN"],
    )
    _status, message = decision(paths_in(files), True)
    print(message)
    print("crypto-review: enforcement is CODEOWNERS plus a required review, an owner setting")
    return 0


if __name__ == "__main__":
    sys.exit(main())
