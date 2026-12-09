# Vulnerability exceptions

`make vuln` runs `govulncheck` in source mode. A reachable finding fails
the build unless its id is listed here and the review date has not passed.
Binary mode on the release build uses the same list.

Reviewed on 3 December 2026 against the Go vulnerability database.

## Resolved in this branch

`GO-2026-6278` (gorilla/websocket mask-key generator) was reachable through
the SDK at `github.com/gorilla/websocket v1.5.3`. There is no tagged
release newer than v1.5.3. The database names the fix as
`v1.5.4-0.20240701034025-d67f41855da4`
(`d67f41855da42d7bccd9ef050c49f7e54e783b95` on
`github.com/gorilla/websocket`). `go.mod` requires that commit. It is a
minimum version selected above the SDK's v1.5.3 requirement.

## Accepted, with a review date

| ID | Module | Review by | Reason |
| --- | --- | --- | --- |
| GO-2026-5932 | `golang.org/x/crypto/openpgp@v0.1.0-deprecated` | 2027-03-03 | Cosmos SDK v0.55.1 reaches this package through its keyring and ASCII-armour code. govulncheck reports no fixed version. Fluentum does not call the package. Dropping it means waiting for an SDK release that stops importing it. This is an explicit exception, not a hidden ignore. A reviewer must sign off before the review date is extended. The vulnerability job prints the id on every run. |

The id and date are also in `scripts/govulncheck-allow.txt`, which the CI
script reads. The two files must match. When the review date passes, the
script fails until the entry is removed or the date is updated with a new
reason.
