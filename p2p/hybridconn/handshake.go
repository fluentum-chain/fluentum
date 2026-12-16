package hybridconn

import (
	"bytes"
	"crypto/ecdh"
	"crypto/mlkem"
	crand "crypto/rand"
	"fmt"
	"io"

	"github.com/cometbft/cometbft/crypto"
	cryptoenc "github.com/cometbft/cometbft/crypto/encoding"
	"github.com/cometbft/cometbft/libs/protoio"
	tmp2p "github.com/cometbft/cometbft/proto/tendermint/p2p"
)

// nodeKeyType is the CometBFT persistent peer-key algorithm name.
// nodePubKeySize and nodeSigSize are the sizes of that algorithm.
// A key with a different Type string, including the hybrid consensus
// key, is not a node identity.
const (
	nodeKeyType    = "ed25519"
	nodePubKeySize = 32
	nodeSigSize    = 64
)

// Handshake runs the hybrid ML-KEM-768 and X25519 handshake on conn.
//
// locPrivKey must be the Ed25519 node key. RemotePubKey on the result
// is the peer's Ed25519 node key, checked against the hybrid transcript.
// Handshake does not compare that key with a dialed node id. The
// transport above this package still does that, on the classical path
// today and on this path when it is wired in later.
//
// On error, Handshake closes conn. On success, the caller closes the
// returned Conn.
func Handshake(conn io.ReadWriteCloser, locPrivKey crypto.PrivKey) (*Conn, error) {
	sc, err := establish(conn, locPrivKey)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return sc, nil
}

type session struct {
	xPriv *ecdh.PrivateKey
	xPub  [32]byte
	dk    *mlkem.DecapsulationKey768
	ek    []byte

	localIsLower bool
	lowerX       [32]byte
	upperX       [32]byte
	lowerEK      []byte
	upperEK      []byte
	peerEK       []byte
	dh           [32]byte

	sentSS []byte
	sentCT []byte

	public    []byte
	challenge []byte
	recvKey   []byte
	sendKey   []byte
}

func establish(conn io.ReadWriteCloser, locPrivKey crypto.PrivKey) (*Conn, error) {
	locPub, err := requireNodeKey(locPrivKey)
	if err != nil {
		return nil, err
	}
	s, err := newSession()
	if err != nil {
		return nil, err
	}
	offer, err := s.offer()
	if err != nil {
		return nil, err
	}
	remoteOffer, err := exchangeFrame(conn, offer)
	if err != nil {
		return nil, err
	}
	if err := s.acceptOffer(remoteOffer); err != nil {
		return nil, err
	}
	ctMsg, err := s.encapsulate()
	if err != nil {
		return nil, err
	}
	remoteCT, err := exchangeFrame(conn, ctMsg)
	if err != nil {
		return nil, err
	}
	if err := s.acceptCiphertext(remoteCT); err != nil {
		return nil, err
	}
	sc, err := newConn(conn, s.recvKey, s.sendKey)
	clear(s.recvKey)
	clear(s.sendKey)
	if err != nil {
		return nil, err
	}
	sig, err := locPrivKey.Sign(s.challenge)
	if err != nil {
		return nil, err
	}
	if len(sig) != nodeSigSize {
		return nil, ErrNodeKey
	}
	peerPub, peerSig, err := exchangeAuth(sc, locPub, sig)
	if err != nil {
		return nil, err
	}
	if err := verifyRemote(peerPub, peerSig, s.challenge); err != nil {
		return nil, err
	}
	sc.remote = peerPub
	return sc, nil
}

func requireNodeKey(priv crypto.PrivKey) (crypto.PubKey, error) {
	if priv == nil || priv.Type() != nodeKeyType {
		return nil, ErrNodeKey
	}
	pub := priv.PubKey()
	if pub == nil || pub.Type() != nodeKeyType || len(pub.Bytes()) != nodePubKeySize {
		return nil, ErrNodeKey
	}
	return pub, nil
}

func verifyRemote(pub crypto.PubKey, sig, challenge []byte) error {
	if pub == nil || pub.Type() != nodeKeyType || len(pub.Bytes()) != nodePubKeySize || len(sig) != nodeSigSize {
		return ErrPeerIdentity
	}
	if !pub.VerifySignature(challenge, sig) {
		return ErrPeerIdentity
	}
	return nil
}

func newSession() (*session, error) {
	xPriv, err := ecdh.X25519().GenerateKey(crand.Reader)
	if err != nil {
		return nil, err
	}
	pubBytes := xPriv.PublicKey().Bytes()
	if len(pubBytes) != 32 {
		return nil, fmt.Errorf("%w: x25519 public key", ErrFormat)
	}
	dk, err := mlkem.GenerateKey768()
	if err != nil {
		return nil, err
	}
	ek := dk.EncapsulationKey().Bytes()
	if len(ek) != mlkem.EncapsulationKeySize768 {
		return nil, fmt.Errorf("%w: generated encapsulation key", ErrFormat)
	}
	s := &session{xPriv: xPriv, dk: dk, ek: bytes.Clone(ek)}
	copy(s.xPub[:], pubBytes)
	return s, nil
}

func (s *session) offer() ([]byte, error) {
	return encodeOffer(&s.xPub, s.ek)
}

func (s *session) acceptOffer(remote []byte) error {
	peerPub, peerEK, err := parseOffer(remote)
	if err != nil {
		return err
	}
	switch bytes.Compare(s.xPub[:], peerPub[:]) {
	case 0:
		return fmt.Errorf("%w: equal ephemeral public keys", ErrFormat)
	case -1:
		s.localIsLower = true
		s.lowerX = s.xPub
		s.upperX = peerPub
		s.lowerEK = bytes.Clone(s.ek)
		s.upperEK = bytes.Clone(peerEK)
	default:
		s.localIsLower = false
		s.lowerX = peerPub
		s.upperX = s.xPub
		s.lowerEK = bytes.Clone(peerEK)
		s.upperEK = bytes.Clone(s.ek)
	}
	peerKey, err := ecdh.X25519().NewPublicKey(peerPub[:])
	if err != nil {
		return ErrLowOrder
	}
	shared, err := s.xPriv.ECDH(peerKey)
	if err != nil {
		return ErrLowOrder
	}
	if len(shared) != 32 {
		return ErrLowOrder
	}
	copy(s.dh[:], shared)
	s.peerEK = bytes.Clone(peerEK)
	return nil
}

func (s *session) encapsulate() ([]byte, error) {
	ek, err := mlkem.NewEncapsulationKey768(s.peerEK)
	if err != nil {
		return nil, fmt.Errorf("%w: encapsulation key", ErrFormat)
	}
	ss, ct := ek.Encapsulate()
	if len(ss) != mlkem.SharedKeySize || len(ct) != mlkem.CiphertextSize768 {
		return nil, fmt.Errorf("%w: encapsulation output", ErrFormat)
	}
	s.sentSS = bytes.Clone(ss)
	s.sentCT = bytes.Clone(ct)
	return encodeCiphertext(s.sentCT)
}

func (s *session) acceptCiphertext(remote []byte) error {
	ct, err := parseCiphertext(remote)
	if err != nil {
		return err
	}
	// Decapsulate returns a pseudorandom shared secret and a nil error
	// when the ciphertext has the right length and fails the implicit
	// rejection check. That secret does not match the peer. The record
	// keys then differ and the authentication record does not open.
	// A length error is rejected here. Neither case continues as an
	// X25519-only handshake.
	ss, err := s.dk.Decapsulate(ct)
	if err != nil {
		return fmt.Errorf("%w: decapsulation", ErrFormat)
	}
	if len(ss) != mlkem.SharedKeySize || len(s.sentSS) != mlkem.SharedKeySize {
		return fmt.Errorf("%w: shared secret", ErrFormat)
	}
	var ssToUpper, ssToLower, ctToUpper, ctToLower []byte
	if s.localIsLower {
		ssToUpper, ctToUpper = bytes.Clone(s.sentSS), bytes.Clone(s.sentCT)
		ssToLower, ctToLower = bytes.Clone(ss), bytes.Clone(ct)
	} else {
		ssToLower, ctToLower = bytes.Clone(s.sentSS), bytes.Clone(s.sentCT)
		ssToUpper, ctToUpper = bytes.Clone(ss), bytes.Clone(ct)
	}
	public, err := publicTranscript(s.lowerX[:], s.upperX[:], s.lowerEK, s.upperEK, ctToUpper, ctToLower)
	if err != nil {
		return err
	}
	challenge, err := challengeFrom(public, s.dh[:], ssToUpper, ssToLower)
	if err != nil {
		return err
	}
	recv, send, err := trafficKeys(s.localIsLower, s.dh[:], ssToUpper, ssToLower, public)
	if err != nil {
		return err
	}
	clear(ssToUpper)
	clear(ssToLower)
	clear(s.dh[:])
	clear(s.sentSS)
	s.public = public
	s.challenge = challenge
	s.recvKey = recv
	s.sendKey = send
	return nil
}

func exchangeAuth(sc *Conn, pub crypto.PubKey, sig []byte) (crypto.PubKey, []byte, error) {
	type result struct {
		pub crypto.PubKey
		sig []byte
		err error
	}
	readCh := make(chan result, 1)
	writeCh := make(chan error, 1)
	go func() {
		pbpk, err := cryptoenc.PubKeyToProto(pub)
		if err != nil {
			writeCh <- err
			return
		}
		_, err = protoio.NewDelimitedWriter(sc).WriteMsg(&tmp2p.AuthSigMessage{PubKey: pbpk, Sig: sig})
		writeCh <- err
	}()
	go func() {
		var msg tmp2p.AuthSigMessage
		_, err := protoio.NewDelimitedReader(sc, authMessageLimit).ReadMsg(&msg)
		if err != nil {
			readCh <- result{err: err}
			return
		}
		peer, err := cryptoenc.PubKeyFromProto(msg.PubKey)
		if err != nil {
			readCh <- result{err: err}
			return
		}
		readCh <- result{pub: peer, sig: append([]byte(nil), msg.Sig...)}
	}()
	werr := <-writeCh
	r := <-readCh
	if werr != nil {
		return nil, nil, werr
	}
	if r.err != nil {
		return nil, nil, r.err
	}
	return r.pub, r.sig, nil
}
