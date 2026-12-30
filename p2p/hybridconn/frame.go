package hybridconn

import (
	"crypto/mlkem"
	"encoding/binary"
	"fmt"
	"io"
)

// Handshake messages use a 4-byte big-endian length and a 4-byte magic.
// The classical SecretConnection sends a protobuf BytesValue whose
// payload is 32 bytes. A length other than the one this protocol
// expects is rejected. There is no path that reads a 32-byte ephemeral
// key and continues.
const (
	offerMagic = "FHS1"
	ctMagic    = "FHC1"
)

func offerSize() int {
	return 4 + 32 + mlkem.EncapsulationKeySize768
}

func ciphertextSize() int {
	return 4 + mlkem.CiphertextSize768
}

func encodeOffer(xPub *[32]byte, ek []byte) ([]byte, error) {
	if len(ek) != mlkem.EncapsulationKeySize768 {
		return nil, fmt.Errorf("%w: encapsulation key length %d", ErrFormat, len(ek))
	}
	out := make([]byte, offerSize())
	copy(out[:4], offerMagic)
	copy(out[4:36], xPub[:])
	copy(out[36:], ek)
	return out, nil
}

func parseOffer(body []byte) (xPub [32]byte, ek []byte, err error) {
	if len(body) != offerSize() || string(body[:4]) != offerMagic {
		return xPub, nil, fmt.Errorf("%w: offer", ErrFormat)
	}
	copy(xPub[:], body[4:36])
	ek = make([]byte, mlkem.EncapsulationKeySize768)
	copy(ek, body[36:])
	return xPub, ek, nil
}

func encodeCiphertext(ct []byte) ([]byte, error) {
	if len(ct) != mlkem.CiphertextSize768 {
		return nil, fmt.Errorf("%w: ciphertext length %d", ErrFormat, len(ct))
	}
	out := make([]byte, ciphertextSize())
	copy(out[:4], ctMagic)
	copy(out[4:], ct)
	return out, nil
}

func parseCiphertext(body []byte) ([]byte, error) {
	if len(body) != ciphertextSize() || string(body[:4]) != ctMagic {
		return nil, fmt.Errorf("%w: ciphertext", ErrFormat)
	}
	ct := make([]byte, mlkem.CiphertextSize768)
	copy(ct, body[4:])
	return ct, nil
}

func writeFrame(w io.Writer, payload []byte) error {
	if len(payload) > 1<<20 {
		return fmt.Errorf("%w: frame too large", ErrFormat)
	}
	buf := make([]byte, 4+len(payload))
	// Length was checked against 1<<20.
	binary.BigEndian.PutUint32(buf[:4], uint32(len(payload))) //nolint:gosec // G115: capped above
	copy(buf[4:], payload)
	_, err := w.Write(buf)
	return err
}

func readFrame(r io.Reader, want int) ([]byte, error) {
	if want < 0 || want > 1<<20 {
		return nil, fmt.Errorf("%w: frame size", ErrFormat)
	}
	var nbuf [4]byte
	if _, err := io.ReadFull(r, nbuf[:]); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint32(nbuf[:])
	if n != uint32(want) { //nolint:gosec // G115: want is capped above
		return nil, fmt.Errorf("%w: %w", ErrFormat, errUnexpectedFrameLength)
	}
	buf := make([]byte, want)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	return buf, nil
}

// exchangeFrame writes payload and reads a frame of the same size.
// Both directions run together so two peers that each write first
// cannot block on an io.Pipe or a full TCP window.
//
// A rejected length returns as soon as the read fails. The write may
// still be blocked in the peer's socket. Handshake closes conn on
// error, which unblocks that write. Callers do not keep the
// connection open after an error.
func exchangeFrame(conn io.ReadWriter, payload []byte) ([]byte, error) {
	type got struct {
		b   []byte
		err error
	}
	readCh := make(chan got, 1)
	writeCh := make(chan error, 1)
	go func() {
		writeCh <- writeFrame(conn, payload)
	}()
	go func() {
		b, err := readFrame(conn, len(payload))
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
