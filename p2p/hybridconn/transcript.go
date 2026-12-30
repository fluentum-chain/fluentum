package hybridconn

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"

	"golang.org/x/crypto/hkdf"
)

const trafficKeyInfo = "fluentum-hybrid-secret-connection-v1/keys"

// transcriptStart is the domain separator for this handshake.
// It is not the Merlin label used by the classical SecretConnection.
func transcriptStart() []byte {
	sum := sha256.Sum256([]byte("fluentum-hybrid-secret-connection-v1"))
	out := make([]byte, sha256.Size)
	copy(out, sum[:])
	return out
}

// absorb appends one labelled field to the running transcript.
// The length prefixes make two different splits of the same bytes
// hash to different states.
func absorb(prev []byte, label string, data []byte) ([]byte, error) {
	if len(label) > 0xffff || uint64(len(data)) > 0xffffffff {
		return nil, errors.New("hybridconn: transcript field too large")
	}
	h := sha256.New()
	if _, err := h.Write(prev); err != nil {
		return nil, err
	}
	var labLen [2]byte
	// len(label) was rejected above when it does not fit in uint16.
	binary.BigEndian.PutUint16(labLen[:], uint16(len(label))) //nolint:gosec // G115: capped above
	if _, err := h.Write(labLen[:]); err != nil {
		return nil, err
	}
	if _, err := h.Write([]byte(label)); err != nil {
		return nil, err
	}
	var n [4]byte
	// len(data) was rejected above when it does not fit in uint32.
	binary.BigEndian.PutUint32(n[:], uint32(len(data))) //nolint:gosec // G115: capped above
	if _, err := h.Write(n[:]); err != nil {
		return nil, err
	}
	if _, err := h.Write(data); err != nil {
		return nil, err
	}
	return h.Sum(nil), nil
}

// publicTranscript binds the ordered public handshake messages.
// lower and upper are the two peers sorted by their X25519 ephemeral
// public keys. ctToUpper is the ciphertext produced for the upper
// peer's encapsulation key, and ctToLower is the other direction.
func publicTranscript(lowerX, upperX, lowerEK, upperEK, ctToUpper, ctToLower []byte) ([]byte, error) {
	st := transcriptStart()
	var err error
	steps := []struct {
		label string
		data  []byte
	}{
		{"lower-x25519", lowerX},
		{"upper-x25519", upperX},
		{"lower-mlkem-ek", lowerEK},
		{"upper-mlkem-ek", upperEK},
		{"ciphertext-to-upper", ctToUpper},
		{"ciphertext-to-lower", ctToLower},
	}
	for _, step := range steps {
		st, err = absorb(st, step.label, step.data)
		if err != nil {
			return nil, err
		}
	}
	return st, nil
}

// challengeFrom binds the three shared secrets into the public
// transcript. The Ed25519 node key signs this output.
func challengeFrom(public, dh, ssToUpper, ssToLower []byte) ([]byte, error) {
	st, err := absorb(public, "x25519-dh", dh)
	if err != nil {
		return nil, err
	}
	st, err = absorb(st, "mlkem-ss-to-upper", ssToUpper)
	if err != nil {
		return nil, err
	}
	return absorb(st, "mlkem-ss-to-lower", ssToLower)
}

// trafficKeys derives the two record keys. The first 32 bytes of the
// HKDF output are the key on which the lexicographically lower peer
// receives. localIsLower selects which of those keys is recv and which
// is send for this process.
//
// The input keying material is the concatenation of the X25519 secret
// and both ML-KEM secrets, each 32 bytes. The public transcript is the
// HKDF salt, so a changed public message changes the record keys even
// when the secrets are held fixed.
func trafficKeys(localIsLower bool, dh, ssToUpper, ssToLower, public []byte) (recv, send []byte, err error) {
	if len(dh) != 32 || len(ssToUpper) != 32 || len(ssToLower) != 32 || len(public) != sha256.Size {
		return nil, nil, errors.New("hybridconn: traffic key input length")
	}
	ikm := make([]byte, 0, 96)
	ikm = append(ikm, dh...)
	ikm = append(ikm, ssToUpper...)
	ikm = append(ikm, ssToLower...)
	defer clear(ikm)

	r := hkdf.New(sha256.New, ikm, public, []byte(trafficKeyInfo))
	var out [64]byte
	if _, err = io.ReadFull(r, out[:]); err != nil {
		return nil, nil, err
	}
	defer clear(out[:])

	recv = make([]byte, 32)
	send = make([]byte, 32)
	if localIsLower {
		copy(recv, out[:32])
		copy(send, out[32:])
	} else {
		copy(send, out[:32])
		copy(recv, out[32:])
	}
	return recv, send, nil
}
