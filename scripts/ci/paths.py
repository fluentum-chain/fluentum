"""Path rules shared by the review guard scripts."""

from __future__ import annotations

LOCKED_TEST_DIRS = ("tests/locked/", "testdata/pq-vectors/")
CRYPTO_PREFIXES = ("consensus/", "crypto/", "testdata/pq-vectors/")
KEY_MARKERS = ("signing", "privkey", "pubkey", "private_key", "consensus_key")


def norm(path: str) -> str:
    return path.replace("\\", "/").lstrip("./")


def is_locked_test(path: str) -> bool:
    rel = norm(path)
    if any(rel.startswith(prefix) for prefix in LOCKED_TEST_DIRS):
        return True
    if not rel.endswith("_test.go"):
        return False
    parts = rel.split("/")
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
