package hybridconn

import (
	"bytes"
	"crypto/mlkem"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cometbft/cometbft/crypto"
	"github.com/cometbft/cometbft/crypto/ed25519"
	"github.com/cometbft/cometbft/crypto/secp256k1"

	"github.com/fluentum-chain/fluentum/crypto/cometkey"
)

func TestHandshakeTransfersPayloadAndNodeKey(t *testing.T) {
	left, right := netPipe(t)
	leftKey := ed25519.GenPrivKey()
	rightKey := ed25519.GenPrivKey()
	errc := make(chan error, 2)
	var gotRight, gotLeft *Conn
	go func() {
		c, err := Handshake(left, leftKey)
		gotLeft = c
		errc <- err
	}()
	go func() {
		c, err := Handshake(right, rightKey)
		gotRight = c
		errc <- err
	}()
	if err := <-errc; err != nil {
		t.Fatal(err)
	}
	if err := <-errc; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = gotLeft.Close()
		_ = gotRight.Close()
	})
	if !bytes.Equal(gotLeft.RemotePubKey().Bytes(), rightKey.PubKey().Bytes()) {
		t.Fatal("left peer accepted a node key other than the right node key")
	}
	if !bytes.Equal(gotRight.RemotePubKey().Bytes(), leftKey.PubKey().Bytes()) {
		t.Fatal("right peer accepted a node key other than the left node key")
	}
	if gotLeft.RemotePubKey().Type() != nodeKeyType || gotRight.RemotePubKey().Type() != nodeKeyType {
		t.Fatal("remote node key type")
	}

	payload := bytes.Repeat([]byte("hybrid-record"), 200)
	readc := make(chan []byte, 1)
	go func() {
		buf := make([]byte, len(payload))
		_, err := io.ReadFull(gotRight, buf)
		if err != nil {
			t.Errorf("read: %v", err)
		}
		readc <- buf
	}()
	n, err := gotLeft.Write(payload)
	if err != nil {
		t.Fatal(err)
	}
	if n != len(payload) {
		t.Fatalf("wrote %d bytes", n)
	}
	if !bytes.Equal(<-readc, payload) {
		t.Fatal("payload mismatch")
	}

	reply := []byte("from-the-other-side")
	replyc := make(chan []byte, 1)
	go func() {
		buf := make([]byte, len(reply))
		if _, err := io.ReadFull(gotLeft, buf); err != nil {
			t.Errorf("reply read: %v", err)
		}
		replyc <- buf
	}()
	if _, err := gotRight.Write(reply); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(<-replyc, reply) {
		t.Fatal("reply mismatch")
	}
}

func TestRejectsConsensusAndOtherLocalKeys(t *testing.T) {
	left, right := netPipe(t)
	defer func() { _ = right.Close() }()
	hybridKey, err := cometkey.Generate(nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = Handshake(left, hybridKey)
	if !errors.Is(err, ErrNodeKey) {
		t.Fatalf("hybrid consensus key: %v", err)
	}

	left, right = netPipe(t)
	defer func() { _ = right.Close() }()
	_, err = Handshake(left, secp256k1.GenPrivKey())
	if !errors.Is(err, ErrNodeKey) {
		t.Fatalf("secp256k1 key: %v", err)
	}

	left, right = netPipe(t)
	defer func() { _ = right.Close() }()
	_, err = Handshake(left, nil)
	if !errors.Is(err, ErrNodeKey) {
		t.Fatalf("nil key: %v", err)
	}
}

func TestRejectsBadNodeSignature(t *testing.T) {
	left, right := netPipe(t)
	errc := make(chan error, 1)
	go func() {
		_, err := Handshake(left, ed25519.GenPrivKey())
		errc <- err
	}()
	// The bad signer accepts the honest peer. The honest peer must
	// reject the corrupted signature.
	if c, err := Handshake(right, badSigner{PrivKey: ed25519.GenPrivKey()}); c != nil {
		defer func() { _ = c.Close() }()
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := <-errc; !errors.Is(err, ErrPeerIdentity) {
		t.Fatalf("honest peer: %v", err)
	}
}

func TestRejectsNonEd25519RemoteKey(t *testing.T) {
	left, right := netPipe(t)
	errc := make(chan error, 1)
	go func() {
		_, err := Handshake(left, ed25519.GenPrivKey())
		errc <- err
	}()
	_ = speakWithAuth(right, ed25519.GenPrivKey(), secp256k1.GenPrivKey().PubKey(), bytes.Repeat([]byte{0x07}, nodeSigSize))
	got := <-errc
	if !errors.Is(got, ErrPeerIdentity) {
		t.Fatalf("remote secp256k1 key: %v", got)
	}
}

func TestRejectsClassicalOffer(t *testing.T) {
	left, right := netPipe(t)
	errc := make(chan error, 1)
	go func() {
		_, err := Handshake(left, ed25519.GenPrivKey())
		errc <- err
	}()
	classical := make([]byte, 32)
	if _, err := exchangeFrame(right, classical); err == nil {
		t.Fatal("classical offer frame was accepted")
	}
	err := <-errc
	if !errors.Is(err, ErrFormat) {
		t.Fatalf("classical offer: %v", err)
	}
}

func TestRejectsLowOrderX25519(t *testing.T) {
	left, right := netPipe(t)
	errc := make(chan error, 1)
	go func() {
		_, err := Handshake(left, ed25519.GenPrivKey())
		errc <- err
	}()
	s, err := newSession()
	if err != nil {
		t.Fatal(err)
	}
	var zero [32]byte
	offer, err := encodeOffer(&zero, s.ek)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := exchangeFrame(right, offer); err != nil {
		t.Fatalf("offer exchange: %v", err)
	}
	err = <-errc
	if !errors.Is(err, ErrLowOrder) {
		t.Fatalf("low order: %v", err)
	}
}

func TestRejectsInvalidEncapsulationKey(t *testing.T) {
	left, right := netPipe(t)
	errc := make(chan error, 1)
	go func() {
		_, err := Handshake(left, ed25519.GenPrivKey())
		errc <- err
	}()
	s, err := newSession()
	if err != nil {
		t.Fatal(err)
	}
	badEK := bytes.Repeat([]byte{0xff}, mlkem.EncapsulationKeySize768)
	offer, err := encodeOffer(&s.xPub, badEK)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := exchangeFrame(right, offer); err != nil {
		t.Fatalf("offer exchange: %v", err)
	}
	err = <-errc
	if !errors.Is(err, ErrFormat) {
		t.Fatalf("invalid encapsulation key: %v", err)
	}
}

func TestTamperedCiphertextFailsClosed(t *testing.T) {
	left, right := netPipe(t)
	errc := make(chan error, 1)
	go func() {
		_, err := Handshake(left, ed25519.GenPrivKey())
		errc <- err
	}()
	flipped := &flipSecondWrite{ReadWriteCloser: right}
	err := speakHonest(flipped, ed25519.GenPrivKey())
	if err == nil {
		t.Fatal("tampered ciphertext completed")
	}
	got := <-errc
	if got == nil {
		t.Fatal("peer accepted a tampered ciphertext")
	}
	if errors.Is(got, ErrNodeKey) {
		t.Fatalf("tamper was reported as a local node-key error: %v", got)
	}
}

func TestTranscriptVector(t *testing.T) {
	lowerX := bytes.Repeat([]byte{0x01}, 32)
	upperX := bytes.Repeat([]byte{0x02}, 32)
	lowerEK := bytes.Repeat([]byte{0xa1}, mlkem.EncapsulationKeySize768)
	upperEK := bytes.Repeat([]byte{0xa2}, mlkem.EncapsulationKeySize768)
	ctU := bytes.Repeat([]byte{0xb1}, mlkem.CiphertextSize768)
	ctL := bytes.Repeat([]byte{0xb2}, mlkem.CiphertextSize768)
	dh := bytes.Repeat([]byte{0x11}, 32)
	ssU := bytes.Repeat([]byte{0x22}, 32)
	ssL := bytes.Repeat([]byte{0x33}, 32)

	public, err := publicTranscript(lowerX, upperX, lowerEK, upperEK, ctU, ctL)
	if err != nil {
		t.Fatal(err)
	}
	challenge, err := challengeFrom(public, dh, ssU, ssL)
	if err != nil {
		t.Fatal(err)
	}
	recv, send, err := trafficKeys(true, dh, ssU, ssL, public)
	if err != nil {
		t.Fatal(err)
	}
	swappedRecv, swappedSend, err := trafficKeys(false, dh, ssU, ssL, public)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(recv, swappedSend) || !bytes.Equal(send, swappedRecv) {
		t.Fatal("send and recv keys did not swap with the peer order")
	}

	ctU[0] ^= 1
	otherPublic, err := publicTranscript(lowerX, upperX, lowerEK, upperEK, ctU, ctL)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(public, otherPublic) {
		t.Fatal("ciphertext change did not change the public transcript")
	}
	otherChallenge, err := challengeFrom(otherPublic, dh, ssU, ssL)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(challenge, otherChallenge) {
		t.Fatal("ciphertext change did not change the signed challenge")
	}
	otherRecv, _, err := trafficKeys(true, dh, ssU, ssL, otherPublic)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(recv, otherRecv) {
		t.Fatal("ciphertext change did not change the record key")
	}

	kemRecv, _, err := trafficKeys(true, dh, bytes.Repeat([]byte{0x24}, 32), ssL, public)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(recv, kemRecv) {
		t.Fatal("ML-KEM secret change did not change the record key")
	}
	dhRecv, _, err := trafficKeys(true, bytes.Repeat([]byte{0x19}, 32), ssU, ssL, public)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(recv, dhRecv) {
		t.Fatal("X25519 secret change did not change the record key")
	}

	if len(challenge) != sha256.Size || len(recv) != 32 || len(send) != 32 {
		t.Fatalf("sizes challenge=%d recv=%d send=%d", len(challenge), len(recv), len(send))
	}
	// Frozen outputs of the labelled transcript and HKDF above.
	// A change to the order, the labels, or the combiner fails here.
	const (
		wantChallenge = "c021a9601cb1ece8b371ea38a504aaee83483b71dc83e03cdd36fa57b436a45f"
		wantRecv      = "09d5b82c699b8a6f2d61f60d2b4c6b3a176bf9a84797e293eafd31ef47985d44"
		wantSend      = "557fdd489e1f321072f16511f611ccd3697ac141d844bae3eedaae1912f1c03c"
	)
	if hex.EncodeToString(challenge) != wantChallenge ||
		hex.EncodeToString(recv) != wantRecv ||
		hex.EncodeToString(send) != wantSend {
		t.Fatalf("challenge %s recv %s send %s", hex.EncodeToString(challenge), hex.EncodeToString(recv), hex.EncodeToString(send))
	}
}

func TestDefaultPathStaysClassical(t *testing.T) {
	root := moduleRoot(t)
	live := []string{
		"build/forks/cometbft/p2p/transport.go",
		"build/forks/cometbft/p2p/peer.go",
		"build/forks/cometbft/privval/socket_listeners.go",
		"build/forks/cometbft/privval/socket_dialers.go",
		"build/forks/cometbft/p2p/conn/secret_connection.go",
	}
	for _, rel := range live {
		body, err := os.ReadFile(filepath.Join(root, rel)) //nolint:gosec // G304: path is a fixed repo file
		if err != nil {
			t.Fatal(err)
		}
		text := string(body)
		if strings.Contains(text, "hybridconn") {
			t.Fatalf("%s references hybridconn", rel)
		}
	}
	transport, err := os.ReadFile(filepath.Join(root, "build/forks/cometbft/p2p/transport.go")) //nolint:gosec // G304: path is a fixed repo file
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(transport), "conn.MakeSecretConnection") {
		t.Fatal("transport no longer calls MakeSecretConnection")
	}
	peer, err := os.ReadFile(filepath.Join(root, "build/forks/cometbft/p2p/peer.go")) //nolint:gosec // G304: path is a fixed repo file
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(peer), "remoteKeyed") {
		t.Fatal("peer id no longer accepts an authenticated connection")
	}
	for _, rel := range []string{
		"build/forks/cometbft/privval/socket_listeners.go",
		"build/forks/cometbft/privval/socket_dialers.go",
	} {
		body, err := os.ReadFile(filepath.Join(root, rel)) //nolint:gosec // G304: path is a fixed repo file
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(body), "MakeSecretConnection") {
			t.Fatalf("%s no longer calls MakeSecretConnection", rel)
		}
	}

	var offenders []string
	err = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			base := d.Name()
			if base == ".git" || base == "build" || base == "vendor" || base == "tools" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(rel, "p2p/hybridconn/") || strings.HasPrefix(rel, "p2p/install/") {
			return nil
		}
		body, err := os.ReadFile(path) //nolint:gosec // G304: path is a file in this repo
		if err != nil {
			return err
		}
		if strings.Contains(string(body), "p2p/hybridconn") {
			offenders = append(offenders, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(offenders) != 0 {
		t.Fatalf("live code imports the hybrid handshake: %s", strings.Join(offenders, ", "))
	}
}

func TestProductionHandshakeHasNoFallbackSymbol(t *testing.T) {
	root := moduleRoot(t)
	dir := filepath.Join(root, "p2p", "hybridconn")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		body, err := os.ReadFile(filepath.Join(dir, entry.Name())) //nolint:gosec // G304: path is a file in this package
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(body), "MakeSecretConnection") {
			t.Fatalf("%s mentions the classical handshake entry point", entry.Name())
		}
	}
}

type badSigner struct {
	crypto.PrivKey
}

func (k badSigner) Sign(msg []byte) ([]byte, error) {
	sig, err := k.PrivKey.Sign(msg)
	if err != nil {
		return nil, err
	}
	out := bytes.Clone(sig)
	out[len(out)-1] ^= 1
	return out, nil
}

type flipSecondWrite struct {
	io.ReadWriteCloser
	writes int
}

func (f *flipSecondWrite) Write(p []byte) (int, error) {
	f.writes++
	if f.writes == 2 && len(p) > 0 {
		q := bytes.Clone(p)
		q[len(q)-1] ^= 1
		return f.ReadWriteCloser.Write(q)
	}
	return f.ReadWriteCloser.Write(p)
}

type pipeConn struct {
	*io.PipeReader
	*io.PipeWriter
}

func (p pipeConn) Close() error {
	err1 := p.PipeWriter.Close()
	err2 := p.PipeReader.Close()
	if err1 != nil {
		return err1
	}
	return err2
}

func netPipe(t *testing.T) (pipeConn, pipeConn) {
	t.Helper()
	ar, aw := io.Pipe()
	br, bw := io.Pipe()
	return pipeConn{PipeReader: ar, PipeWriter: bw}, pipeConn{PipeReader: br, PipeWriter: aw}
}

func speakHonest(conn io.ReadWriteCloser, priv crypto.PrivKey) error {
	sigFrom := func(ch []byte) ([]byte, crypto.PubKey, error) {
		sig, err := priv.Sign(ch)
		if err != nil {
			return nil, nil, err
		}
		return sig, priv.PubKey(), nil
	}
	return speak(conn, priv, sigFrom)
}

func speakWithAuth(conn io.ReadWriteCloser, priv crypto.PrivKey, pub crypto.PubKey, sig []byte) error {
	return speak(conn, priv, func([]byte) ([]byte, crypto.PubKey, error) {
		return sig, pub, nil
	})
}

func speak(conn io.ReadWriteCloser, priv crypto.PrivKey, auth func([]byte) ([]byte, crypto.PubKey, error)) error {
	defer func() { _ = conn.Close() }()
	if _, err := requireNodeKey(priv); err != nil {
		return err
	}
	s, err := newSession()
	if err != nil {
		return err
	}
	offer, err := s.offer()
	if err != nil {
		return err
	}
	remoteOffer, err := exchangeFrame(conn, offer)
	if err != nil {
		return err
	}
	if err := s.acceptOffer(remoteOffer); err != nil {
		return err
	}
	ctMsg, err := s.encapsulate()
	if err != nil {
		return err
	}
	remoteCT, err := exchangeFrame(conn, ctMsg)
	if err != nil {
		return err
	}
	if err := s.acceptCiphertext(remoteCT); err != nil {
		return err
	}
	sc, err := newConn(conn, s.recvKey, s.sendKey)
	if err != nil {
		return err
	}
	sig, pub, err := auth(s.challenge)
	if err != nil {
		return err
	}
	peerPub, peerSig, err := exchangeAuth(sc, pub, sig)
	if err != nil {
		return err
	}
	if err := verifyRemote(peerPub, peerSig, s.challenge); err != nil {
		return err
	}
	return nil
}

func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		body, err := os.ReadFile(filepath.Join(dir, "go.mod")) //nolint:gosec // G304: path is go.mod while walking to the module root
		if err == nil && bytes.Contains(body, []byte("module github.com/fluentum-chain/fluentum\n")) {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("module root not found")
		}
		dir = parent
	}
}
