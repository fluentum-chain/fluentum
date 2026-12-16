// Package hybridconn is the hybrid ML-KEM-768 and X25519 peer handshake.
//
// It is not the live transport. The P2P transport and the privval
// socket still run the classical Station-to-Station handshake. Those
// call sites are unchanged. Wiring this package in is a later
// coordinated change, described in docs/adr/0005-hybrid-p2p-handshake.md.
//
// The node identity is the Ed25519 node key. A consensus key, including
// the hybrid ML-DSA-65 account and validator key, is rejected. The
// handshake does not fall back to the classical Station-to-Station
// exchange.
package hybridconn
