# P2P handshake rollout

The network is four team validators (val-1, val-2, val-3, and val-4),
two remote validators (eu-west and us-west), and a seed sentry.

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

Rollback binary is `96f5cc0e7c3c`, sha256
`d2408a39cff5f4fac88c7c3a8c897cbc8b9d4fe4e93ca4c17a1d14c9e39c008b`.
Putting that binary back on the seed or a team validator removes the
precommit fix from that node again. Prefer rolling the handshake config
back before rolling the binary back.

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

## What this does not change

The node key is still Ed25519. Record confidentiality becomes hybrid
only on connections that both complete as `hybrid`. A preferred node
talking to a classical node, or a preferred pair whose ML-KEM fields
were stripped, is classical X25519. That is not post-quantum
authentication, and it is not post-quantum confidentiality on those
connections.
