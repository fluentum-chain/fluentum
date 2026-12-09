#!/usr/bin/env python3
"""Fail if a workflow uses an unsafe trigger or the secrets context on untrusted events.

The `on` key is parsed as YAML. PyYAML otherwise turns the bare word `on`
into the boolean True, which hides the trigger map. Untrusted events are
pull_request, pull_request_review, pull_request_review_comment, and
issue_comment. A secrets-context use is secrets.NAME, secrets['NAME'],
secrets["NAME"], secrets[expr], toJSON(secrets), or ${{ secrets }}.
"""

from __future__ import annotations

import re
import sys
from pathlib import Path

import yaml

FORBIDDEN = {"pull_request_target", "workflow_run"}
# Events that can run on input a maintainer did not write.
UNTRUSTED = {
    "pull_request",
    "pull_request_review",
    "pull_request_review_comment",
    "issue_comment",
}
# The secrets context, not the English word and not a job id named secrets.
# secrets.NAME, secrets['NAME'], secrets["NAME"], secrets[expr],
# toJSON(secrets), and a bare ${{ secrets }}.
SECRET_CONTEXT = re.compile(
    r"""(?xi)
    \bsecrets\s*\.\s*[A-Za-z0-9_]+
    | \bsecrets\s*\[
    | \b(?:to|from)json\s*\(\s*secrets\b
    | \$\{\{\s*secrets\b
    | \(\s*secrets\s*[,)]
    """
)
BOOL_TAG = "tag:yaml.org,2002:bool"


class GitHubLoader(yaml.SafeLoader):
    """Safe loader that leaves the word `on` as a string."""


GitHubLoader.yaml_implicit_resolvers = {
    key: [(tag, pattern) for tag, pattern in patterns if tag != BOOL_TAG]
    for key, patterns in yaml.SafeLoader.yaml_implicit_resolvers.items()
}


def trigger_names(value) -> set[str]:
    if isinstance(value, str):
        return {value}
    if isinstance(value, list):
        names: set[str] = set()
        for item in value:
            names.update(trigger_names(item))
        return names
    if isinstance(value, dict):
        names = set()
        for key in value:
            if key is True:
                names.add("on")
            elif key is False:
                names.add("off")
            else:
                names.add(str(key))
        return names
    return set()


def on_value(data):
    if not isinstance(data, dict):
        return None
    if "on" in data:
        return data["on"]
    if True in data:
        return data[True]
    return None


def problems(text: str) -> list[str]:
    try:
        data = yaml.load(text, Loader=GitHubLoader)
    except yaml.YAMLError as exc:
        return [f"workflow YAML did not parse: {exc}"]
    names = trigger_names(on_value(data))
    found = []
    for name in sorted(names & FORBIDDEN):
        found.append(f"uses {name}")
    if names & UNTRUSTED and SECRET_CONTEXT.search(text):
        found.append("uses the secrets context in an untrusted workflow")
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
    print(
        "workflow-safety: no pull_request_target, no workflow_run, "
        "and no secrets context on untrusted triggers"
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())
