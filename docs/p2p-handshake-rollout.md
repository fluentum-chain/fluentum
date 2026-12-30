# P2P handshake rollout

The network is four team validators (val-1, val-2, val-3, and val-4),
two remote validators (eu-west and us-west), the seed sentry
`fluentum-seed-sg`, and the full node `fluentum-web`.

The config key is `[p2p] handshake`. The default, and any file that
omits the key, is `classical`. Restarting onto a new binary with that
key absent does not change the handshake.

Node ids and `persistent_peers` / `seeds` strings do not change. The
privval socket is not part of this switch. Consensus timeouts and
genesis are not part of it.

`hybrid-preferred` still connects to a classical peer. An on-path
attacker can delete the ML-KEM offer and force that pair onto X25519.
`hybrid-required` refuses that peer. Use preferred until every node
that must stay connected has been seen, in `/net_info` or the
`peer connected` log, with `"handshake": "hybrid"`. Then move the
validators to required.

Once every node is on `hybrid-required`, a new classical node is cut
off. That includes a new sentry. It stays cut off until its binary
offers the hybrid handshake.

`FLUENTUM_REGENERATE_FORKS=1` does not replay the handshake wiring in
the committed CometBFT fork. Do not run it for this deploy.

## Binary first

The remote validators already run binary `96f5cc0e7c3c`, which contains
the consensus fix that precommits a block once it has +2/3 precommits
even when the prevote polka never arrives. The seed and the team
validators run an older binary without that fix. This deploy brings
them the same fix. Dropping it on a remote validator can halt the chain.

Deploy the new binary one node at a time with the handshake key absent,
so the node stays classical. After each restart, confirm the node is
signing and that its peers are back before touching the next node.
Order: seed sentry, then eu-west, then us-west, then val-1, val-2,
val-3, and val-4. The remotes already have the precommit fix; replacing
their binary must keep that fix, which this binary does. The seed and
the team validators gain it here.

Only after every node is on this binary, still classical, start the
preferred phase below.

The safe rollback binary for any node is `96f5cc0e7c3c`, sha256
`d2408a39cff5f4fac88c7c3a8c897cbc8b9d4fe4e93ca4c17a1d14c9e39c008b`.
That commit contains the precommit fix. What it lacks is the hybrid
handshake wiring. Rolling back to it keeps the precommit fix and
returns the node to the classical handshake. Rolling back further, to
`c73fcb87`, is what would remove the precommit fix. Prefer rolling the
handshake config back to `classical` on this binary before replacing
the binary.

## Order

1. **Seed sentry, `hybrid-preferred`.** It must keep serving classical
   dialers. After restart, existing peers reconnect. Confirm the log
   line and `/net_info`. A classical peer shows `classical`. Nothing
   else has the hybrid offer yet, so every peer shows `classical`.
2. **Remote validators, one at a time, `hybrid-preferred`.** eu-west,
   then us-west. Each one reconnects to the seed and to any peer
   already on preferred. The link to a node still on classical stays up
   and shows `classical`. The link to the seed, once the seed is on
   preferred, shows `hybrid`.
3. **Team validators, one at a time, `hybrid-preferred`.** val-1, then
   val-2, val-3, and val-4. Same check after each restart. Do not start
   the next validator until the one just restarted has its peers back.
4. **When every node shows `hybrid` toward every other node, set
   `hybrid-required` in the same order: seed, eu-west, us-west, then
   val-1 through val-4.** Required refuses a classical peer, so this
   step waits until no remaining peer is still on classical. After this
   step a new classical sentry cannot join.

## Rollback

Set `handshake = "classical"` and restart that node. It speaks the
original handshake again. Peers on `hybrid-preferred` follow it down
to classical and stay connected. Peers already on `hybrid-required`
will drop it until they are also set back to preferred or classical.
Roll required nodes back to preferred before rolling anyone back to
classical, or roll the required nodes back in the same window.

## Status

Recorded 17 December 2026, WIB (UTC+7), on the private testnet.
Binary `bcbf61d5` was installed on all eight nodes with the handshake
key absent, so every node stayed classical while the binary changed.
Times: remotes 11:11 and 11:14, then `fluentum-web`, val-4, val-3,
val-2, and val-1 between 11:26 and 11:45, then the seed at 11:51.
That order is not the order suggested above: the team validators were
updated before the seed.

`hybrid-preferred` then went on in this order: seed 11:54, eu-west
11:56, us-west 12:02, val-1 12:09, val-2 12:14, val-3 12:19, val-4
12:23, `fluentum-web` 12:27.

Final read-back: the seed had 7/7 peers on `hybrid`, val-1 5/5,
`fluentum-web` 5/5, and eu-west and us-west 1/1. All six validators
kept signing. Each missed only the single block at its own restart.

The handshake in use is hybrid encryption of the peer transport.
Node identity is still the Ed25519 node key. This is not a
post-quantum node identity, and a preferred connection whose ML-KEM
offer is stripped is still classical X25519.

## What this does not change

The node key is still Ed25519. Record confidentiality becomes hybrid
only on connections that both complete as `hybrid`. A preferred node
talking to a classical node, or a preferred pair whose ML-KEM fields
were stripped, is classical X25519. That is not post-quantum
authentication, and it is not post-quantum confidentiality on those
connections.
