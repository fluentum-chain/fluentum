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

`github.com/cloudflare/circl` v1.6.5 is a direct dependency. Go 1.26.11
has no `crypto/mldsa` package, and this module supplies ML-DSA-65. Its
`LICENSE` file at that tag is the 3-clause BSD licence. That licence is
permissive and is in the set `make licence` accepts.

`github.com/fluentum-chain/hybrid-pq` v0.1.0 is a direct dependency.
`crypto/hybrid` forwards signing to its `sig` package. The `LICENSE`
file at tag `v0.1.0` is Apache-2.0, which `make licence` accepts. The
module still uses circl for ML-DSA-65.
