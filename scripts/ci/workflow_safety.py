#!/usr/bin/env python3
"""Fail if a workflow uses an unsafe trigger or secrets on a pull request.

The `on` key is parsed as YAML. PyYAML otherwise turns the bare word `on`
into the boolean True, which hides the trigger map. Inline forms are
covered: `on: pull_request_target`, `on: [push, pull_request_target]`, and
`on: [pull_request]` together with a `secrets.*` use.
"""

from __future__ import annotations

import re
import sys
from pathlib import Path

import yaml

FORBIDDEN = {"pull_request_target", "workflow_run"}
PULL_REQUEST = "pull_request"
SECRET = re.compile(r"secrets\.[A-Za-z_][A-Za-z0-9_]*")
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
    if PULL_REQUEST in names and SECRET.search(text):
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
    print("workflow-safety: no pull_request_target, no workflow_run, and no secrets.* on pull_request")
    return 0


if __name__ == "__main__":
    sys.exit(main())
