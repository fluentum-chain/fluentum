// Command fluentum-remote-signer runs a CometBFT privval remote signing daemon
// using Fluentum's forked CometBFT privval protocol and post-quantum consensus
// keys (cometbft/PubKeyHybridEd25519MlDsa65 and cometbft/PubKeyPureMlDsa65).
package main

import (
	"context"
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
	"syscall"
	"time"

	"github.com/cometbft/cometbft/crypto"
	"github.com/cometbft/cometbft/p2p"
	"github.com/cometbft/cometbft/libs/log"
	cmtnet "github.com/cometbft/cometbft/libs/net"
	"github.com/cometbft/cometbft/privval"
	"github.com/cometbft/cometbft/types"

	// Register Fluentum hybrid (Ed25519+ML-DSA-65) and pure (ML-DSA-65) consensus
	// key types with CometBFT's JSON codec, proto hooks, and raise MaxSignatureSize.
	_ "github.com/fluentum-chain/fluentum/crypto/cometkey"
	_ "github.com/fluentum-chain/fluentum/crypto/wire"
)

type config struct {
	Addr          string
	ChainID       string
	KeyFile       string
	StateFile     string
	SecretConnKey string
	LockFile      string
	DialTimeout   time.Duration
	RetryWait     time.Duration
}

// connTracker holds the currently active connection so shutdown unblocks any
// in-flight ReadMessage immediately rather than waiting for the read deadline.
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
// (io.EOF or closed connection), Read returns a timeout-typed error so
// CometBFT's signerEndpoint drops the dead connection and redials cleanly.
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

func checkKeyFilePerms(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("stat key file %q: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("key file %q is not a regular file", path)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("key file %q has overly permissive mode %04o (require 0600 or 0400)", path, info.Mode().Perm())
	}
	return nil
}

func acquireStateLock(lockPath string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(lockPath), 0o700); err != nil {
		return nil, fmt.Errorf("create lock dir: %w", err)
	}
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open lock file %q: %w", lockPath, err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("another signer already holds lock %q: %w", lockPath, err)
	}
	_ = f.Truncate(0)
	_, _ = fmt.Fprintf(f, "pid=%d\n", os.Getpid())
	_ = f.Sync()
	return f, nil
}

func loadOrGenSecretConnKey(path string) (crypto.PrivKey, error) {
	if path == "" {
		tmpDir, err := os.MkdirTemp("", "fluentum-signer-sckey-*")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(tmpDir)
		nk, err := p2p.LoadOrGenNodeKey(filepath.Join(tmpDir, "secret_conn_key.json"))
		if err != nil {
			return nil, err
		}
		return nk.PrivKey, nil
	}
	if _, err := os.Stat(path); err == nil {
		if err := checkKeyFilePerms(path); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("stat secret conn key %q: %w", path, err)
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

func buildDialer(cfg config, tracker *connTracker) (privval.SocketDialer, error) {
	proto, addr := cmtnet.ProtocolAndAddress(cfg.Addr)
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
	switch proto {
	case "unix":
		return wrap(privval.DialUnixFn(addr)), nil
	case "tcp":
		scKey, err := loadOrGenSecretConnKey(cfg.SecretConnKey)
		if err != nil {
			return nil, err
		}
		return wrap(privval.DialTCPFn(addr, cfg.DialTimeout, scKey)), nil
	default:
		return nil, fmt.Errorf("unsupported privval address protocol %q in %q (use tcp:// or unix://)", proto, cfg.Addr)
	}
}

func loadPrivVal(keyFile, stateFile string) (*privval.FilePV, error) {
	if err := checkKeyFilePerms(keyFile); err != nil {
		return nil, err
	}
	if _, err := os.Stat(stateFile); errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("state file %q does not exist (refusing to auto-initialize a zero high-watermark; initialize explicitly before starting)", stateFile)
	} else if err != nil {
		return nil, fmt.Errorf("stat state file %q: %w", stateFile, err)
	}
	pv := privval.LoadFilePV(keyFile, stateFile)
	if pv == nil {
		return nil, fmt.Errorf("failed to load FilePV from %q / %q", keyFile, stateFile)
	}
	return pv, nil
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
	if cfg.LockFile == "" {
		cfg.LockFile = cfg.StateFile + ".lock"
	}

	lockFile, err := acquireStateLock(cfg.LockFile)
	if err != nil {
		return err
	}
	defer func() {
		_ = syscall.Flock(int(lockFile.Fd()), syscall.LOCK_UN)
		_ = lockFile.Close()
	}()

	pv, err := loadPrivVal(cfg.KeyFile, cfg.StateFile)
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

	logger.Info("starting fluentum-remote-signer",
		"addr", cfg.Addr,
		"chain_id", cfg.ChainID,
		"validator_address", pubKey.Address().String(),
		"key_type", pubKey.Type(),
		"last_height", pv.LastSignState.Height,
		"last_round", pv.LastSignState.Round,
		"last_step", pv.LastSignState.Step,
		"max_signature_size", types.MaxSignatureSize,
	)

	for {
		if ctx.Err() != nil {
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
		if err := server.Start(); err != nil {
			logger.Error("signer server start failed; retrying", "err", err)
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(cfg.RetryWait):
				continue
			}
		}

		select {
		case <-ctx.Done():
			logger.Info("shutting down fluentum-remote-signer")
			tracker.Close()
			_ = server.Stop()
			return nil
		case <-server.Quit():
			tracker.Close()
			logger.Info("signer server stopped; restarting")
		}
	}
}

func main() {
	var cfg config
	flag.StringVar(&cfg.Addr, "addr", "", "validator priv_validator_laddr to dial (tcp://host:port or unix:///path/to/sock)")
	flag.StringVar(&cfg.ChainID, "chain-id", "", "expected chain ID (required)")
	flag.StringVar(&cfg.KeyFile, "key-file", "", "path to priv_validator_key.json (must be mode 0600 or 0400)")
	flag.StringVar(&cfg.StateFile, "state-file", "", "path to priv_validator_state.json (must already exist)")
	flag.StringVar(&cfg.SecretConnKey, "secret-conn-key", "", "path to Ed25519 SecretConnection key file for tcp:// transport")
	flag.StringVar(&cfg.LockFile, "lock-file", "", "path to exclusive flock file (defaults to <state-file>.lock)")
	flag.DurationVar(&cfg.DialTimeout, "dial-timeout", 5*time.Second, "read/write timeout for privval socket")
	flag.DurationVar(&cfg.RetryWait, "retry-wait", 500*time.Millisecond, "wait interval between dial retries")
	flag.Parse()

	logger := log.NewTMLogger(log.NewSyncWriter(os.Stdout))
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	if err := run(ctx, cfg, logger); err != nil {
		fmt.Fprintf(os.Stderr, "fluentum-remote-signer: %v\n", err)
		os.Exit(1)
	}
}
