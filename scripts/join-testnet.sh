#!/usr/bin/env bash
# join-testnet.sh - RETIRED.
#
# This script installed the fluentumd binary from the old "testnet-1" GitHub
# release (commit 468f5a9be9b5). That build can no longer connect to
# fluentum-testnet-1: every node now needs the current build (commit
# 4f937576a5bb, binary sha256
# aed75d99b6f412a45ac1ca3958c9069a8f11edfffed3a697686f1bea299022af) and the
# hybrid P2P handshake (handshake = "hybrid-required").
#
# It is kept as a stub so that old links and copied commands fail loudly
# instead of installing a node that cannot join. It changes nothing on the
# host. Follow the join guide instead:
#   https://fluentum.tech/join.html
#   https://github.com/fluentum-chain/fluentum/releases/tag/testnet-1-secp
#
# This is an early research testnet. It can be reset, it is not audited, and
# the test tokens have no value.

cat >&2 <<'MSG'
join-testnet.sh is retired and installs nothing.

The old testnet-1 release it used cannot connect to fluentum-testnet-1 any
more. Build the current release and join by hand, following the guide:

  https://fluentum.tech/join.html

Release: https://github.com/fluentum-chain/fluentum/releases/tag/testnet-1-secp
(commit 4f937576a5bb, make release, binary sha256 aed75d99...022af,
p2p handshake = "hybrid-required")
MSG
exit 1
