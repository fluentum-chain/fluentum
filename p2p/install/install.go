// Package install registers the hybrid peer handshake and PQ node identity
// negotiator with CometBFT.
//
// Importing it does not change a node whose config handshake is
// classical or absent. hybrid-preferred and hybrid-required call
// Negotiate / NegotiateWithPQIdentityKeyPath. The privval socket does not.
package install

import (
	"net"

	"github.com/cometbft/cometbft/crypto"
	cmtp2p "github.com/cometbft/cometbft/p2p"

	"github.com/fluentum-chain/fluentum/p2p/hybridconn"
)

func init() {
	cmtp2p.NegotiateHandshake = func(conn net.Conn, priv crypto.PrivKey, mode string) (net.Conn, crypto.PubKey, string, error) {
		return hybridconn.Negotiate(conn, priv, mode)
	}
	cmtp2p.NegotiateHandshakeWithPQ = func(conn net.Conn, priv crypto.PrivKey, mode, pqMode, pqKeyPath string) (net.Conn, crypto.PubKey, string, error) {
		return hybridconn.NegotiateWithPQIdentityKeyPath(conn, priv, mode, pqMode, pqKeyPath)
	}
}
