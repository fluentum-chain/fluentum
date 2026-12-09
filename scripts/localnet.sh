#!/usr/bin/env bash
# Local proof. Account keys use FLUENTUM_COIN_TYPE, which matches app.CoinType.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# shellcheck source=coin-type.sh
source "$ROOT/scripts/coin-type.sh"
export FLUENTUM_COIN_TYPE
exec "$ROOT/scripts/devnet.sh" prove
