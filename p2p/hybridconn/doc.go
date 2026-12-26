// Package hybridconn is the hybrid ML-KEM-768 and X25519 peer handshake.
//
// The node calls Negotiate when [p2p] handshake is hybrid-preferred or
// hybrid-required. The default, classical, does not call this package.
// The privval socket does not call it either.
//
// The node identity is the Ed25519 node key. A consensus key, including
// the hybrid ML-DSA-65 account and validator key, is rejected.
// hybrid-preferred finishes the classical handshake when the peer does
// not offer an encapsulation key. hybrid-required refuses that peer.
// Negotiation and the downgrade that preferred mode allows are described
// in docs/adr/0006-p2p-handshake-modes.md.
package hybridconn
