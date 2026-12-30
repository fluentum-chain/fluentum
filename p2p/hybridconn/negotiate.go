package hybridconn

import (
	"bytes"
	"crypto/mlkem"
	"encoding/binary"
	"fmt"
	"io"
	"net"

	"golang.org/x/crypto/curve25519"

	"github.com/cometbft/cometbft/crypto"
)

const (
	// ModeClassical is the X25519 Station-to-Station handshake.
	ModeClassical = "classical"
	// ModePreferred uses ML-KEM-768 with X25519 when the peer offers it,
	// and the classical handshake when the peer does not.
	ModePreferred = "hybrid-preferred"
	// ModeRequired uses ML-KEM-768 with X25519 and refuses a classical peer.
	ModeRequired = "hybrid-required"

	offerReadLimit = 16 * 1024
)

// Negotiate runs the peer handshake selected by mode.
//
// ModePreferred and ModeRequired send the X25519 ephemeral key in the
// same delimited protobuf field the classical handshake reads, and add
// the ML-KEM-768 encapsulation key as a second field. A classical peer
// ignores that second field and continues. ModePreferred then finishes
// the classical handshake on this same connection. ModeRequired closes
// it.
//
// When both peers send an encapsulation key, the record keys come from
// the X25519 secret and both ML-KEM secrets. The Ed25519 node key signs
// that transcript. The node id is still that Ed25519 key.
//
// On error, Negotiate closes conn.
func Negotiate(conn io.ReadWriteCloser, locPrivKey crypto.PrivKey, mode string) (net.Conn, crypto.PubKey, string, error) {
	return NegotiateWithPQIdentity(conn, locPrivKey, mode, nil, IdentityModeClassical)
}

func (s *session) acceptNegotiated(peerX [32]byte, peerEK []byte, xPriv *[32]byte) error {
	switch bytes.Compare(s.xPub[:], peerX[:]) {
	case 0:
		return fmt.Errorf("%w: equal ephemeral public keys", ErrFormat)
	case -1:
		s.localIsLower = true
		s.lowerX = s.xPub
		s.upperX = peerX
		s.lowerEK = append([]byte(nil), s.ek...)
		s.upperEK = append([]byte(nil), peerEK...)
	default:
		s.localIsLower = false
		s.lowerX = peerX
		s.upperX = s.xPub
		s.lowerEK = append([]byte(nil), peerEK...)
		s.upperEK = append([]byte(nil), s.ek...)
	}
	s.peerEK = append([]byte(nil), peerEK...)
	shared, err := curve25519.X25519(xPriv[:], peerX[:])
	if err != nil || len(shared) != 32 {
		return ErrLowOrder
	}
	copy(s.dh[:], shared)
	return nil
}

func encodeProtoOffer(xPub *[32]byte, ek []byte) []byte {
	out := make([]byte, 0, 2+32+1+10+len(ek))
	out = append(out, 0x0a, 32)
	out = append(out, xPub[:]...)
	if len(ek) == 0 {
		return out
	}
	out = append(out, 0x12)
	var tmp [binary.MaxVarintLen64]byte
	n := binary.PutUvarint(tmp[:], uint64(len(ek)))
	out = append(out, tmp[:n]...)
	out = append(out, ek...)
	return out
}

func parseProtoOffer(body []byte) (xPub [32]byte, ek []byte, err error) {
	sawX := false
	i := 0
	for i < len(body) {
		tag, n := binary.Uvarint(body[i:])
		if n <= 0 {
			return xPub, nil, fmt.Errorf("%w: offer tag", ErrFormat)
		}
		i += n
		if tag&7 != 2 {
			return xPub, nil, fmt.Errorf("%w: offer wire type", ErrFormat)
		}
		ln, n := binary.Uvarint(body[i:])
		if n <= 0 {
			return xPub, nil, fmt.Errorf("%w: offer length", ErrFormat)
		}
		i += n
		if i > len(body) {
			return xPub, nil, fmt.Errorf("%w: offer truncated", ErrFormat)
		}
		remain := len(body) - i
		if ln > uint64(remain) { //nolint:gosec // G115: remain is a non-negative slice length
			return xPub, nil, fmt.Errorf("%w: offer truncated", ErrFormat)
		}
		nln := int(ln) //nolint:gosec // G115: ln is at most the remaining slice
		val := body[i : i+nln]
		i += nln
		switch tag >> 3 {
		case 1:
			if len(val) != 32 {
				return xPub, nil, fmt.Errorf("%w: x25519 length", ErrFormat)
			}
			copy(xPub[:], val)
			sawX = true
		case 2:
			if len(val) != mlkem.EncapsulationKeySize768 {
				return xPub, nil, fmt.Errorf("%w: encapsulation key length", ErrFormat)
			}
			ek = append([]byte(nil), val...)
		default:
			return xPub, nil, fmt.Errorf("%w: offer field", ErrFormat)
		}
	}
	if !sawX {
		return xPub, nil, fmt.Errorf("%w: missing x25519 key", ErrFormat)
	}
	return xPub, ek, nil
}

func exchangeDelimited(conn io.ReadWriter, payload []byte) ([]byte, error) {
	type got struct {
		b   []byte
		err error
	}
	readCh := make(chan got, 1)
	writeCh := make(chan error, 1)
	go func() {
		writeCh <- writeDelimited(conn, payload)
	}()
	go func() {
		b, err := readDelimited(conn, offerReadLimit)
		readCh <- got{b: b, err: err}
	}()
	select {
	case r := <-readCh:
		if r.err != nil {
			return nil, r.err
		}
		if werr := <-writeCh; werr != nil {
			return nil, werr
		}
		return r.b, nil
	case werr := <-writeCh:
		r := <-readCh
		if werr != nil {
			return nil, werr
		}
		if r.err != nil {
			return nil, r.err
		}
		return r.b, nil
	}
}

func writeDelimited(w io.Writer, payload []byte) error {
	var tmp [binary.MaxVarintLen64]byte
	n := binary.PutUvarint(tmp[:], uint64(len(payload)))
	buf := make([]byte, 0, n+len(payload))
	buf = append(buf, tmp[:n]...)
	buf = append(buf, payload...)
	_, err := w.Write(buf)
	return err
}

func readDelimited(r io.Reader, max int) ([]byte, error) {
	var length uint64
	var shift uint
	for i := 0; i < binary.MaxVarintLen64; i++ {
		var b [1]byte
		if _, err := io.ReadFull(r, b[:]); err != nil {
			if i > 0 && (err == io.EOF || err == io.ErrUnexpectedEOF) {
				return nil, io.ErrUnexpectedEOF
			}
			return nil, err
		}
		if i == 9 && b[0] > 1 {
			return nil, fmt.Errorf("%w: offer length", ErrFormat)
		}
		length |= uint64(b[0]&0x7f) << shift
		if b[0] < 0x80 {
			if max < 0 || length > uint64(max) { //nolint:gosec // G115: max is checked non-negative
				return nil, fmt.Errorf("%w: offer larger than %d", ErrFormat, max)
			}
			if length > uint64(^uint(0)>>1) {
				return nil, fmt.Errorf("%w: offer length", ErrFormat)
			}
			body := make([]byte, int(length)) //nolint:gosec // G115: length is bounded by max and fits in int
			if _, err := io.ReadFull(r, body); err != nil {
				return nil, err
			}
			return body, nil
		}
		shift += 7
	}
	return nil, fmt.Errorf("%w: offer length", ErrFormat)
}
