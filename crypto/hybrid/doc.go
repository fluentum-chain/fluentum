// Package hybrid signs and verifies with ML-DSA-65 and Ed25519 together.
//
// A signature is accepted only when both halves verify. The byte encoding
// starts with a version and a scheme id so a later scheme can be added
// without reusing this layout. Callers outside this package use Verifier
// and the Sign function. They do not call the Ed25519 or ML-DSA libraries
// themselves.
//
// Signing, verification, and parsing are forwarded to
// github.com/fluentum-chain/hybrid-pq/sig v0.1.0. That module is the
// extracted copy of this scheme. ML-DSA-65 is FIPS 204, from
// github.com/cloudflare/circl/sign/mldsa/mldsa65. The Ed25519 half uses
// the standard library. That verifier rejects a non-canonical scalar.
// It is not the ZIP-215 verifier CometBFT uses for a standalone Ed25519
// consensus key.
package hybrid
