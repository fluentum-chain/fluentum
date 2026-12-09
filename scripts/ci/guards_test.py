#!/usr/bin/env python3
"""Unit tests for the CI guard scripts. They do not call GitHub."""

from __future__ import annotations

import re
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))

import locked_tests
import outside_contributor
import paths
import signing_guard
import workflow_safety
from crypto_review import decision as crypto_decision


class SigningGuardTest(unittest.TestCase):
    def test_hybrid_path_is_allowlisted(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            hybrid = root / "crypto" / "hybrid"
            hybrid.mkdir(parents=True)
            (hybrid / "sign.go").write_text("package hybrid\nfunc f() { ed25519.Sign(nil, nil) }\n", encoding="utf-8")
            other = root / "app"
            other.mkdir()
            (other / "wire.go").write_text("package app\nfunc f() { ed25519.Sign(nil, nil) }\n", encoding="utf-8")
            (other / "wire_test.go").write_text("package app\nfunc f() { ed25519.Sign(nil, nil) }\n", encoding="utf-8")
            patterns = [re.compile(r"ed25519\.Sign\(")]
            findings = signing_guard.scan(root, patterns, ("crypto/hybrid/",))
            self.assertEqual(findings, ["app/wire.go:2: func f() { ed25519.Sign(nil, nil) }"])

    def test_mode_file_is_enforce(self):
        mode = signing_guard.load_mode(signing_guard.repo_root() / "scripts" / "signing-guard-mode.txt")
        self.assertEqual(mode, "enforce")


class WorkflowSafetyTest(unittest.TestCase):
    def test_rejects_target_and_secrets(self):
        self.assertIn("uses pull_request_target", workflow_safety.problems("on:\n  pull_request_target:\n"))
        text = "on:\n  pull_request:\njobs:\n  a:\n    steps:\n      - run: echo ${{ secrets.TOKEN }}\n"
        self.assertIn("uses secrets.* in a pull_request workflow", workflow_safety.problems(text))

    def test_allows_pull_request_without_secrets(self):
        text = "on:\n  pull_request:\n    branches: [main]\njobs:\n  a:\n    steps:\n      - run: make test\n"
        self.assertEqual(workflow_safety.problems(text), [])


class LockedAndReviewTest(unittest.TestCase):
    def setUp(self):
        text = "\n".join(
            [
                "* @kellyadamtan",
                "/testdata/pq-vectors/ @kellyadamtan",
                "/crypto/ @kellyadamtan",
            ]
        )
        self.rules = locked_tests.parse_codeowners(text)

    def test_push_is_not_a_pull_request(self):
        status, _ = locked_tests.decision([], "someone", self.rules, set(), set(), False)
        self.assertEqual(status, "skip")

    def test_locked_edit_needs_owner_and_label_or_approval(self):
        files = [("modified", "testdata/pq-vectors/README.md")]
        status, _ = locked_tests.decision(files, "kellyadamtan", self.rules, set(), set(), True)
        self.assertEqual(status, "fail")
        status, _ = locked_tests.decision(files, "kellyadamtan", self.rules, {"locked-tests-ok"}, set(), True)
        self.assertEqual(status, "ok")
        status, _ = locked_tests.decision(files, "kellyadamtan", self.rules, set(), {"kellyadamtan"}, True)
        self.assertEqual(status, "ok")
        status, _ = locked_tests.decision(files, "outsider", self.rules, {"locked-tests-ok"}, {"kellyadamtan"}, True)
        self.assertEqual(status, "fail")

    def test_crypto_test_is_locked(self):
        self.assertTrue(paths.is_locked_test("crypto/sign/sign_test.go"))
        self.assertFalse(paths.is_locked_test("app/app_test.go"))

    def test_outside_contributor_needs_a_test(self):
        files = [("modified", "app/app.go")]
        status, _ = outside_contributor.decision(files, True, True)
        self.assertEqual(status, "fail")
        files.append(("added", "app/app_test.go"))
        status, _ = outside_contributor.decision(files, True, True)
        self.assertEqual(status, "ok")

    def test_docs_only_is_exempt(self):
        files = [("modified", "docs/CHECKS.md"), ("modified", "README.md")]
        status, _ = outside_contributor.decision(files, True, True)
        self.assertEqual(status, "ok")

    def test_member_is_not_outside(self):
        self.assertFalse(outside_contributor.is_outside(False, "MEMBER"))
        self.assertTrue(outside_contributor.is_outside(True, "MEMBER"))
        self.assertTrue(outside_contributor.is_outside(False, "CONTRIBUTOR"))

    def test_crypto_flag_does_not_fail(self):
        status, message = crypto_decision(["crypto/hybrid/README.md"], True)
        self.assertEqual(status, "flag")
        self.assertIn("CRYPTO_REVIEW=required", message)
        status, message = crypto_decision(["README.md"], True)
        self.assertEqual(status, "clear")


if __name__ == "__main__":
    unittest.main()
