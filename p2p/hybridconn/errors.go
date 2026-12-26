package hybridconn

import "errors"

var (
	// ErrNodeKey means the local key is not the Ed25519 node key.
	// Consensus keys, including the hybrid signature key, are rejected
	// before any handshake byte is written.
	ErrNodeKey = errors.New("hybridconn: node identity must be the ed25519 node key")

	// ErrPeerIdentity means the remote authentication message did not
	// carry a valid Ed25519 node key signature over this handshake's
	// transcript. The error does not select a different handshake.
	ErrPeerIdentity = errors.New("hybridconn: peer node identity rejected")

	// ErrLowOrder means the remote X25519 ephemeral public key was
	// rejected by the X25519 implementation.
	ErrLowOrder = errors.New("hybridconn: low-order X25519 public key")

	// ErrFormat means a handshake message had the wrong size, magic,
	// or ML-KEM encoding. A classical 32-byte ephemeral key hits this
	// error. The handshake stops.
	ErrFormat = errors.New("hybridconn: handshake message rejected")

	// ErrDecrypt means a ChaCha20-Poly1305 record failed to open.
	ErrDecrypt = errors.New("hybridconn: failed to decrypt record")

	// ErrClassicalPeer means hybrid-required saw a peer that offered
	// only the classical X25519 handshake.
	ErrClassicalPeer = errors.New("hybridconn: peer offered only the classical handshake")

	// ErrModeMismatch means one side continued with the hybrid
	// ciphertext and the other side continued with the classical
	// handshake. A one-way removal of the encapsulation key does this.
	ErrModeMismatch = errors.New("hybridconn: handshake mode mismatch")
)

// errUnexpectedFrameLength is the frame-size failure inside a record
// exchange. Negotiate turns it into ErrModeMismatch. The pure hybrid
// handshake still reports ErrFormat.
var errUnexpectedFrameLength = errors.New("hybridconn: unexpected frame length")
