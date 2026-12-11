#!/usr/bin/env python3
"""Unit tests for the CI guard scripts. They do not call GitHub."""

from __future__ import annotations

import re
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))

import fuzz_smoke
import locked_tests
import outside_contributor
import paths
import signing_guard
import workflow_safety
import crypto_review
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
        self.assertIn("uses the secrets context in an untrusted workflow", workflow_safety.problems(text))

    def test_inline_pull_request_target(self):
        self.assertIn("uses pull_request_target", workflow_safety.problems("on: pull_request_target\njobs: {}\n"))

    def test_list_includes_pull_request_target(self):
        text = "on: [push, pull_request_target]\njobs: {}\n"
        self.assertIn("uses pull_request_target", workflow_safety.problems(text))

    def test_list_pull_request_with_secrets(self):
        text = "on: [pull_request]\njobs:\n  a:\n    steps:\n      - run: echo ${{ secrets.TOKEN }}\n"
        self.assertIn("uses the secrets context in an untrusted workflow", workflow_safety.problems(text))

    def test_string_pull_request_with_secrets(self):
        text = "on: pull_request\njobs:\n  a:\n    run: echo ${{ secrets.DEPLOY }}\n"
        self.assertIn("uses the secrets context in an untrusted workflow", workflow_safety.problems(text))

    def test_bracket_and_tojson_secrets(self):
        forms = [
            "on: [pull_request]\njobs:\n  a:\n    run: echo ${{ secrets['TOKEN'] }}\n",
            'on: [pull_request]\njobs:\n  a:\n    run: echo ${{ secrets["TOKEN"] }}\n',
            "on: pull_request\njobs:\n  a:\n    run: echo ${{ toJSON(secrets) }}\n",
            "on:\n  pull_request_review:\njobs:\n  a:\n    run: echo ${{ secrets.TOKEN }}\n",
            "on: [pull_request_review_comment]\njobs:\n  a:\n    run: echo ${{ secrets[format('X')] }}\n",
            "on:\n  issue_comment:\n    types: [created]\njobs:\n  a:\n    run: echo ${{ secrets.TOKEN }}\n",
        ]
        for text in forms:
            with self.subTest(text=text.split("\n", 1)[0]):
                self.assertIn(
                    "uses the secrets context in an untrusted workflow",
                    workflow_safety.problems(text),
                )

    def test_job_id_named_secrets_is_not_the_context(self):
        text = "on: pull_request\njobs:\n  secrets:\n    runs-on: ubuntu-latest\n    steps:\n      - run: make secrets\n"
        self.assertEqual(workflow_safety.problems(text), [])

    def test_secrets_token_inside_expression(self):
        forms = [
            "on: pull_request\njobs:\n  a:\n    run: echo ${{ join(secrets.*, ',') }}\n",
            "on: pull_request\njobs:\n  a:\n    run: echo ${{ format('{0}', secrets.X) }}\n",
            "on: pull_request\njobs:\n  a:\n    run: echo ${{ !secrets }}\n",
        ]
        for text in forms:
            with self.subTest(text=text):
                self.assertIn(
                    "uses the secrets context in an untrusted workflow",
                    workflow_safety.problems(text),
                )
        property_name = (
            "on: pull_request\njobs:\n  a:\n    run: echo ${{ steps.secrets.outputs.value }}\n"
        )
        self.assertEqual(workflow_safety.problems(property_name), [])

    def test_job_secrets_inherit_on_untrusted_event(self):
        inherit = "on: pull_request\njobs:\n  a:\n    secrets: inherit\n    runs-on: ubuntu-latest\n"
        self.assertIn("passes job secrets in an untrusted workflow", workflow_safety.problems(inherit))
        mapped = (
            "on:\n  pull_request_review:\njobs:\n  a:\n    secrets:\n      TOKEN: ${{ secrets.TOKEN }}\n"
        )
        problems = workflow_safety.problems(mapped)
        self.assertIn("passes job secrets in an untrusted workflow", problems)
        self.assertIn("uses the secrets context in an untrusted workflow", problems)
        push = "on: push\njobs:\n  a:\n    secrets: inherit\n"
        self.assertEqual(workflow_safety.problems(push), [])

    def test_workflow_run_mapping_and_inline(self):
        self.assertIn("uses workflow_run", workflow_safety.problems("on:\n  workflow_run:\n    workflows: [ci]\n"))
        self.assertIn("uses workflow_run", workflow_safety.problems("on: workflow_run\n"))

    def test_push_only_secrets_are_not_a_pull_request_workflow(self):
        text = "on: push\njobs:\n  a:\n    run: echo ${{ secrets.TOKEN }}\n"
        self.assertEqual(workflow_safety.problems(text), [])

    def test_allows_pull_request_without_secrets(self):
        text = "on:\n  pull_request:\n    branches: [main]\njobs:\n  a:\n    steps:\n      - run: make test\n"
        self.assertEqual(workflow_safety.problems(text), [])

    def test_checked_in_workflows_are_safe(self):
        root = Path(__file__).resolve().parents[2]
        self.assertEqual(workflow_safety.scan(root / ".github" / "workflows"), [])


def _review(login: str, state: str, commit_id: str) -> dict:
    return {"user": {"login": login}, "state": state, "commit_id": commit_id}


def _verified_owner(**overrides):
    """Identity of a GitHub-verified fluentum-chain commit."""
    fields = {
        "pusher": "fluentum-chain",
        "commit_author": "fluentum-chain",
        "commit_committer": "fluentum-chain",
        "commit_verified": True,
    }
    fields.update(overrides)
    return fields


class LockedAndReviewTest(unittest.TestCase):
    def test_push_is_not_a_pull_request(self):
        status, _ = locked_tests.decision([], "someone", False)
        self.assertEqual(status, "skip")

    def test_kelly_locked_edit_needs_fluentum_chain_on_the_head(self):
        files = [("modified", "testdata/pq-vectors/README.md")]
        head = "abc123"
        old = "def456"
        status, _ = locked_tests.decision(files, "kellyadamtan", True, pusher="kellyadamtan")
        self.assertEqual(status, "fail")
        status, _ = locked_tests.decision(
            files,
            "kellyadamtan",
            True,
            head_sha=head,
            reviews=[_review("fluentum-chain", "APPROVED", old)],
            pusher="kellyadamtan",
        )
        self.assertEqual(status, "fail")
        status, message = locked_tests.decision(
            files,
            "kellyadamtan",
            True,
            head_sha=head,
            reviews=[_review("fluentum-chain", "APPROVED", head)],
            pusher="kellyadamtan",
        )
        self.assertEqual(status, "ok")
        self.assertIn(head, message)
        status, message = locked_tests.decision(files, "kellyadamtan", True, reviews_readable=False, pusher="kellyadamtan")
        self.assertEqual(status, "fail")
        self.assertIn("could not be read", message)
        status, _ = locked_tests.decision(
            files,
            "kellyadamtan",
            True,
            head_sha=head,
            reviews=[_review("kellyadamtan", "APPROVED", head)],
            pusher="kellyadamtan",
        )
        self.assertEqual(status, "fail")

    def test_pusher_and_commit_author_must_also_be_the_owner(self):
        files = [("modified", "crypto/sign/sign_test.go")]
        head = "abc123"
        status, _ = locked_tests.decision(
            files, "fluentum-chain", True, head_sha=head, pusher="kellyadamtan"
        )
        self.assertEqual(status, "fail")
        status, _ = locked_tests.decision(
            files,
            "fluentum-chain",
            True,
            head_sha=head,
            commit_author="fluentum-chain",
            commit_committer="kellyadamtan",
        )
        self.assertEqual(status, "fail")
        status, _ = locked_tests.decision(
            files,
            "fluentum-chain",
            True,
            **_verified_owner(commit_committer="web-flow"),
        )
        self.assertEqual(status, "ok")
        status, _ = locked_tests.decision(
            files, "fluentum-chain", True, identity_readable=False, pusher="fluentum-chain"
        )
        self.assertEqual(status, "fail")
        status, _ = locked_tests.decision(
            files, "fluentum-chain", True, reviews_readable=False, pusher="fluentum-chain"
        )
        self.assertEqual(status, "fail")

    def test_forged_owner_on_opened_and_reopened(self):
        files = [("modified", "testdata/pq-vectors/README.md")]
        for action in ("opened", "reopened", "synchronize", "ready_for_review"):
            payload = {
                "action": action,
                "sender": {"login": "kellyadamtan"},
                "pull_request": {"user": {"login": "fluentum-chain"}, "head": {"sha": "abc123"}},
            }
            author, sender = locked_tests.actor_from_event(payload)
            status, _ = locked_tests.decision(
                files,
                author,
                True,
                head_sha="abc123",
                pusher=sender,
                commit_author="fluentum-chain",
                commit_committer="fluentum-chain",
                commit_verified=True,
            )
            self.assertEqual(status, "fail", action)

    def test_unverified_owner_commit_needs_head_approval(self):
        files = [("modified", "crypto/sign/sign_test.go")]
        head = "abc123"
        unsigned = {
            "author": {"login": "fluentum-chain"},
            "committer": {"login": "fluentum-chain"},
            "commit": {"verification": {"verified": False, "reason": "unsigned"}},
        }
        author, committer, verified = locked_tests.identity_from_commit(unsigned)
        self.assertFalse(verified)
        status, _ = locked_tests.decision(
            files,
            "fluentum-chain",
            True,
            head_sha=head,
            pusher="fluentum-chain",
            commit_author=author,
            commit_committer=committer,
            commit_verified=verified,
        )
        self.assertEqual(status, "fail")
        status, _ = locked_tests.decision(
            files,
            "fluentum-chain",
            True,
            head_sha=head,
            pusher="fluentum-chain",
            commit_author=author,
            commit_committer=committer,
            commit_verified=verified,
            reviews=[_review("fluentum-chain", "APPROVED", head)],
        )
        self.assertEqual(status, "ok")

    def test_verified_owner_commit_passes(self):
        files = [("modified", "crypto/sign/sign_test.go")]
        signed = {
            "author": {"login": "fluentum-chain"},
            "committer": {"login": "web-flow"},
            "commit": {"verification": {"verified": True, "reason": "valid"}},
        }
        author, committer, verified = locked_tests.identity_from_commit(signed)
        self.assertTrue(verified)
        status, message = locked_tests.decision(
            files,
            "fluentum-chain",
            True,
            head_sha="abc123",
            pusher="fluentum-chain",
            commit_author=author,
            commit_committer=committer,
            commit_verified=verified,
        )
        self.assertEqual(status, "ok")
        self.assertIn("second approval is not required", message)
        missing = locked_tests.identity_from_commit({"author": {"login": "fluentum-chain"}})
        self.assertFalse(missing[2])

    def test_empty_author_or_sender_fails(self):
        files = [("modified", "tests/locked/keep_test.go")]
        head = "abc123"
        approved = [_review("fluentum-chain", "APPROVED", head)]
        status, message = locked_tests.decision(
            files, "", True, head_sha=head, pusher="fluentum-chain", reviews=approved, **{
                "commit_author": "fluentum-chain",
                "commit_verified": True,
            }
        )
        self.assertEqual(status, "fail")
        self.assertIn("author or sender is empty", message)
        status, _ = locked_tests.decision(
            files,
            "fluentum-chain",
            True,
            head_sha=head,
            pusher="",
            reviews=approved,
            commit_verified=True,
            commit_author="fluentum-chain",
        )
        self.assertEqual(status, "fail")

    def test_dismissed_or_changes_requested_overrides_approval(self):
        files = [("modified", "crypto/sign/sign_test.go")]
        head = "abc123"
        for later in ("DISMISSED", "CHANGES_REQUESTED"):
            reviews = [
                _review("fluentum-chain", "APPROVED", head),
                _review("fluentum-chain", later, head),
            ]
            status, _ = locked_tests.decision(
                files, "kellyadamtan", True, head_sha=head, reviews=reviews, pusher="kellyadamtan"
            )
            self.assertEqual(status, "fail", later)

    def test_commented_review_is_not_decisive(self):
        files = [("modified", "crypto/sign/sign_test.go")]
        head = "abc123"
        only_comment = [_review("fluentum-chain", "COMMENTED", head)]
        status, _ = locked_tests.decision(
            files, "kellyadamtan", True, head_sha=head, reviews=only_comment, pusher="kellyadamtan"
        )
        self.assertEqual(status, "fail")
        comment_after_approval = [
            _review("fluentum-chain", "APPROVED", head),
            _review("fluentum-chain", "COMMENTED", "later"),
        ]
        status, _ = locked_tests.decision(
            files,
            "kellyadamtan",
            True,
            head_sha=head,
            reviews=comment_after_approval,
            pusher="kellyadamtan",
        )
        self.assertEqual(status, "ok")

    def test_review_pagination_reads_every_page(self):
        head = "abc123"
        page_one = [{"user": {"login": "someone"}, "state": "COMMENTED", "commit_id": "old"}] * 100
        page_two = [_review("fluentum-chain", "APPROVED", head)]

        def fetch_page(page):
            if page == 1:
                return page_one
            if page == 2:
                return page_two
            return []

        readable, reviews = locked_tests.gather_reviews(fetch_page)
        self.assertTrue(readable)
        self.assertEqual(len(reviews), 101)
        status, _ = locked_tests.decision(
            [("modified", "crypto/sign/sign_test.go")],
            "kellyadamtan",
            True,
            head_sha=head,
            reviews=reviews,
            pusher="kellyadamtan",
        )
        self.assertEqual(status, "ok")

        def always_full(page):
            return page_one

        readable, _ = locked_tests.gather_reviews(always_full, max_pages=2)
        self.assertFalse(readable)

    def test_login_case_is_ignored(self):
        files = [("modified", "crypto/sign/sign_test.go")]
        head = "abc123"
        status, _ = locked_tests.decision(
            files,
            "Fluentum-Chain",
            True,
            head_sha=head,
            **_verified_owner(pusher="FLUENTUM-CHAIN", commit_author="Fluentum-Chain"),
        )
        self.assertEqual(status, "ok")
        status, _ = locked_tests.decision(
            files,
            "kellyadamtan",
            True,
            head_sha=head,
            pusher="KellyAdamTan",
            reviews=[_review("Fluentum-Chain", "APPROVED", head)],
        )
        self.assertEqual(status, "ok")

    def test_crypto_test_is_locked(self):
        self.assertTrue(paths.is_locked_test("crypto/sign/sign_test.go"))
        self.assertFalse(paths.is_locked_test("app/app_test.go"))

    def test_rename_and_move_out_of_a_locked_path(self):
        moved = [("renamed", "app/moved_test.go", "crypto/sign/sign_test.go")]
        status, _ = locked_tests.decision(moved, "outsider", True)
        self.assertEqual(status, "fail")
        vectors = [("renamed", "notes/readme.md", "testdata/pq-vectors/README.md")]
        status, _ = locked_tests.decision(vectors, "outsider", True)
        self.assertEqual(status, "fail")
        removed = [("removed", "tests/locked/keep_test.go", "")]
        status, _ = locked_tests.decision(removed, "outsider", True)
        self.assertEqual(status, "fail")
        status, _ = locked_tests.decision(moved, "kellyadamtan", True)
        self.assertEqual(status, "fail")
        status, _ = locked_tests.decision(moved, "fluentum-chain", True, **_verified_owner())
        self.assertEqual(status, "ok")
        plain = [("renamed", "app/b_test.go", "app/a_test.go")]
        status, _ = locked_tests.decision(plain, "outsider", True)
        self.assertEqual(status, "ok")

    def test_api_rename_keeps_previous_filename(self):
        entry = locked_tests.entry_from_api(
            {
                "status": "renamed",
                "filename": "app/moved.go",
                "previous_filename": "crypto/sign/testdata/vector.json",
            }
        )
        self.assertEqual(entry[2], "crypto/sign/testdata/vector.json")
        status, _ = locked_tests.decision([entry], "outsider", True)
        self.assertEqual(status, "fail")

    def test_norm_strips_only_a_dot_slash_prefix(self):
        self.assertEqual(paths.norm("./crypto/sign/sign_test.go"), "crypto/sign/sign_test.go")
        self.assertEqual(paths.norm("././testdata/pq-vectors/a"), "testdata/pq-vectors/a")
        self.assertEqual(paths.norm(".github/CODEOWNERS"), ".github/CODEOWNERS")
        self.assertEqual(paths.norm("../crypto/a_test.go"), "../crypto/a_test.go")
        self.assertTrue(paths.is_locked_test("./crypto/sign/sign_test.go"))
        self.assertTrue(paths.is_locked_test("crypto/sign/testdata/vector.json"))
        self.assertTrue(paths.is_locked_test("consensus/types/testdata/case.bin"))
        self.assertFalse(paths.is_locked_test("app/testdata/foo.json"))
        self.assertFalse(paths.is_locked_test(".github/workflows/ci.yml"))
        self.assertTrue(paths.is_locked_path("build/forks/cometbft/go.mod"))
        self.assertTrue(paths.is_locked_path("scripts/prepare-hybrid-fork.py"))
        self.assertFalse(paths.is_locked_path("scripts/localnet.sh"))

    def test_fuzz_targets_accept_string_dirpaths(self):
        real = fuzz_smoke.os_walk

        def walk(start):
            for directory, dirnames, filenames in real(start):
                yield str(directory), dirnames, filenames

        fuzz_smoke.os_walk = walk
        try:
            targets = fuzz_smoke.fuzz_targets(Path(__file__).resolve().parents[2])
        finally:
            fuzz_smoke.os_walk = real
        names = {name for _, name in targets}
        self.assertIn("FuzzParse", names)
        self.assertIn("FuzzVerify", names)

    def test_fuzz_commands_are_one_target_each(self):
        commands = fuzz_smoke.fuzz_commands(
            [("./crypto/sign", "FuzzParse"), ("./crypto/sign", "FuzzVerify")]
        )
        self.assertEqual(
            commands,
            [
                ["go", "test", "-fuzz=FuzzParse", "-fuzztime=10s", "./crypto/sign"],
                ["go", "test", "-fuzz=FuzzVerify", "-fuzztime=10s", "./crypto/sign"],
            ],
        )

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

    def test_crypto_review_reads_a_renamed_tuple(self):
        files = [("renamed", "app/moved.go", "crypto/sign/sign_test.go")]
        status, message = crypto_decision(crypto_review.paths_in(files), True)
        self.assertEqual(status, "flag")
        self.assertIn("crypto/sign/sign_test.go", message)


if __name__ == "__main__":
    unittest.main()
