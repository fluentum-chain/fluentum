package hybridconn

import (
	"bytes"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	"github.com/cometbft/cometbft/crypto"
	"github.com/cometbft/cometbft/crypto/ed25519"
	cmtconn "github.com/cometbft/cometbft/p2p/conn"
	tmp2p "github.com/cometbft/cometbft/proto/tendermint/p2p"
)

func TestPQNodeKeyGenerateSignVerifyAndPeerID(t *testing.T) {
	k1, err := GeneratePQNodeKey(nil)
	if err != nil {
		t.Fatalf("GeneratePQNodeKey: %v", err)
	}
	if got := len(k1.PublicKeyBytes()); got != PQPubKeySize {
		t.Fatalf("public key size = %d, want %d", got, PQPubKeySize)
	}

	// Peer ID is 40 lowercase hex chars (20 bytes) and deterministic.
	pid := k1.PeerID()
	if len(pid) != 40 {
		t.Fatalf("peer ID len = %d, want 40", len(pid))
	}
	if _, err := hex.DecodeString(pid); err != nil {
		t.Fatalf("peer ID not valid hex: %v", err)
	}
	derived, err := PQPeerID(k1.PublicKeyBytes())
	if err != nil || derived != pid {
		t.Fatalf("PQPeerID mismatch: got %q err %v, want %q", derived, err, pid)
	}
	if _, err := PQPeerID([]byte("too-short")); !errors.Is(err, ErrPQNodeKey) {
		t.Fatalf("PQPeerID(short) err = %v, want ErrPQNodeKey", err)
	}

	// Deterministic seed expansion.
	seed := bytes.Repeat([]byte{0x42}, PQSeedSize)
	s1, err := NewPQNodeKeyFromSeed(seed)
	if err != nil {
		t.Fatalf("NewPQNodeKeyFromSeed(1): %v", err)
	}
	s2, err := NewPQNodeKeyFromSeed(seed)
	if err != nil {
		t.Fatalf("NewPQNodeKeyFromSeed(2): %v", err)
	}
	if !bytes.Equal(s1.PublicKeyBytes(), s2.PublicKeyBytes()) || s1.PeerID() != s2.PeerID() {
		t.Fatalf("seed expansion not deterministic")
	}
	if _, err := NewPQNodeKeyFromSeed([]byte{1, 2, 3}); !errors.Is(err, ErrPQNodeKey) {
		t.Fatalf("NewPQNodeKeyFromSeed(short) err = %v, want ErrPQNodeKey", err)
	}

	// Sign and verify.
	msg := []byte("fluentum p2p handshake transcript challenge")
	sig, err := k1.Sign(msg)
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	if len(sig) != PQSigSize {
		t.Fatalf("sig size = %d, want %d", len(sig), PQSigSize)
	}
	if err := VerifyPQSignature(k1.PublicKeyBytes(), msg, sig); err != nil {
		t.Fatalf("VerifyPQSignature valid: %v", err)
	}

	// Tampered message fails.
	badMsg := append([]byte(nil), msg...)
	badMsg[0] ^= 0xff
	if err := VerifyPQSignature(k1.PublicKeyBytes(), badMsg, sig); !errors.Is(err, ErrPQPeerIdentity) {
		t.Fatalf("VerifyPQSignature(bad msg) = %v, want ErrPQPeerIdentity", err)
	}

	// Tampered signature fails.
	badSig := append([]byte(nil), sig...)
	badSig[len(badSig)-1] ^= 0x01
	if err := VerifyPQSignature(k1.PublicKeyBytes(), msg, badSig); !errors.Is(err, ErrPQPeerIdentity) {
		t.Fatalf("VerifyPQSignature(bad sig) = %v, want ErrPQPeerIdentity", err)
	}

	// Wrong public key fails.
	if err := VerifyPQSignature(s1.PublicKeyBytes(), msg, sig); !errors.Is(err, ErrPQPeerIdentity) {
		t.Fatalf("VerifyPQSignature(wrong key) = %v, want ErrPQPeerIdentity", err)
	}

	// Domain separation: a signature made with empty context or consensus context must fail.
	wrongCtxSig := make([]byte, PQSigSize)
	if err := mldsa65.SignTo(k1.priv, msg, []byte("fluentum/hybrid/1"), false, wrongCtxSig); err != nil {
		t.Fatalf("mldsa65.SignTo(wrong ctx): %v", err)
	}
	if err := VerifyPQSignature(k1.PublicKeyBytes(), msg, wrongCtxSig); !errors.Is(err, ErrPQPeerIdentity) {
		t.Fatalf("VerifyPQSignature(consensus ctx) = %v, want ErrPQPeerIdentity", err)
	}
}

func TestPQNodeKeyPersistence(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pq_node_key.json")

	k1, err := LoadOrGenPQNodeKey(path)
	if err != nil {
		t.Fatalf("LoadOrGenPQNodeKey(create): %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("key file permissions = %o, want 0600", perm)
	}

	k2, err := LoadOrGenPQNodeKey(path)
	if err != nil {
		t.Fatalf("LoadOrGenPQNodeKey(reload): %v", err)
	}
	if !bytes.Equal(k1.PublicKeyBytes(), k2.PublicKeyBytes()) || k1.PeerID() != k2.PeerID() {
		t.Fatalf("reloaded key mismatch")
	}

	// Corrupted peer_id must be rejected.
	raw, err := os.ReadFile(path) // #nosec G304 -- test file under t.TempDir()
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	corrupted := bytes.Replace(raw, []byte(k1.PeerID()), []byte("0000000000000000000000000000000000000000"), 1)
	badPath := filepath.Join(dir, "bad_pq_node_key.json")
	if err := os.WriteFile(badPath, corrupted, 0o600); err != nil { // #nosec G703 -- test file under t.TempDir()
		t.Fatalf("WriteFile: %v", err)
	}
	if _, err := LoadPQNodeKey(badPath); !errors.Is(err, ErrPQNodeKey) {
		t.Fatalf("LoadPQNodeKey(corrupted) = %v, want ErrPQNodeKey", err)
	}
}

func TestExtendedAuthBackwardCompatWithLegacyUnmarshal(t *testing.T) {
	edPriv := ed25519.GenPrivKey()
	pqKey, err := GeneratePQNodeKey(nil)
	if err != nil {
		t.Fatalf("GeneratePQNodeKey: %v", err)
	}
	challenge := bytes.Repeat([]byte{0xab}, 32)
	edSig, err := edPriv.Sign(challenge)
	if err != nil {
		t.Fatalf("ed sign: %v", err)
	}
	pqSig, err := pqKey.Sign(pqAuthChallenge(challenge, edPriv.PubKey().Bytes(), pqKey.PublicKeyBytes()))
	if err != nil {
		t.Fatalf("pq sign: %v", err)
	}

	wire, err := encodeExtendedAuth(edPriv.PubKey(), edSig, pqKey.PublicKeyBytes(), pqSig)
	if err != nil {
		t.Fatalf("encodeExtendedAuth: %v", err)
	}
	if len(wire) >= authMessageLimit {
		t.Fatalf("extended auth wire len = %d, must be < authMessageLimit (%d)", len(wire), authMessageLimit)
	}

	// Legacy CometBFT AuthSigMessage.Unmarshal must skip fields 3 and 4 cleanly.
	var legacy tmp2p.AuthSigMessage
	if err := legacy.Unmarshal(wire); err != nil {
		t.Fatalf("legacy AuthSigMessage.Unmarshal failed on extended auth: %v", err)
	}
	if !bytes.Equal(legacy.Sig, edSig) {
		t.Fatalf("legacy unmarshal sig mismatch")
	}

	// Extended decoder recovers all 4 fields.
	gotEdPub, gotEdSig, gotPQPub, gotPQSig, err := decodeExtendedAuth(wire)
	if err != nil {
		t.Fatalf("decodeExtendedAuth: %v", err)
	}
	if !gotEdPub.Equals(edPriv.PubKey()) || !bytes.Equal(gotEdSig, edSig) {
		t.Fatalf("decoded ed25519 auth mismatch")
	}
	if !bytes.Equal(gotPQPub, pqKey.PublicKeyBytes()) || !bytes.Equal(gotPQSig, pqSig) {
		t.Fatalf("decoded ML-DSA-65 auth mismatch")
	}
}

type pqHandResult struct {
	conn net.Conn
	pub  crypto.PubKey
	name string
	err  error
}

func runDualHandshake(
	t *testing.T,
	aPriv crypto.PrivKey, aMode string, aPQ *PQNodeKey, aPQMode string,
	bPriv crypto.PrivKey, bMode string, bPQ *PQNodeKey, bPQMode string,
) (pqHandResult, pqHandResult) {
	t.Helper()
	c1, c2 := net.Pipe()
	chA := make(chan pqHandResult, 1)
	chB := make(chan pqHandResult, 1)
	go func() {
		sc, pub, name, err := NegotiateWithPQIdentity(c1, aPriv, aMode, aPQ, aPQMode)
		chA <- pqHandResult{conn: sc, pub: pub, name: name, err: err}
	}()
	go func() {
		sc, pub, name, err := NegotiateWithPQIdentity(c2, bPriv, bMode, bPQ, bPQMode)
		chB <- pqHandResult{conn: sc, pub: pub, name: name, err: err}
	}()
	return <-chA, <-chB
}

func TestDualModePQIdentityNegotiation(t *testing.T) {
	aEd, bEd := ed25519.GenPrivKey(), ed25519.GenPrivKey()
	aPQ, err := GeneratePQNodeKey(nil)
	if err != nil {
		t.Fatalf("aPQ: %v", err)
	}
	bPQ, err := GeneratePQNodeKey(nil)
	if err != nil {
		t.Fatalf("bPQ: %v", err)
	}

	t.Run("preferred_to_preferred_upgrades_to_pq_identity", func(t *testing.T) {
		a, b := runDualHandshake(t, aEd, ModeRequired, aPQ, IdentityModePreferred, bEd, ModeRequired, bPQ, IdentityModePreferred)
		if a.err != nil || b.err != nil {
			t.Fatalf("handshake failed: a=%v b=%v", a.err, b.err)
		}
		defer func() { _ = a.conn.Close() }()
		defer func() { _ = b.conn.Close() }()

		if a.name != "hybrid+pq-id" || b.name != "hybrid+pq-id" {
			t.Fatalf("names = (%q, %q), want hybrid+pq-id", a.name, b.name)
		}
		ac := a.conn.(*Conn)
		bc := b.conn.(*Conn)
		if !ac.PeerPQAuthenticated() || !bc.PeerPQAuthenticated() {
			t.Fatalf("expected both sides PQ authenticated")
		}
		if ac.RemotePQPeerID() != bPQ.PeerID() || bc.RemotePQPeerID() != aPQ.PeerID() {
			t.Fatalf("remote PQ peer IDs mismatch")
		}
		if !ac.RemotePubKey().Equals(bEd.PubKey()) || !bc.RemotePubKey().Equals(aEd.PubKey()) {
			t.Fatalf("remote Ed25519 keys mismatch")
		}

		// Verify encrypted transport works after PQ identity auth.
		want := []byte("post-quantum authenticated payload")
		errCh := make(chan error, 1)
		go func() {
			_, err := ac.Write(want)
			errCh <- err
		}()
		got := make([]byte, len(want))
		if _, err := io.ReadFull(bc, got); err != nil {
			t.Fatalf("ReadFull: %v", err)
		}
		if err := <-errCh; err != nil {
			t.Fatalf("Write: %v", err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("payload mismatch")
		}
	})

	t.Run("required_to_required_and_required_to_preferred", func(t *testing.T) {
		a, b := runDualHandshake(t, aEd, ModeRequired, aPQ, IdentityModeRequired, bEd, ModeRequired, bPQ, IdentityModeRequired)
		if a.err != nil || b.err != nil {
			t.Fatalf("required<->required failed: a=%v b=%v", a.err, b.err)
		}
		_ = a.conn.Close()
		_ = b.conn.Close()

		a, b = runDualHandshake(t, aEd, ModeRequired, aPQ, IdentityModeRequired, bEd, ModeRequired, bPQ, IdentityModePreferred)
		if a.err != nil || b.err != nil {
			t.Fatalf("required<->preferred failed: a=%v b=%v", a.err, b.err)
		}
		_ = a.conn.Close()
		_ = b.conn.Close()
	})

	t.Run("preferred_falls_back_cleanly_with_legacy_ed25519_hybrid_peer", func(t *testing.T) {
		c1, c2 := net.Pipe()
		chNew := make(chan pqHandResult, 1)
		chLegacy := make(chan pqHandResult, 1)
		go func() {
			sc, pub, name, err := NegotiateWithPQIdentity(c1, aEd, ModeRequired, aPQ, IdentityModePreferred)
			chNew <- pqHandResult{conn: sc, pub: pub, name: name, err: err}
		}()
		go func() {
			// Legacy 4f937576 peer calling Negotiate (classical Ed25519 identity only).
			sc, pub, name, err := Negotiate(c2, bEd, ModeRequired)
			chLegacy <- pqHandResult{conn: sc, pub: pub, name: name, err: err}
		}()
		nRes, lRes := <-chNew, <-chLegacy
		if nRes.err != nil || lRes.err != nil {
			t.Fatalf("rolling-upgrade fallback failed: new=%v legacy=%v", nRes.err, lRes.err)
		}
		defer func() { _ = nRes.conn.Close() }()
		defer func() { _ = lRes.conn.Close() }()

		if nRes.name != "hybrid" {
			t.Fatalf("new peer handshake name = %q, want hybrid (fallback)", nRes.name)
		}
		nc := nRes.conn.(*Conn)
		if nc.PeerPQAuthenticated() || nc.RemotePQPeerID() != "" || nc.RemotePQPubKey() != nil {
			t.Fatalf("expected new peer to record classical fallback")
		}
		if !nRes.pub.Equals(bEd.PubKey()) || !lRes.pub.Equals(aEd.PubKey()) {
			t.Fatalf("ed25519 peer keys mismatch")
		}
	})

	t.Run("required_rejects_legacy_ed25519_only_peer", func(t *testing.T) {
		a, b := runDualHandshake(t, aEd, ModeRequired, aPQ, IdentityModeRequired, bEd, ModeRequired, nil, IdentityModeClassical)
		if !errors.Is(a.err, ErrPQIdentityRequired) {
			t.Fatalf("required peer err = %v, want ErrPQIdentityRequired", a.err)
		}
		if b.conn != nil {
			_ = b.conn.Close()
		}
	})

	t.Run("preferred_falls_back_with_classical_x25519_peer", func(t *testing.T) {
		c1, c2 := net.Pipe()
		chNew := make(chan pqHandResult, 1)
		chOld := make(chan error, 1)
		go func() {
			sc, pub, name, err := NegotiateWithPQIdentity(c1, aEd, ModePreferred, aPQ, IdentityModePreferred)
			chNew <- pqHandResult{conn: sc, pub: pub, name: name, err: err}
		}()
		go func() {
			sc, err := cmtconn.MakeSecretConnection(c2, bEd)
			if err == nil {
				_ = sc.Close()
			}
			chOld <- err
		}()
		nRes := <-chNew
		oldErr := <-chOld
		if nRes.err != nil || oldErr != nil {
			t.Fatalf("classical fallback failed: new=%v old=%v", nRes.err, oldErr)
		}
		defer func() { _ = nRes.conn.Close() }()
		if nRes.name != "classical" {
			t.Fatalf("name = %q, want classical", nRes.name)
		}
	})

	t.Run("required_rejects_classical_x25519_peer", func(t *testing.T) {
		c1, c2 := net.Pipe()
		chNew := make(chan pqHandResult, 1)
		go func() {
			sc, pub, name, err := NegotiateWithPQIdentity(c1, aEd, ModePreferred, aPQ, IdentityModeRequired)
			chNew <- pqHandResult{conn: sc, pub: pub, name: name, err: err}
		}()
		go func() {
			sc, err := cmtconn.MakeSecretConnection(c2, bEd)
			if err == nil {
				_ = sc.Close()
			}
		}()
		nRes := <-chNew
		if !errors.Is(nRes.err, ErrPQIdentityRequired) {
			t.Fatalf("required vs classical X25519 err = %v, want ErrPQIdentityRequired", nRes.err)
		}
	})

	t.Run("nil_pq_key_rejected_when_pq_mode_enabled", func(t *testing.T) {
		c1, c2 := net.Pipe()
		defer func() { _ = c2.Close() }()
		_, _, _, err := NegotiateWithPQIdentity(c1, aEd, ModeRequired, nil, IdentityModePreferred)
		if !errors.Is(err, ErrPQNodeKey) {
			t.Fatalf("nil pqKey err = %v, want ErrPQNodeKey", err)
		}
	})
}

func TestTamperedPQSignatureRejectedEvenInPreferredMode(t *testing.T) {
	aEd, bEd := ed25519.GenPrivKey(), ed25519.GenPrivKey()
	aPQ, _ := GeneratePQNodeKey(nil)
	bPQ, _ := GeneratePQNodeKey(nil)

	// Verify decode + verification rejects tampered PQ sig and partial PQ fields.
	challenge := bytes.Repeat([]byte{0x11}, 32)
	bEdSig, _ := bEd.Sign(challenge)
	bPQSig, _ := bPQ.Sign(pqAuthChallenge(challenge, bEd.PubKey().Bytes(), bPQ.PublicKeyBytes()))
	bPQSig[0] ^= 0xff

	wire, err := encodeExtendedAuth(bEd.PubKey(), bEdSig, bPQ.PublicKeyBytes(), bPQSig)
	if err != nil {
		t.Fatalf("encodeExtendedAuth: %v", err)
	}
	edPub, edSig, pqPub, pqSig, err := decodeExtendedAuth(wire)
	if err != nil {
		t.Fatalf("decodeExtendedAuth: %v", err)
	}
	if err := verifyRemote(edPub, edSig, challenge); err != nil {
		t.Fatalf("ed25519 should still verify: %v", err)
	}
	if err := VerifyPQSignature(pqPub, pqAuthChallenge(challenge, edPub.Bytes(), pqPub), pqSig); !errors.Is(err, ErrPQPeerIdentity) {
		t.Fatalf("tampered PQ sig err = %v, want ErrPQPeerIdentity", err)
	}

	// End-to-end keypath negotiation test.
	dir := t.TempDir()
	pathA := filepath.Join(dir, "a_pq.json")
	pathB := filepath.Join(dir, "b_pq.json")
	if err := aPQ.SaveAs(pathA); err != nil {
		t.Fatalf("SaveAs A: %v", err)
	}
	if err := bPQ.SaveAs(pathB); err != nil {
		t.Fatalf("SaveAs B: %v", err)
	}
	c1, c2 := net.Pipe()
	chA := make(chan pqHandResult, 1)
	chB := make(chan pqHandResult, 1)
	go func() {
		sc, pub, name, err := NegotiateWithPQIdentityKeyPath(c1, aEd, ModeRequired, IdentityModePreferred, pathA)
		chA <- pqHandResult{conn: sc, pub: pub, name: name, err: err}
	}()
	go func() {
		sc, pub, name, err := NegotiateWithPQIdentityKeyPath(c2, bEd, ModeRequired, IdentityModeRequired, pathB)
		chB <- pqHandResult{conn: sc, pub: pub, name: name, err: err}
	}()
	rA, rB := <-chA, <-chB
	if rA.err != nil || rB.err != nil {
		t.Fatalf("KeyPath negotiation failed: a=%v b=%v", rA.err, rB.err)
	}
	_ = rA.conn.Close()
	_ = rB.conn.Close()
	if rA.name != "hybrid+pq-id" || rB.name != "hybrid+pq-id" {
		t.Fatalf("KeyPath names = (%q, %q), want hybrid+pq-id", rA.name, rB.name)
	}
}

func TestPQNodeKeySaveAsEnforces0600OnExistingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pq_node_key.json")
	k, err := GeneratePQNodeKey(nil)
	if err != nil {
		t.Fatalf("GeneratePQNodeKey: %v", err)
	}
	if err := k.SaveAs(path); err != nil {
		t.Fatalf("SaveAs: %v", err)
	}
	if err := os.Chmod(path, 0o644); err != nil { // #nosec G302 -- intentionally testing SaveAs tightens loose permissions back to 0600
		t.Fatalf("Chmod: %v", err)
	}
	if err := k.SaveAs(path); err != nil {
		t.Fatalf("SaveAs(existing): %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("permissions after SaveAs over loose file = %04o, want 0600", perm)
	}
	loaded, err := LoadPQNodeKey(path)
	if err != nil || loaded.PeerID() != k.PeerID() {
		t.Fatalf("LoadPQNodeKey after rewrite: %v", err)
	}
	// No temporary files are left behind.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected only the key file, found %d entries", len(entries))
	}
}

func TestPQNodeKeyLoadRejectsGroupOrWorldAccessibleFile(t *testing.T) {
	dir := t.TempDir()
	for _, mode := range []os.FileMode{0o640, 0o604, 0o644, 0o660, 0o666} {
		path := filepath.Join(dir, "pq_node_key.json")
		k, err := GeneratePQNodeKey(nil)
		if err != nil {
			t.Fatalf("GeneratePQNodeKey: %v", err)
		}
		if err := k.SaveAs(path); err != nil {
			t.Fatalf("SaveAs: %v", err)
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Fatalf("Chmod: %v", err)
		}
		if _, err := LoadPQNodeKey(path); !errors.Is(err, ErrPQNodeKey) {
			t.Fatalf("LoadPQNodeKey(mode %04o) = %v, want ErrPQNodeKey", mode, err)
		}
		if _, err := LoadOrGenPQNodeKey(path); !errors.Is(err, ErrPQNodeKey) {
			t.Fatalf("LoadOrGenPQNodeKey(mode %04o) = %v, want ErrPQNodeKey (must not replace)", mode, err)
		}
		if err := os.Chmod(path, 0o400); err != nil {
			t.Fatalf("Chmod 0400: %v", err)
		}
		if _, err := LoadPQNodeKey(path); err != nil {
			t.Fatalf("LoadPQNodeKey(0400) = %v, want success", err)
		}
	}
}

func TestLoadOrGenPQNodeKeyConcurrentCallersConverge(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config", "pq_node_key.json")
	const n = 32
	ids := make([]string, n)
	errs := make([]error, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			k, err := LoadOrGenPQNodeKey(path)
			if err != nil {
				errs[i] = err
				return
			}
			ids[i] = k.PeerID()
		}(i)
	}
	close(start)
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("caller %d: %v", i, err)
		}
	}
	onDisk, err := LoadPQNodeKey(path)
	if err != nil {
		t.Fatalf("LoadPQNodeKey: %v", err)
	}
	for i, id := range ids {
		if id != onDisk.PeerID() {
			t.Fatalf("caller %d got peer id %s, on-disk key is %s", i, id, onDisk.PeerID())
		}
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected only the key file, found %d entries", len(entries))
	}
}
