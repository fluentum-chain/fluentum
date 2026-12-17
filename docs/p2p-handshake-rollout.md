# P2P handshake rollout

The config key is `[p2p] handshake`. The default, and any file that
omits the key, is `classical`. Restarting onto a new binary with that
default does not change the handshake.

Node ids and `persistent_peers` / `seeds` strings do not change. The
privval socket is not part of this switch. Consensus timeouts and
genesis are not part of it.

`hybrid-preferred` still connects to a classical peer. An on-path
attacker can delete the ML-KEM offer and force that pair onto X25519.
`hybrid-required` refuses that peer. Use preferred until every node
that must stay connected has been seen, in `/net_info` or the
`peer connected` log, with `"handshake": "hybrid"`. Then move the
validators to required.

## Order

1. **Seed sentry, `hybrid-preferred`.** It must keep serving classical
   dialers. After restart, existing peers reconnect. Confirm the log
   line and `/net_info`. A classical peer shows `classical`. Nothing
   else has the hybrid offer yet, so every peer shows `classical`.
2. **Remote validators, one at a time, `hybrid-preferred`.** Each one
   reconnects to the seed and to any peer already on preferred. The
   link to a node still on classical stays up and shows `classical`.
   The link to the seed, once the seed is on preferred, shows `hybrid`.
3. **Team validators, one at a time, `hybrid-preferred`.** Same check
   after each restart. Do not start the next validator until the one
   just restarted has its peers back.
4. **When every node shows `hybrid` toward every other node, set
   `hybrid-required` in the same order: seed, remotes, team
   validators.** Required refuses a classical peer, so this step waits
   until no remaining peer is still on classical.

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
