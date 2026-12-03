# Dependency licences

`make licence` checks that `LICENSE` is Apache-2.0 and runs
`go-licenses check` on `./cmd/fluentumd`. Forbidden and unidentified
licences fail the check. MIT, BSD, ISC, Apache-2.0, and MPL-2.0 are
accepted.

`go-licenses` v2.0.1 did not read a licence file for three modules on
3 December 2026. Each file was read from the tagged source and the module
is ignored by the classifier only:

| Module | Version | Licence text that was read |
| --- | --- | --- |
| `github.com/jackpal/go-nat-pmp` | v1.0.2 | Apache-2.0, file `LICENSE` at tag `v1.0.2` |
| `github.com/multiformats/go-base36` | v0.2.0 | Apache-2.0 OR MIT, file `LICENSE.md` at tag `v0.2.0`. The classifier looks for `LICENSE` |
| `gotest.tools/v3` | v3.5.2 | Apache-2.0, file `LICENSE` at tag `v3.5.2`. The classifier reported the subpackages, not the module root |

The ignore list is in `scripts/check-licence.sh`. A new unidentified
module fails the check until it is read and, if the text is an accepted
licence, added here.
