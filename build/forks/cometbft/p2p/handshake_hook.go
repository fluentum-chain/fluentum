package p2p

import (
	"net"

	"github.com/cometbft/cometbft/crypto"
)

// NegotiateHandshake, when set, runs the configured hybrid handshake.
// The mode is "hybrid-preferred" or "hybrid-required".
//
// The returned connection must implement RemotePubKey() crypto.PubKey
// and should implement HandshakeName() string. A nil hook with a
// hybrid mode fails the connection. The classical mode does not call
// this hook.
//
// The privval socket does not use this hook.
var NegotiateHandshake func(conn net.Conn, priv crypto.PrivKey, mode string) (net.Conn, crypto.PubKey, string, error)

// NegotiateHandshakeWithPQ, when set, runs the configured hybrid handshake
// with an optional ML-DSA-65 P2P node identity mode ("classical",
// "pq-identity-preferred", or "pq-identity-required").
var NegotiateHandshakeWithPQ func(conn net.Conn, priv crypto.PrivKey, mode, pqMode, pqKeyPath string) (net.Conn, crypto.PubKey, string, error)

// PeerHandshakeName returns "classical", "hybrid", or "hybrid+pq-id"
// (hybrid handshake plus ML-DSA-65 node identity) when the peer's
// connection reports it.
func PeerHandshakeName(peer Peer) string {
	named, ok := peer.(interface{ HandshakeName() string })
	if !ok {
		return ""
	}
	return named.HandshakeName()
}
