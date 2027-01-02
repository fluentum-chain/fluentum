// Command fluentum-remote-signer runs a CometBFT privval remote signing daemon
// using Fluentum's forked CometBFT privval protocol and post-quantum consensus
// keys (cometbft/PubKeyHybridEd25519MlDsa65 and cometbft/PubKeyPureMlDsa65).
package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/cometbft/cometbft/crypto"
	"github.com/cometbft/cometbft/libs/log"
	cmtnet "github.com/cometbft/cometbft/libs/net"
	"github.com/cometbft/cometbft/lp2p"
	"github.com/cometbft/cometbft/p2p"
	p2pconn "github.com/cometbft/cometbft/p2p/conn"
	"github.com/cometbft/cometbft/privval"
	privvalproto "github.com/cometbft/cometbft/proto/tendermint/privval"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	"github.com/cometbft/cometbft/types"
	"github.com/libp2p/go-libp2p/core/peer"
	libp2pnoise "github.com/libp2p/go-libp2p/p2p/security/noise"

	// Register Fluentum hybrid (Ed25519+ML-DSA-65) and pure (ML-DSA-65) consensus
	// key types with CometBFT's JSON codec, proto hooks, and raise MaxSignatureSize.
	_ "github.com/fluentum-chain/fluentum/crypto/cometkey"
	_ "github.com/fluentum-chain/fluentum/crypto/wire"
)

const defaultMaxHeightJump int64 = 1_000_000

type config struct {
	Addr          string
	ChainID       string
	KeyFile       string
	StateFile     string
	SecretConnKey string
	PeerPubKey    string
	MinHeight     int64
	MaxHeightJump int64
	DialTimeout   time.Duration
	RetryWait     time.Duration
}

// connTracker holds the currently active connection so shutdown or protocol
// desynchronization unblocks and closes it immediately.
type connTracker struct {
	mu   sync.Mutex
	conn net.Conn
}

func (ct *connTracker) Set(c net.Conn) {
	ct.mu.Lock()
	ct.conn = c
	ct.mu.Unlock()
}

func (ct *connTracker) Close() {
	ct.mu.Lock()
	c := ct.conn
	ct.conn = nil
	ct.mu.Unlock()
	if c != nil {
		_ = c.Close()
	}
}

// reconnectOnEOFConn wraps a net.Conn so that when the peer closes the socket
// or a read error occurs, Read returns a timeout-typed error so CometBFT's
// signerEndpoint drops the dead connection and redials cleanly.
type reconnectOnEOFConn struct {
	net.Conn
}

type reconnectErr struct {
	err error
}

func (e reconnectErr) Error() string   { return e.err.Error() }
func (e reconnectErr) Unwrap() error   { return e.err }
func (e reconnectErr) Timeout() bool   { return true }
func (e reconnectErr) Temporary() bool { return true }

func (c *reconnectOnEOFConn) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	if err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) || errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.EPIPE) {
			_ = c.Conn.Close()
			return n, reconnectErr{err: err}
		}
	}
	return n, err
}

func checkStrictFilePerms(path, label string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("lstat %s %q: %w", label, path, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%s %q must not be a symlink", label, path)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s %q is not a regular file", label, path)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("%s %q has overly permissive mode %04o (require 0600 or 0400)", label, path, info.Mode().Perm())
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok && st.Nlink > 1 {
		return fmt.Errorf("%s %q has %d hardlinks (must be 1)", label, path, st.Nlink)
	}
	return nil
}

type signerLocks struct {
	keyFD    *os.File
	stateFD  *os.File
	lockPath string
}

func (l *signerLocks) Close() {
	if l.stateFD != nil {
		_ = syscall.Flock(int(l.stateFD.Fd()), syscall.LOCK_UN)
		_ = l.stateFD.Close()
	}
	if l.keyFD != nil {
		_ = syscall.Flock(int(l.keyFD.Fd()), syscall.LOCK_UN)
		_ = l.keyFD.Close()
	}
}

// openAndLockKeyFile opens keyFile with O_NOFOLLOW, acquires an exclusive
// non-blocking flock on its inode, and re-verifies inode, nlink=1, regular
// file, and 0600/0400 permissions after locking.
func openAndLockKeyFile(keyFile string) (*os.File, error) {
	fd, err := syscall.Open(keyFile, syscall.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, fmt.Errorf("open key file (O_NOFOLLOW) %q: %w", keyFile, err)
	}
	keyFD := os.NewFile(uintptr(fd), keyFile)
	if err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = keyFD.Close()
		return nil, fmt.Errorf("another signer already holds key lock on %q: %w", keyFile, err)
	}

	var fdStat, pathStat syscall.Stat_t
	if err := syscall.Fstat(fd, &fdStat); err != nil {
		_ = syscall.Flock(fd, syscall.LOCK_UN)
		_ = keyFD.Close()
		return nil, fmt.Errorf("fstat key file %q: %w", keyFile, err)
	}
	if err := syscall.Lstat(keyFile, &pathStat); err != nil {
		_ = syscall.Flock(fd, syscall.LOCK_UN)
		_ = keyFD.Close()
		return nil, fmt.Errorf("post-lock lstat key file %q: %w", keyFile, err)
	}
	if fdStat.Dev != pathStat.Dev || fdStat.Ino != pathStat.Ino {
		_ = syscall.Flock(fd, syscall.LOCK_UN)
		_ = keyFD.Close()
		return nil, fmt.Errorf("key file %q inode changed during lock acquisition", keyFile)
	}
	if fdStat.Mode&syscall.S_IFMT != syscall.S_IFREG {
		_ = syscall.Flock(fd, syscall.LOCK_UN)
		_ = keyFD.Close()
		return nil, fmt.Errorf("key file %q is not a regular file", keyFile)
	}
	if fdStat.Mode&0o077 != 0 {
		_ = syscall.Flock(fd, syscall.LOCK_UN)
		_ = keyFD.Close()
		return nil, fmt.Errorf("key file %q has overly permissive mode %04o after lock", keyFile, fdStat.Mode&0o777)
	}
	if fdStat.Nlink > 1 {
		_ = syscall.Flock(fd, syscall.LOCK_UN)
		_ = keyFD.Close()
		return nil, fmt.Errorf("key file %q has %d hardlinks (must be 1)", keyFile, fdStat.Nlink)
	}
	return keyFD, nil
}

// openAndLockStateLockFile opens lockPath with O_NOFOLLOW (rejecting symlinked
// lock files), acquires an exclusive non-blocking flock, and verifies regular
// file + nlink=1.
func openAndLockStateLockFile(lockPath string) (*os.File, error) {
	fd, err := syscall.Open(lockPath, syscall.O_CREAT|syscall.O_RDWR|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open state lock file (O_NOFOLLOW) %q: %w", lockPath, err)
	}
	stateFD := os.NewFile(uintptr(fd), lockPath)
	if err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = stateFD.Close()
		return nil, fmt.Errorf("another signer already holds lock %q: %w", lockPath, err)
	}
	var st syscall.Stat_t
	if err := syscall.Fstat(fd, &st); err != nil {
		_ = syscall.Flock(fd, syscall.LOCK_UN)
		_ = stateFD.Close()
		return nil, fmt.Errorf("fstat lock file %q: %w", lockPath, err)
	}
	if st.Mode&syscall.S_IFMT != syscall.S_IFREG || st.Nlink > 1 {
		_ = syscall.Flock(fd, syscall.LOCK_UN)
		_ = stateFD.Close()
		return nil, fmt.Errorf("lock file %q must be a regular non-hardlinked file", lockPath)
	}
	_ = stateFD.Truncate(0)
	_, _ = fmt.Fprintf(stateFD, "pid=%d\n", os.Getpid())
	_ = stateFD.Sync()
	return stateFD, nil
}

// acquireSignerLocks acquires exclusive non-blocking flocks on BOTH:
//  1. the open priv_validator_key.json inode (O_NOFOLLOW + post-lock recheck), and
//  2. filepath.EvalSymlinks(stateFile) + ".lock" (O_NOFOLLOW).
func acquireSignerLocks(keyFile, stateFile string) (*signerLocks, error) {
	keyFD, err := openAndLockKeyFile(keyFile)
	if err != nil {
		return nil, err
	}

	realState, err := filepath.EvalSymlinks(stateFile)
	if err != nil {
		_ = syscall.Flock(int(keyFD.Fd()), syscall.LOCK_UN)
		_ = keyFD.Close()
		return nil, fmt.Errorf("resolve canonical state file path %q: %w", stateFile, err)
	}
	lockPath := realState + ".lock"
	stateFD, err := openAndLockStateLockFile(lockPath)
	if err != nil {
		_ = syscall.Flock(int(keyFD.Fd()), syscall.LOCK_UN)
		_ = keyFD.Close()
		return nil, err
	}
	return &signerLocks{keyFD: keyFD, stateFD: stateFD, lockPath: lockPath}, nil
}

func parseEd25519PubKeyPin(raw string) ([]byte, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, errors.New("empty peer pubkey")
	}
	if len(s) == 64 {
		if bz, err := hex.DecodeString(s); err == nil && len(bz) == 32 {
			return bz, nil
		}
	}
	if bz, err := base64.StdEncoding.DecodeString(s); err == nil && len(bz) == 32 {
		return bz, nil
	}
	return nil, fmt.Errorf("invalid --peer-pubkey %q: expected 32-byte Ed25519 public key encoded as 64-char hex or base64", s)
}

func loadOrGenSecretConnKey(path string) (crypto.PrivKey, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("--secret-conn-key is required for tcp:// and noise:// transports")
	}
	if _, err := os.Lstat(path); err == nil {
		if err := checkStrictFilePerms(path, "secret conn key"); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("lstat secret conn key %q: %w", path, err)
	} else {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, fmt.Errorf("create secret conn key dir: %w", err)
		}
	}
	nk, err := p2p.LoadOrGenNodeKey(path)
	if err != nil {
		return nil, fmt.Errorf("load or generate secret conn key %q: %w", path, err)
	}
	_ = os.Chmod(path, 0o600)
	return nk.PrivKey, nil
}

func dialPinnedTCP(addr string, timeout time.Duration, scKey crypto.PrivKey, expectedPeerPubKey []byte) privval.SocketDialer {
	base := privval.DialTCPFn(addr, timeout, scKey)
	return func() (net.Conn, error) {
		conn, err := base()
		if err != nil {
			return nil, err
		}
		sc, ok := conn.(*p2pconn.SecretConnection)
		if !ok {
			_ = conn.Close()
			return nil, errors.New("privval: tcp dialer did not return a SecretConnection")
		}
		remotePub := sc.RemotePubKey()
		if remotePub == nil || !bytes.Equal(remotePub.Bytes(), expectedPeerPubKey) {
			_ = sc.Close()
			return nil, errors.New("privval: remote SecretConnection pubkey does not match --peer-pubkey pin")
		}
		return sc, nil
	}
}

func dialPinnedNoise(addr string, timeout time.Duration, scKey crypto.PrivKey) (privval.SocketDialer, error) {
	expectedPeer, hostport, err := privval.ParseNoiseAddr(addr)
	if err != nil {
		return nil, err
	}
	lpk, err := lp2p.PrivateKeyFromCosmosKey(scKey)
	if err != nil {
		return nil, fmt.Errorf("noise identity: %w", err)
	}
	tr, err := libp2pnoise.New(libp2pnoise.ID, lpk, nil)
	if err != nil {
		return nil, fmt.Errorf("noise transport: %w", err)
	}
	return func() (net.Conn, error) {
		rawConn, err := net.DialTimeout("tcp", hostport, timeout)
		if err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		secured, err := tr.SecureOutbound(ctx, rawConn, expectedPeer)
		if err != nil {
			_ = rawConn.Close()
			return nil, fmt.Errorf("privval: noise handshake/pin failed: %w", err)
		}
		if secured.RemotePeer() != expectedPeer {
			_ = secured.Close()
			return nil, fmt.Errorf("privval: remote noise peer %s does not match pinned %s", secured.RemotePeer(), expectedPeer)
		}
		return secured, nil
	}, nil
}

func buildDialer(cfg config, tracker *connTracker) (privval.SocketDialer, error) {
	wrap := func(base privval.SocketDialer) privval.SocketDialer {
		return func() (net.Conn, error) {
			conn, err := base()
			if err != nil {
				return nil, err
			}
			wrapped := &reconnectOnEOFConn{Conn: conn}
			tracker.Set(wrapped)
			return wrapped, nil
		}
	}

	if strings.HasPrefix(cfg.Addr, "noise://") {
		scKey, err := loadOrGenSecretConnKey(cfg.SecretConnKey)
		if err != nil {
			return nil, err
		}
		base, err := dialPinnedNoise(cfg.Addr, cfg.DialTimeout, scKey)
		if err != nil {
			return nil, err
		}
		return wrap(base), nil
	}

	proto, addr := cmtnet.ProtocolAndAddress(cfg.Addr)
	switch proto {
	case "unix":
		return wrap(privval.DialUnixFn(addr)), nil
	case "tcp":
		if strings.TrimSpace(cfg.SecretConnKey) == "" {
			return nil, errors.New("--secret-conn-key is required for tcp:// transport")
		}
		if strings.TrimSpace(cfg.PeerPubKey) == "" {
			return nil, errors.New("--peer-pubkey is required for tcp:// transport")
		}
		peerPin, err := parseEd25519PubKeyPin(cfg.PeerPubKey)
		if err != nil {
			return nil, err
		}
		scKey, err := loadOrGenSecretConnKey(cfg.SecretConnKey)
		if err != nil {
			return nil, err
		}
		return wrap(dialPinnedTCP(addr, cfg.DialTimeout, scKey, peerPin)), nil
	default:
		return nil, fmt.Errorf("unsupported privval address protocol %q in %q (use noise://, tcp://, or unix://)", proto, cfg.Addr)
	}
}

func validateKeyAndStateFiles(keyFile, stateFile string) error {
	if err := checkStrictFilePerms(keyFile, "key file"); err != nil {
		return err
	}
	if _, err := os.Lstat(stateFile); errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("state file %q does not exist (refusing to auto-initialize a zero high-watermark; initialize explicitly before starting)", stateFile)
	} else if err != nil {
		return fmt.Errorf("lstat state file %q: %w", stateFile, err)
	}
	if err := checkStrictFilePerms(stateFile, "state file"); err != nil {
		return err
	}
	// Strictly validate JSON schema (rejecting missing fields like "{}").
	if _, err := parseStateFile(stateFile); err != nil {
		return fmt.Errorf("invalid state file %q: %w", stateFile, err)
	}
	return nil
}

func loadPrivValLocked(keyFile, stateFile string, minHeight int64) (*privval.FilePV, error) {
	pv := privval.LoadFilePV(keyFile, stateFile)
	if pv == nil {
		return nil, fmt.Errorf("failed to load FilePV from %q / %q", keyFile, stateFile)
	}
	if minHeight > 0 && pv.LastSignState.Height < minHeight {
		return nil, fmt.Errorf("state file %q height %d is below required --min-height %d (refusing to start with rolled-back watermark)", stateFile, pv.LastSignState.Height, minHeight)
	}
	return pv, nil
}

func loadPrivVal(keyFile, stateFile string, minHeight int64) (*privval.FilePV, error) {
	if err := validateKeyAndStateFiles(keyFile, stateFile); err != nil {
		return nil, err
	}
	return loadPrivValLocked(keyFile, stateFile, minHeight)
}

func voteErrResp(desc string) privvalproto.Message {
	return privvalproto.Message{
		Sum: &privvalproto.Message_SignedVoteResponse{
			SignedVoteResponse: &privvalproto.SignedVoteResponse{
				Vote:  cmtproto.Vote{},
				Error: &privvalproto.RemoteSignerError{Code: 0, Description: desc},
			},
		},
	}
}

func proposalErrResp(desc string) privvalproto.Message {
	return privvalproto.Message{
		Sum: &privvalproto.Message_SignedProposalResponse{
			SignedProposalResponse: &privvalproto.SignedProposalResponse{
				Proposal: cmtproto.Proposal{},
				Error:    &privvalproto.RemoteSignerError{Code: 0, Description: desc},
			},
		},
	}
}

func pubKeyErrResp(desc string) privvalproto.Message {
	return privvalproto.Message{
		Sum: &privvalproto.Message_PubKeyResponse{
			PubKeyResponse: &privvalproto.PubKeyResponse{
				Error: &privvalproto.RemoteSignerError{Code: 0, Description: desc},
			},
		},
	}
}

func matchingErrResp(req privvalproto.Message, desc string) privvalproto.Message {
	switch req.Sum.(type) {
	case *privvalproto.Message_SignVoteRequest:
		return voteErrResp(desc)
	case *privvalproto.Message_SignProposalRequest:
		return proposalErrResp(desc)
	default:
		return pubKeyErrResp(desc)
	}
}

func checkHeightJump(privVal types.PrivValidator, reqHeight, maxJump int64) error {
	if maxJump <= 0 {
		return nil
	}
	fpv, ok := privVal.(*privval.FilePV)
	if !ok || fpv == nil {
		return nil
	}
	lastH := fpv.LastSignState.Height
	if reqHeight > lastH && reqHeight-lastH > maxJump {
		return fmt.Errorf("requested height %d exceeds current watermark %d by more than --max-height-jump %d", reqHeight, lastH, maxJump)
	}
	return nil
}

// newValidatedRequestHandler validates untrusted privval messages before calling
// CometBFT's DefaultValidationRequestHandler.
//   - Tracks in-flight calls via inFlight WaitGroup so shutdown waits before unlocking.
//   - Drops the connection via onDropConn on empty/unknown requests so the stream
//     cannot become desynchronized.
//   - Rejects implausible height jumps (> maxHeightJump) so an authenticated peer
//     cannot wedge the signer with MaxInt64.
//   - Any panic inside DefaultValidationRequestHandler / FilePV poisons the signer
//     immediately, closes the connection, and triggers a fatal non-zero exit.
func newValidatedRequestHandler(
	poisoned *atomic.Bool,
	inFlight *sync.WaitGroup,
	maxHeightJump int64,
	onDropConn func(),
	onFatal func(error),
) privval.ValidationRequestHandlerFunc {
	return func(
		privVal types.PrivValidator,
		req privvalproto.Message,
		chainID string,
	) (res privvalproto.Message, err error) {
		if inFlight != nil {
			inFlight.Add(1)
			defer inFlight.Done()
		}
		if poisoned != nil && poisoned.Load() {
			desc := "signer poisoned after fatal persistence error; refusing to sign"
			return matchingErrResp(req, desc), errors.New(desc)
		}

		switch r := req.Sum.(type) {
		case *privvalproto.Message_PubKeyRequest:
			if r == nil || r.PubKeyRequest == nil {
				if onDropConn != nil {
					onDropConn()
				}
				return pubKeyErrResp("nil PubKeyRequest"), errors.New("nil PubKeyRequest")
			}

		case *privvalproto.Message_SignVoteRequest:
			if r == nil || r.SignVoteRequest == nil || r.SignVoteRequest.Vote == nil {
				return voteErrResp("nil vote in SignVoteRequest"), errors.New("nil vote in SignVoteRequest")
			}
			v := r.SignVoteRequest.Vote
			if v.Type != cmtproto.PrevoteType && v.Type != cmtproto.PrecommitType {
				desc := fmt.Sprintf("invalid vote type: %d", v.Type)
				return voteErrResp(desc), errors.New(desc)
			}
			if v.Height < 0 || v.Round < 0 {
				desc := fmt.Sprintf("negative vote height/round: height=%d round=%d", v.Height, v.Round)
				return voteErrResp(desc), errors.New(desc)
			}
			if err := checkHeightJump(privVal, v.Height, maxHeightJump); err != nil {
				return voteErrResp(err.Error()), err
			}

		case *privvalproto.Message_SignProposalRequest:
			if r == nil || r.SignProposalRequest == nil || r.SignProposalRequest.Proposal == nil {
				return proposalErrResp("nil proposal in SignProposalRequest"), errors.New("nil proposal in SignProposalRequest")
			}
			p := r.SignProposalRequest.Proposal
			if p.Type != cmtproto.ProposalType {
				desc := fmt.Sprintf("invalid proposal type: %d", p.Type)
				return proposalErrResp(desc), errors.New(desc)
			}
			if p.Height < 0 || p.Round < 0 {
				desc := fmt.Sprintf("negative proposal height/round: height=%d round=%d", p.Height, p.Round)
				return proposalErrResp(desc), errors.New(desc)
			}
			if err := checkHeightJump(privVal, p.Height, maxHeightJump); err != nil {
				return proposalErrResp(err.Error()), err
			}

		case *privvalproto.Message_PingRequest:
			if r == nil || r.PingRequest == nil {
				if onDropConn != nil {
					onDropConn()
				}
				return pubKeyErrResp("nil PingRequest"), errors.New("nil PingRequest")
			}

		default:
			if onDropConn != nil {
				onDropConn()
			}
			desc := fmt.Sprintf("unknown or unsupported privval message type: %T", req.Sum)
			return pubKeyErrResp(desc), errors.New(desc)
		}

		// Any panic inside DefaultValidationRequestHandler / FilePV (such as Save
		// failing on ENOSPC/EROFS or parent-dir fsync failure) MUST poison the
		// signer and terminate non-zero.
		defer func() {
			if r := recover(); r != nil {
				if poisoned != nil {
					poisoned.Store(true)
				}
				fatalErr := fmt.Errorf("fatal signer panic (state persistence failure): %v", r)
				err = fatalErr
				res = matchingErrResp(req, "fatal signer persistence failure")
				if onFatal != nil {
					onFatal(fatalErr)
				}
			}
		}()

		return privval.DefaultValidationRequestHandler(privVal, req, chainID)
	}
}

func run(ctx context.Context, cfg config, logger log.Logger) error {
	if strings.TrimSpace(cfg.Addr) == "" {
		return errors.New("--addr is required")
	}
	if strings.TrimSpace(cfg.ChainID) == "" {
		return errors.New("--chain-id is required")
	}
	if strings.TrimSpace(cfg.KeyFile) == "" {
		return errors.New("--key-file is required")
	}
	if strings.TrimSpace(cfg.StateFile) == "" {
		return errors.New("--state-file is required")
	}
	if cfg.MaxHeightJump == 0 {
		cfg.MaxHeightJump = defaultMaxHeightJump
	}

	if err := validateKeyAndStateFiles(cfg.KeyFile, cfg.StateFile); err != nil {
		return err
	}

	locks, err := acquireSignerLocks(cfg.KeyFile, cfg.StateFile)
	if err != nil {
		return err
	}
	var inFlight sync.WaitGroup
	defer func() {
		// Wait for any in-flight handler to finish before releasing flocks.
		inFlight.Wait()
		locks.Close()
	}()

	pv, err := loadPrivValLocked(cfg.KeyFile, cfg.StateFile, cfg.MinHeight)
	if err != nil {
		return err
	}

	pubKey, err := pv.GetPubKey()
	if err != nil {
		return fmt.Errorf("get pubkey: %w", err)
	}

	tracker := &connTracker{}
	dialer, err := buildDialer(cfg, tracker)
	if err != nil {
		return err
	}

	runCtx, cancelRun := context.WithCancelCause(ctx)
	defer cancelRun(nil)

	var poisoned atomic.Bool
	handler := newValidatedRequestHandler(
		&poisoned,
		&inFlight,
		cfg.MaxHeightJump,
		func() {
			logger.Error("dropping connection after empty or unsupported privval message")
			tracker.Close()
		},
		func(fatalErr error) {
			logger.Error("FATAL signer error; poisoning signer and shutting down", "err", fatalErr)
			tracker.Close()
			cancelRun(fatalErr)
		},
	)

	logger.Info("starting fluentum-remote-signer",
		"addr", cfg.Addr,
		"chain_id", cfg.ChainID,
		"validator_address", pubKey.Address().String(),
		"key_type", pubKey.Type(),
		"lock_path", locks.lockPath,
		"last_height", pv.LastSignState.Height,
		"last_round", pv.LastSignState.Round,
		"last_step", pv.LastSignState.Step,
		"min_height", cfg.MinHeight,
		"max_height_jump", cfg.MaxHeightJump,
		"max_signature_size", types.MaxSignatureSize,
	)

	for {
		if runCtx.Err() != nil {
			if cause := context.Cause(runCtx); cause != nil && !errors.Is(cause, context.Canceled) {
				return cause
			}
			return nil
		}

		ep := privval.NewSignerDialerEndpoint(
			logger.With("module", "privval"),
			dialer,
			privval.SignerDialerEndpointTimeoutReadWrite(cfg.DialTimeout),
			privval.SignerDialerEndpointRetryWaitInterval(cfg.RetryWait),
			privval.SignerDialerEndpointConnRetries(1<<30),
		)
		server := privval.NewSignerServer(ep, cfg.ChainID, pv)
		server.SetRequestHandler(handler)
		if err := server.Start(); err != nil {
			logger.Error("signer server start failed; retrying", "err", err)
			select {
			case <-runCtx.Done():
				if cause := context.Cause(runCtx); cause != nil && !errors.Is(cause, context.Canceled) {
					return cause
				}
				return nil
			case <-time.After(cfg.RetryWait):
				continue
			}
		}

		select {
		case <-runCtx.Done():
			logger.Info("shutting down fluentum-remote-signer")
			tracker.Close()
			_ = server.Stop()
			if cause := context.Cause(runCtx); cause != nil && !errors.Is(cause, context.Canceled) {
				return cause
			}
			return nil
		case <-server.Quit():
			tracker.Close()
			if poisoned.Load() {
				if cause := context.Cause(runCtx); cause != nil {
					return cause
				}
				return errors.New("signer poisoned after fatal persistence failure")
			}
			logger.Info("signer server stopped; restarting")
		}
	}
}

func printNoisePeerID(keyPath string) error {
	key, err := loadOrGenSecretConnKey(keyPath)
	if err != nil {
		return err
	}
	lpk, err := lp2p.PrivateKeyFromCosmosKey(key)
	if err != nil {
		return err
	}
	pid, err := peer.IDFromPrivateKey(lpk)
	if err != nil {
		return err
	}
	fmt.Println(pid.String())
	return nil
}

func main() {
	if len(os.Args) >= 2 && os.Args[1] == "state" {
		if err := runStateSubcommand(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "fluentum-remote-signer state: %v\n", err)
			os.Exit(1)
		}
		return
	}

	var cfg config
	var minHeightStr, maxJumpStr string
	var printPeerID bool
	flag.StringVar(&cfg.Addr, "addr", "", "validator priv_validator_laddr to dial (noise://<peer-id>@host:port, tcp://host:port, or unix:///path/to/sock)")
	flag.StringVar(&cfg.ChainID, "chain-id", "", "expected chain ID (required)")
	flag.StringVar(&cfg.KeyFile, "key-file", "", "path to priv_validator_key.json (must be regular file, nlink=1, mode 0600 or 0400)")
	flag.StringVar(&cfg.StateFile, "state-file", "", "path to priv_validator_state.json (must exist, regular file, nlink=1, mode 0600 or 0400)")
	flag.StringVar(&cfg.SecretConnKey, "secret-conn-key", "", "path to SecretConnection/Noise identity key file (required for tcp:// and noise://)")
	flag.StringVar(&cfg.PeerPubKey, "peer-pubkey", "", "pinned validator SecretConnection Ed25519 pubkey as 64-char hex or base64 (required for tcp://)")
	flag.StringVar(&minHeightStr, "min-height", "", "optional minimum allowed state height floor (strict canonical base-10 integer)")
	flag.StringVar(&maxJumpStr, "max-height-jump", "1000000", "maximum allowed single height jump above current watermark (strict canonical base-10 integer)")
	flag.DurationVar(&cfg.DialTimeout, "dial-timeout", 5*time.Second, "read/write timeout for privval socket")
	flag.DurationVar(&cfg.RetryWait, "retry-wait", 500*time.Millisecond, "wait interval between dial retries")
	flag.BoolVar(&printPeerID, "print-noise-peer-id", false, "load/create --secret-conn-key and print its libp2p Noise peer ID, then exit")
	flag.Parse()

	if printPeerID {
		if err := printNoisePeerID(cfg.SecretConnKey); err != nil {
			fmt.Fprintf(os.Stderr, "fluentum-remote-signer: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if minHeightStr != "" {
		v, err := parseCanonicalInt64(minHeightStr)
		if err != nil {
			fmt.Fprintf(os.Stderr, "fluentum-remote-signer: invalid --min-height: %v\n", err)
			os.Exit(1)
		}
		cfg.MinHeight = v
	}
	if maxJumpStr != "" {
		v, err := parseCanonicalInt64(maxJumpStr)
		if err != nil {
			fmt.Fprintf(os.Stderr, "fluentum-remote-signer: invalid --max-height-jump: %v\n", err)
			os.Exit(1)
		}
		cfg.MaxHeightJump = v
	}

	logger := log.NewTMLogger(log.NewSyncWriter(os.Stdout))
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	if err := run(ctx, cfg, logger); err != nil {
		fmt.Fprintf(os.Stderr, "fluentum-remote-signer: %v\n", err)
		os.Exit(1)
	}
}
