package hybridconn

import (
	"crypto/mlkem"
	crand "crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	"github.com/cometbft/cometbft/crypto"
	cryptoenc "github.com/cometbft/cometbft/crypto/encoding"
	cmtconn "github.com/cometbft/cometbft/p2p/conn"
	tmp2p "github.com/cometbft/cometbft/proto/tendermint/p2p"
	"golang.org/x/crypto/nacl/box"
)

const (
	// IdentityModeClassical authenticates peers with Ed25519 only.
	IdentityModeClassical = "classical"
	// IdentityModePreferred sends an ML-DSA-65 node identity alongside Ed25519
	// and accepts peers that present either a valid ML-DSA-65 identity or
	// Ed25519 only (rolling-upgrade fallback). A malformed or invalid ML-DSA-65
	// signature is always rejected.
	IdentityModePreferred = "pq-identity-preferred"
	// IdentityModeRequired sends an ML-DSA-65 node identity alongside Ed25519
	// and rejects peers that do not present a valid ML-DSA-65 identity.
	IdentityModeRequired = "pq-identity-required"

	// PQSeedSize is the ML-DSA-65 seed length in bytes (32).
	PQSeedSize = mldsa65.SeedSize
	// PQPubKeySize is the ML-DSA-65 public key length in bytes (1952).
	PQPubKeySize = mldsa65.PublicKeySize
	// PQSigSize is the ML-DSA-65 signature length in bytes (3309).
	PQSigSize = mldsa65.SignatureSize

	pqKeyFileVersion   = 1
	pqKeyFileAlgorithm = "ml-dsa-65"
)

var (
	// pqIdentityContext domain-separates P2P node identity signatures from
	// consensus hybrid signatures ("fluentum/hybrid/1") and stock CometBFT
	// ML-DSA (empty context).
	pqIdentityContext = []byte("fluentum/p2p-identity/1")

	pqPeerIDDomain        = []byte("fluentum/p2p-pq-id/1\x00")
	pqAuthChallengeDomain = []byte("fluentum/p2p-pq-auth/1\x00")
)

// PQNodeKey is a persistent ML-DSA-65 P2P node identity key.
type PQNodeKey struct {
	seed     [PQSeedSize]byte
	priv     *mldsa65.PrivateKey
	pubBytes []byte
	peerID   string
}

type pqNodeKeyJSON struct {
	Version   int    `json:"version"`
	Algorithm string `json:"algorithm"`
	Seed      string `json:"seed"`
	PubKey    string `json:"pub_key"`
	PeerID    string `json:"peer_id"`
}

// GeneratePQNodeKey generates a fresh ML-DSA-65 P2P node identity key.
// If randReader is nil, crypto/rand.Reader is used.
func GeneratePQNodeKey(randReader io.Reader) (*PQNodeKey, error) {
	if randReader == nil {
		randReader = crand.Reader
	}
	var seed [PQSeedSize]byte
	if _, err := io.ReadFull(randReader, seed[:]); err != nil {
		return nil, fmt.Errorf("%w: read seed: %v", ErrPQNodeKey, err)
	}
	return NewPQNodeKeyFromSeed(seed[:])
}

// NewPQNodeKeyFromSeed deterministically expands a 32-byte seed into a PQNodeKey.
func NewPQNodeKeyFromSeed(seed []byte) (*PQNodeKey, error) {
	if len(seed) != PQSeedSize {
		return nil, fmt.Errorf("%w: seed length %d, want %d", ErrPQNodeKey, len(seed), PQSeedSize)
	}
	var seedArr [PQSeedSize]byte
	copy(seedArr[:], seed)
	pub, priv := mldsa65.NewKeyFromSeed(&seedArr)
	pubBytes, err := pub.MarshalBinary()
	if err != nil {
		return nil, fmt.Errorf("%w: marshal public key: %v", ErrPQNodeKey, err)
	}
	if len(pubBytes) != PQPubKeySize {
		return nil, fmt.Errorf("%w: public key length %d, want %d", ErrPQNodeKey, len(pubBytes), PQPubKeySize)
	}
	peerID, err := PQPeerID(pubBytes)
	if err != nil {
		return nil, err
	}
	return &PQNodeKey{
		seed:     seedArr,
		priv:     priv,
		pubBytes: pubBytes,
		peerID:   peerID,
	}, nil
}

// PublicKeyBytes returns a copy of the 1952-byte ML-DSA-65 public key.
func (k *PQNodeKey) PublicKeyBytes() []byte {
	if k == nil || len(k.pubBytes) != PQPubKeySize {
		return nil
	}
	return append([]byte(nil), k.pubBytes...)
}

// PeerID returns the canonical 40-hex-char PQ peer ID derived from the public key.
func (k *PQNodeKey) PeerID() string {
	if k == nil {
		return ""
	}
	return k.peerID
}

// Sign signs msg with ML-DSA-65 under the P2P node identity context.
func (k *PQNodeKey) Sign(msg []byte) ([]byte, error) {
	if k == nil || k.priv == nil || len(k.pubBytes) != PQPubKeySize {
		return nil, ErrPQNodeKey
	}
	sig := make([]byte, PQSigSize)
	if err := mldsa65.SignTo(k.priv, msg, pqIdentityContext, false, sig); err != nil {
		return nil, fmt.Errorf("%w: sign: %v", ErrPQNodeKey, err)
	}
	return sig, nil
}

// VerifyPQSignature verifies an ML-DSA-65 P2P node identity signature over msg.
func VerifyPQSignature(pubKeyBytes, msg, sig []byte) error {
	if len(pubKeyBytes) != PQPubKeySize || len(sig) != PQSigSize {
		return ErrPQPeerIdentity
	}
	var pub mldsa65.PublicKey
	if err := pub.UnmarshalBinary(pubKeyBytes); err != nil {
		return ErrPQPeerIdentity
	}
	if !mldsa65.Verify(&pub, msg, pqIdentityContext, sig) {
		return ErrPQPeerIdentity
	}
	return nil
}

// PQPeerID derives the canonical 20-byte (40-hex-char) PQ peer ID from an
// ML-DSA-65 public key, domain-separated from Ed25519 node IDs.
func PQPeerID(pubKeyBytes []byte) (string, error) {
	if len(pubKeyBytes) != PQPubKeySize {
		return "", fmt.Errorf("%w: public key length %d, want %d", ErrPQNodeKey, len(pubKeyBytes), PQPubKeySize)
	}
	h := sha256.New()
	_, _ = h.Write(pqPeerIDDomain)
	_, _ = h.Write(pubKeyBytes)
	sum := h.Sum(nil)
	return hex.EncodeToString(sum[:20]), nil
}

// marshal encodes the key file contents.
func (k *PQNodeKey) marshal() ([]byte, error) {
	if k == nil || k.priv == nil || len(k.pubBytes) != PQPubKeySize {
		return nil, ErrPQNodeKey
	}
	raw, err := json.MarshalIndent(pqNodeKeyJSON{
		Version:   pqKeyFileVersion,
		Algorithm: pqKeyFileAlgorithm,
		Seed:      base64.StdEncoding.EncodeToString(k.seed[:]),
		PubKey:    base64.StdEncoding.EncodeToString(k.pubBytes),
		PeerID:    k.peerID,
	}, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

func ensureKeyDir(filePath string) error {
	if dir := filepath.Dir(filePath); dir != "" && dir != "." {
		return os.MkdirAll(dir, 0o700)
	}
	return nil
}

// writeKeyTemp writes raw to a new temporary file in the same directory as
// filePath, forces mode 0600 on it (independent of the process umask), and
// syncs it. The caller links or renames the returned path into place.
func writeKeyTemp(filePath string, raw []byte) (string, error) {
	if err := ensureKeyDir(filePath); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(filepath.Dir(filePath), "."+filepath.Base(filePath)+".tmp-*")
	if err != nil {
		return "", err
	}
	name := f.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(name)
		}
	}()
	if _, err := f.Write(raw); err != nil {
		_ = f.Close()
		return "", err
	}
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		return "", err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	ok = true
	return name, nil
}

// SaveAs persists the PQNodeKey to filePath. It writes a temporary 0600 file
// in the same directory and renames it over filePath, so the result is always
// mode 0600 even when an existing file had looser permissions, and readers
// never observe a partially written key.
func (k *PQNodeKey) SaveAs(filePath string) error {
	raw, err := k.marshal()
	if err != nil {
		return err
	}
	tmp, err := writeKeyTemp(filePath, raw)
	if err != nil {
		return err
	}
	if err := os.Rename(tmp, filePath); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Chmod(filePath, 0o600)
}

// createExclusive writes the key to filePath only if filePath does not exist.
// The fully written 0600 temporary file is hard-linked into place, which fails
// with an error matching os.ErrExist when another writer created the file
// first. The published file is therefore always complete.
func (k *PQNodeKey) createExclusive(filePath string) error {
	raw, err := k.marshal()
	if err != nil {
		return err
	}
	tmp, err := writeKeyTemp(filePath, raw)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp) }()
	return os.Link(tmp, filePath)
}

// LoadPQNodeKey loads and validates a PQNodeKey from filePath. It refuses a
// key file that is readable or writable by group or other users.
func LoadPQNodeKey(filePath string) (*PQNodeKey, error) {
	info, err := os.Stat(filePath)
	if err != nil {
		return nil, err
	}
	if perm := info.Mode().Perm(); perm&0o077 != 0 {
		return nil, fmt.Errorf("%w: %s has permissions %04o; it must not be accessible by group or others (chmod 600 %s)", ErrPQNodeKey, filePath, perm, filePath)
	}
	raw, err := os.ReadFile(filePath) // #nosec G304 -- caller-supplied key file path, verified 0600 above
	if err != nil {
		return nil, err
	}
	var doc pqNodeKeyJSON
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("%w: decode file: %v", ErrPQNodeKey, err)
	}
	if doc.Version != pqKeyFileVersion || doc.Algorithm != pqKeyFileAlgorithm {
		return nil, fmt.Errorf("%w: unsupported version %d / algorithm %q", ErrPQNodeKey, doc.Version, doc.Algorithm)
	}
	seed, err := base64.StdEncoding.DecodeString(doc.Seed)
	if err != nil {
		return nil, fmt.Errorf("%w: decode seed: %v", ErrPQNodeKey, err)
	}
	key, err := NewPQNodeKeyFromSeed(seed)
	if err != nil {
		return nil, err
	}
	if doc.PubKey != "" {
		pubBytes, err := base64.StdEncoding.DecodeString(doc.PubKey)
		if err != nil || string(pubBytes) != string(key.pubBytes) {
			return nil, fmt.Errorf("%w: stored public key does not match seed", ErrPQNodeKey)
		}
	}
	if doc.PeerID != "" && doc.PeerID != key.peerID {
		return nil, fmt.Errorf("%w: stored peer_id %q does not match derived %q", ErrPQNodeKey, doc.PeerID, key.peerID)
	}
	return key, nil
}

// LoadOrGenPQNodeKey loads the PQNodeKey from filePath if it exists, or
// generates and saves a new one with 0600 permissions.
//
// Creation is atomic: the new key is published with a hard link that fails if
// the file already exists. Concurrent callers, in this process or others,
// therefore converge on the one key that was created first and never
// overwrite an existing key.
func LoadOrGenPQNodeKey(filePath string) (*PQNodeKey, error) {
	key, err := LoadPQNodeKey(filePath)
	if err == nil {
		return key, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	key, err = GeneratePQNodeKey(nil)
	if err != nil {
		return nil, err
	}
	switch err := key.createExclusive(filePath); {
	case err == nil:
		return key, nil
	case errors.Is(err, os.ErrExist):
		// Another caller created the key first. Load theirs.
		return LoadPQNodeKey(filePath)
	default:
		return nil, err
	}
}

// pqAuthChallenge binds the hybrid handshake transcript challenge, the Ed25519
// node public key, and the ML-DSA-65 node public key together so a quantum
// attacker who breaks Ed25519 cannot substitute or strip the PQ identity binding.
func pqAuthChallenge(challenge, edPubBytes, pqPubBytes []byte) []byte {
	h := sha256.New()
	_, _ = h.Write(pqAuthChallengeDomain)
	_, _ = h.Write(challenge)
	_, _ = h.Write(edPubBytes)
	_, _ = h.Write(pqPubBytes)
	return h.Sum(nil)
}

// encodeExtendedAuth encodes an AuthSigMessage (fields 1 and 2) and, when
// pqPub and pqSig are non-empty, appends protobuf fields 3 (pq_pub_key) and
// 4 (pq_sig). Existing peers that only unmarshal tmp2p.AuthSigMessage skip
// unknown fields 3 and 4, keeping the wire format backward-compatible.
func encodeExtendedAuth(edPub crypto.PubKey, edSig, pqPub, pqSig []byte) ([]byte, error) {
	pbpk, err := cryptoenc.PubKeyToProto(edPub)
	if err != nil {
		return nil, err
	}
	baseMsg := &tmp2p.AuthSigMessage{PubKey: pbpk, Sig: edSig}
	baseBytes, err := baseMsg.Marshal()
	if err != nil {
		return nil, err
	}
	if len(pqPub) == 0 && len(pqSig) == 0 {
		return baseBytes, nil
	}
	out := make([]byte, 0, len(baseBytes)+len(pqPub)+len(pqSig)+16)
	out = append(out, baseBytes...)
	var tmp [binary.MaxVarintLen64]byte
	if len(pqPub) > 0 {
		out = append(out, (3<<3)|2) // field 3, wire type 2 (bytes)
		n := binary.PutUvarint(tmp[:], uint64(len(pqPub)))
		out = append(out, tmp[:n]...)
		out = append(out, pqPub...)
	}
	if len(pqSig) > 0 {
		out = append(out, (4<<3)|2) // field 4, wire type 2 (bytes)
		n := binary.PutUvarint(tmp[:], uint64(len(pqSig)))
		out = append(out, tmp[:n]...)
		out = append(out, pqSig...)
	}
	return out, nil
}

// decodeExtendedAuth parses an AuthSigMessage plus optional protobuf fields
// 3 (pq_pub_key) and 4 (pq_sig).
func decodeExtendedAuth(body []byte) (edPub crypto.PubKey, edSig, pqPub, pqSig []byte, err error) {
	var baseMsg tmp2p.AuthSigMessage
	if err := baseMsg.Unmarshal(body); err != nil {
		return nil, nil, nil, nil, err
	}
	edPub, err = cryptoenc.PubKeyFromProto(baseMsg.PubKey)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	edSig = append([]byte(nil), baseMsg.Sig...)

	var sawPQPub, sawPQSig bool
	i := 0
	for i < len(body) {
		tag, n := binary.Uvarint(body[i:])
		if n <= 0 {
			return nil, nil, nil, nil, fmt.Errorf("%w: auth tag", ErrFormat)
		}
		i += n
		fieldNum := tag >> 3
		wireType := tag & 7
		if wireType != 2 {
			return nil, nil, nil, nil, fmt.Errorf("%w: auth wire type", ErrFormat)
		}
		ln, n := binary.Uvarint(body[i:])
		if n <= 0 {
			return nil, nil, nil, nil, fmt.Errorf("%w: auth length", ErrFormat)
		}
		i += n
		remain := len(body) - i
		if ln > uint64(remain) { //nolint:gosec // G115: remain is non-negative
			return nil, nil, nil, nil, fmt.Errorf("%w: auth truncated", ErrFormat)
		}
		nln := int(ln) //nolint:gosec // G115: bounded by remain
		val := body[i : i+nln]
		i += nln
		switch fieldNum {
		case 1, 2:
			// Already unmarshaled into baseMsg.
		case 3:
			if sawPQPub {
				return nil, nil, nil, nil, ErrPQPeerIdentity
			}
			sawPQPub = true
			pqPub = append([]byte(nil), val...)
		case 4:
			if sawPQSig {
				return nil, nil, nil, nil, ErrPQPeerIdentity
			}
			sawPQSig = true
			pqSig = append([]byte(nil), val...)
		default:
			// Ignore future optional fields for forward compatibility.
		}
	}
	return edPub, edSig, pqPub, pqSig, nil
}

func exchangeExtendedAuth(sc *Conn, edPub crypto.PubKey, edSig, pqPub, pqSig []byte) (crypto.PubKey, []byte, []byte, []byte, error) {
	payload, err := encodeExtendedAuth(edPub, edSig, pqPub, pqSig)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	type result struct {
		edPub crypto.PubKey
		edSig []byte
		pqPub []byte
		pqSig []byte
		err   error
	}
	readCh := make(chan result, 1)
	writeCh := make(chan error, 1)
	go func() {
		writeCh <- writeDelimited(sc, payload)
	}()
	go func() {
		raw, err := readDelimited(sc, authMessageLimit)
		if err != nil {
			readCh <- result{err: err}
			return
		}
		pEdPub, pEdSig, pPQPub, pPQSig, err := decodeExtendedAuth(raw)
		if err != nil {
			readCh <- result{err: err}
			return
		}
		readCh <- result{edPub: pEdPub, edSig: pEdSig, pqPub: pPQPub, pqSig: pPQSig}
	}()
	werr := <-writeCh
	r := <-readCh
	if werr != nil {
		return nil, nil, nil, nil, werr
	}
	if r.err != nil {
		return nil, nil, nil, nil, r.err
	}
	return r.edPub, r.edSig, r.pqPub, r.pqSig, nil
}

// NegotiateWithPQIdentity runs the peer handshake selected by handshakeMode
// ("hybrid-preferred" or "hybrid-required") with the PQ node identity policy
// selected by pqMode ("", "classical", "pq-identity-preferred", or
// "pq-identity-required").
//
// On error, NegotiateWithPQIdentity closes conn.
func NegotiateWithPQIdentity(
	conn io.ReadWriteCloser,
	locPrivKey crypto.PrivKey,
	handshakeMode string,
	pqKey *PQNodeKey,
	pqMode string,
) (net.Conn, crypto.PubKey, string, error) {
	sc, pub, name, err := negotiateWithPQ(conn, locPrivKey, handshakeMode, pqKey, pqMode)
	if err != nil {
		_ = conn.Close()
		return nil, nil, "", err
	}
	return sc, pub, name, nil
}

var (
	pqKeyCacheMu sync.Mutex
	pqKeyCache   = map[string]*PQNodeKey{}
)

// NegotiateWithPQIdentityKeyPath loads (or generates on first use) the
// ML-DSA-65 node key at pqKeyPath when pqMode requires it, caches it per path,
// and runs NegotiateWithPQIdentity.
func NegotiateWithPQIdentityKeyPath(
	conn io.ReadWriteCloser,
	locPrivKey crypto.PrivKey,
	handshakeMode string,
	pqMode string,
	pqKeyPath string,
) (net.Conn, crypto.PubKey, string, error) {
	var pqKey *PQNodeKey
	switch pqMode {
	case "", IdentityModeClassical:
		// No PQ key needed.
	case IdentityModePreferred, IdentityModeRequired:
		if pqKeyPath == "" {
			_ = conn.Close()
			return nil, nil, "", fmt.Errorf("%w: empty pq_node_key path", ErrPQNodeKey)
		}
		var err error
		pqKey, err = loadCachedPQNodeKey(pqKeyPath)
		if err != nil {
			_ = conn.Close()
			return nil, nil, "", err
		}
	default:
		_ = conn.Close()
		return nil, nil, "", fmt.Errorf("%w: pq identity mode %q", ErrFormat, pqMode)
	}
	return NegotiateWithPQIdentity(conn, locPrivKey, handshakeMode, pqKey, pqMode)
}

func loadCachedPQNodeKey(path string) (*PQNodeKey, error) {
	pqKeyCacheMu.Lock()
	defer pqKeyCacheMu.Unlock()
	if k, ok := pqKeyCache[path]; ok {
		return k, nil
	}
	k, err := LoadOrGenPQNodeKey(path)
	if err != nil {
		return nil, err
	}
	pqKeyCache[path] = k
	return k, nil
}

func negotiateWithPQ(
	conn io.ReadWriteCloser,
	locPrivKey crypto.PrivKey,
	mode string,
	pqKey *PQNodeKey,
	pqMode string,
) (net.Conn, crypto.PubKey, string, error) {
	switch mode {
	case ModePreferred, ModeRequired:
	default:
		return nil, nil, "", fmt.Errorf("%w: mode %q", ErrFormat, mode)
	}
	usePQ := false
	switch pqMode {
	case "", IdentityModeClassical:
	case IdentityModePreferred, IdentityModeRequired:
		if pqKey == nil || pqKey.priv == nil || len(pqKey.pubBytes) != PQPubKeySize {
			return nil, nil, "", ErrPQNodeKey
		}
		usePQ = true
	default:
		return nil, nil, "", fmt.Errorf("%w: pq identity mode %q", ErrFormat, pqMode)
	}
	locPub, err := requireNodeKey(locPrivKey)
	if err != nil {
		return nil, nil, "", err
	}
	xPub, xPriv, err := box.GenerateKey(crand.Reader)
	if err != nil {
		return nil, nil, "", err
	}
	defer clear(xPriv[:])
	dk, err := mlkem.GenerateKey768()
	if err != nil {
		return nil, nil, "", err
	}
	ek := dk.EncapsulationKey().Bytes()
	offer := encodeProtoOffer(xPub, ek)
	remote, err := exchangeDelimited(conn, offer)
	if err != nil {
		return nil, nil, "", err
	}
	peerX, peerEK, err := parseProtoOffer(remote)
	if err != nil {
		return nil, nil, "", err
	}
	if len(peerEK) == 0 {
		if mode == ModeRequired {
			return nil, nil, "", ErrClassicalPeer
		}
		if pqMode == IdentityModeRequired {
			return nil, nil, "", ErrPQIdentityRequired
		}
		sc, err := cmtconn.FinishSecretConnection(conn, locPrivKey, xPub, xPriv, &peerX)
		if err != nil {
			return nil, nil, "", err
		}
		return sc, sc.RemotePubKey(), sc.HandshakeName(), nil
	}

	s := &session{xPub: *xPub, dk: dk, ek: append([]byte(nil), ek...)}
	if err := s.acceptNegotiated(peerX, peerEK, xPriv); err != nil {
		return nil, nil, "", err
	}
	ctMsg, err := s.encapsulate()
	if err != nil {
		return nil, nil, "", err
	}
	remoteCT, err := exchangeFrame(conn, ctMsg)
	if err != nil {
		if errors.Is(err, errUnexpectedFrameLength) {
			return nil, nil, "", fmt.Errorf("%w: the peer continued with the classical handshake", ErrModeMismatch)
		}
		return nil, nil, "", err
	}
	if err := s.acceptCiphertext(remoteCT); err != nil {
		return nil, nil, "", err
	}
	sc, err := newConn(conn, s.recvKey, s.sendKey)
	clear(s.recvKey)
	clear(s.sendKey)
	if err != nil {
		return nil, nil, "", err
	}
	edSig, err := locPrivKey.Sign(s.challenge)
	if err != nil {
		return nil, nil, "", err
	}
	if len(edSig) != nodeSigSize {
		return nil, nil, "", ErrNodeKey
	}

	var locPQPub, locPQSig []byte
	if usePQ {
		locPQPub = pqKey.PublicKeyBytes()
		pqChallenge := pqAuthChallenge(s.challenge, locPub.Bytes(), locPQPub)
		locPQSig, err = pqKey.Sign(pqChallenge)
		if err != nil {
			return nil, nil, "", err
		}
	}

	peerEdPub, peerEdSig, peerPQPub, peerPQSig, err := exchangeExtendedAuth(sc, locPub, edSig, locPQPub, locPQSig)
	if err != nil {
		return nil, nil, "", err
	}
	if err := verifyRemote(peerEdPub, peerEdSig, s.challenge); err != nil {
		return nil, nil, "", err
	}

	// Evaluate peer's optional ML-DSA-65 identity binding.
	hasPQPub := len(peerPQPub) > 0
	hasPQSig := len(peerPQSig) > 0
	switch {
	case hasPQPub != hasPQSig:
		// Partial PQ auth fields are always malformed/tampered.
		return nil, nil, "", ErrPQPeerIdentity
	case hasPQPub && hasPQSig:
		// Verify ML-DSA-65 signature whenever the peer presents one, even in
		// preferred mode, so a tampered PQ identity never silently falls back.
		peerPQChallenge := pqAuthChallenge(s.challenge, peerEdPub.Bytes(), peerPQPub)
		if err := VerifyPQSignature(peerPQPub, peerPQChallenge, peerPQSig); err != nil {
			return nil, nil, "", err
		}
		peerPQID, err := PQPeerID(peerPQPub)
		if err != nil {
			return nil, nil, "", ErrPQPeerIdentity
		}
		sc.remotePQPub = peerPQPub
		sc.remotePQID = peerPQID
		sc.pqAuthenticated = true
	default:
		// Peer presented classical Ed25519 identity only.
		if pqMode == IdentityModeRequired {
			return nil, nil, "", ErrPQIdentityRequired
		}
	}

	sc.remote = peerEdPub
	return sc, peerEdPub, sc.HandshakeName(), nil
}
