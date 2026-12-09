"""Path rules shared by the review guard scripts."""

from __future__ import annotations

LOCKED_TEST_DIRS = ("tests/locked/", "testdata/pq-vectors/")
LOCKED_PATHS = ("build/forks/", "scripts/prepare-hybrid-fork.py")
CRYPTO_PREFIXES = ("consensus/", "crypto/", "testdata/pq-vectors/")
KEY_MARKERS = ("signing", "privkey", "pubkey", "private_key", "consensus_key")


def norm(path: str) -> str:
    """Normalise a repo path.

    Only a leading "./" prefix is removed, and it may repeat ("././a").
    ".github" and ".." are left intact. str.lstrip("./") is not used,
    because that strips every leading ".", "/" character.
    """
    rel = path.replace("\\", "/")
    while rel.startswith("./"):
        rel = rel[2:]
    return rel


def is_locked_path(path: str) -> bool:
    """Locked tests plus the committed fork trees and the script that checks them."""
    rel = norm(path)
    if is_locked_test(rel):
        return True
    return any(rel == item.rstrip("/") or rel.startswith(item) for item in LOCKED_PATHS)


def is_locked_test(path: str) -> bool:
    rel = norm(path)
    if any(rel.startswith(prefix) for prefix in LOCKED_TEST_DIRS):
        return True
    parts = rel.split("/")
    if "testdata" in parts:
        parent = parts[: parts.index("testdata")]
        if "crypto" in parent or "consensus" in parent:
            return True
    if not rel.endswith("_test.go"):
        return False
    return "consensus" in parts or "crypto" in parts


def is_docs(path: str) -> bool:
    rel = norm(path)
    if rel == "LICENSE" or rel.startswith("docs/"):
        return True
    return rel.endswith(".md")


def is_production_go(path: str) -> bool:
    rel = norm(path)
    return rel.endswith(".go") and not rel.endswith("_test.go")


def is_test_go(path: str) -> bool:
    return norm(path).endswith("_test.go")


def needs_crypto_review(path: str) -> bool:
    rel = norm(path)
    if any(rel.startswith(prefix) for prefix in CRYPTO_PREFIXES):
        return True
    lowered = rel.lower()
    return any(marker in lowered for marker in KEY_MARKERS)
