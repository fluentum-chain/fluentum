# Security

Fluentum on this branch is a restart in progress. It is not a public
testnet and it is not mainnet. It has not been audited. There is no
deployed network and no bug bounty.

## Compromised keys

Any private key, node key, validator key, or mnemonic that appears in the
git history of this repository is compromised. Do not use those keys on any
network, validator, wallet, or deployment. The nodes those keys belonged to
are not running. This branch does not rewrite history, so the old objects
are still in a full clone. They are not in the current tree.

Generate new keys when a later phase needs them, and keep them outside the
repository.

## Reporting a vulnerability

Do not open a public GitHub issue, discussion, or pull request that
contains vulnerability details, proof-of-concept code, or reproduction
steps.

GitHub private vulnerability reporting is the intended channel. It is not
enabled on this repository yet. Enabling it is an owner setting, listed in
`docs/owner-steps.md`.

Until that setting is on, contact the maintainer named in
`.github/CODEOWNERS` (`@fluentum-chain`) through a private GitHub channel and
wait for a private reply before sending detail. Do not send exploit detail
to a public inbox, and do not attach it to a commit.

If you cannot reach the maintainer privately, wait until private reporting
is enabled. Do not publish the report to force a response.

There is no security email address for this repository.
