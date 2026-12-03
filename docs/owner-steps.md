# Owner steps

These are repository settings or tags. This branch does not change them.

1. Tag the pre-restart commit. The tag name in the plan is
   `legacy/prototype-2026-12`. The commit this branch was created from is
   `1a926a7905fedb1dd568bdedbe7bf476ae0d125a` (`main` on 3 December 2026).
   Creating the tag is an owner action.
2. Branch protection on `main`, and on any branch that should not move
   without review. Required status checks would be the jobs in
   `.github/workflows/ci.yml`. `CODEOWNERS` names `@kellyadamtan` but does
   not require a review until protection rules say so.
3. Private vulnerability reporting. GitHub's private reporting switch is
   off until the owner enables it. `SECURITY.md` says how to report until
   then. Do not ask reporters to file a public issue that contains exploit
   detail.
4. GitHub Actions. The workflow runs on a push to `restart/phase0`. If
   Actions are disabled for the repository, or fork pull requests need a
   manual approval policy, the owner sets that in the Actions settings.
   This branch does not change those settings.
5. History. The clone still contains the old tree in git history, including
   keys that `SECURITY.md` treats as compromised. Rewriting that history is
   not part of this branch.
