# ADR 0008: Optional pure ML-DSA-65 account binding

- Status: draft
- Date: 2026-12-30

## Context

PQ Step 2 added scheme id 2 (`pure_ml_dsa_65`) for consensus keys and
admitted that key type as an account key. Existing user accounts remain
secp256k1 so Keplr and Leap keep working. Adam's 21 December 2026
decision keeps secp256k1 supported with no sunset date.

Step 2c adds an opt-in binding so an existing secp256k1 account can
authorize a pure ML-DSA-65 key without changing the live default for
unbound accounts.

## Decision

`MsgBindAccountPQKey` records a scheme id 2 public key against an
existing secp256k1 account. The account address and stored secp256k1
key stay the same. After the bind, the account may sign with either
the original secp256k1 key or the bound pure key.

The binding payload is dual-signed. Both signatures cover the same
canonical bytes:

- context `fluentum/account-pq-bind/1`
- chain id
- account number
- sequence
- account address bytes
- current key type and bytes
- `pure_ml_dsa_65` type and scheme id 2 public key
- scheme id `2`

The current secp256k1 key signs those bytes and also signs the outer
transaction. The new pure key signs those bytes under the scheme id 2
FIPS 204 context `fluentum/pq/2`. Hybrid scheme 1 keys and stock
empty-context ML-DSA-65 keys are rejected.

Replay fails because the payload includes chain id, account number,
and sequence, and a successful bind consumes the account sequence.
A second bind on the same account is rejected.

This change does not schedule a secp256k1 sunset and does not rewrite
unbound accounts.
