package hybridconn

import (
	"bufio"
	"crypto/cipher"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"net"
	"sync"
	"time"

	"golang.org/x/crypto/chacha20poly1305"

	"github.com/cometbft/cometbft/crypto"
)

// Record framing matches CometBFT SecretConnection: a 4-byte
// little-endian length, at most 1024 bytes of payload, and a
// ChaCha20-Poly1305 tag. Unused bytes in the 1028-byte plaintext are
// zero. The nonce is 12 bytes; the counter is the little-endian uint64
// at bytes 4 through 11 and starts at zero.
//
// The live MConnection speaks this framing. A later wiring of this
// handshake can leave that layer alone.
const (
	dataLenSize      = 4
	dataMaxSize      = 1024
	totalFrameSize   = dataMaxSize + dataLenSize
	aeadSizeOverhead = 16
	aeadNonceSize    = chacha20poly1305.NonceSize

	defaultWriteBufferSize = 128 * 1024
	defaultReadBufferSize  = 65 * 1024

	// authMessageLimit is large enough to decode a public key this
	// process understands and then reject it when it is not the
	// Ed25519 node key. It is not the 1 MiB limit used by the
	// classical handshake.
	authMessageLimit = 8192
)

// Conn is an encrypted connection produced by Handshake.
type Conn struct {
	recvAEAD cipher.AEAD
	sendAEAD cipher.AEAD

	remote          crypto.PubKey
	remotePQPub     []byte
	remotePQID      string
	pqAuthenticated bool

	raw    io.ReadWriteCloser
	reader *bufio.Reader
	writer *bufio.Writer

	recvMu     sync.Mutex
	recvBuf    []byte
	recvNonce  [aeadNonceSize]byte
	recvFrame  []byte
	recvSealed []byte

	sendMu     sync.Mutex
	sendNonce  [aeadNonceSize]byte
	sendFrame  []byte
	sendSealed []byte
}

func newConn(raw io.ReadWriteCloser, recvKey, sendKey []byte) (*Conn, error) {
	recvAEAD, err := chacha20poly1305.New(recvKey)
	if err != nil {
		return nil, err
	}
	sendAEAD, err := chacha20poly1305.New(sendKey)
	if err != nil {
		return nil, err
	}
	return &Conn{
		recvAEAD:   recvAEAD,
		sendAEAD:   sendAEAD,
		raw:        raw,
		reader:     bufio.NewReaderSize(raw, defaultReadBufferSize),
		writer:     bufio.NewWriterSize(raw, defaultWriteBufferSize),
		recvFrame:  make([]byte, totalFrameSize),
		recvSealed: make([]byte, aeadSizeOverhead+totalFrameSize),
		sendFrame:  make([]byte, totalFrameSize),
		sendSealed: make([]byte, aeadSizeOverhead+totalFrameSize),
	}, nil
}

// HandshakeName reports the negotiated handshake and identity mode.
// It returns "hybrid+pq-id" when the peer also authenticated with an
// ML-DSA-65 node identity, and "hybrid" otherwise.
func (c *Conn) HandshakeName() string {
	if c.pqAuthenticated {
		return "hybrid+pq-id"
	}
	return "hybrid"
}

// PeerPQAuthenticated reports whether the remote peer authenticated this
// connection with a valid ML-DSA-65 node identity in addition to Ed25519.
func (c *Conn) PeerPQAuthenticated() bool {
	return c.pqAuthenticated
}

// RemotePQPubKey returns a copy of the peer's ML-DSA-65 public key when
// PeerPQAuthenticated is true, or nil when the peer used classical identity.
func (c *Conn) RemotePQPubKey() []byte {
	if len(c.remotePQPub) == 0 {
		return nil
	}
	return append([]byte(nil), c.remotePQPub...)
}

// RemotePQPeerID returns the peer's canonical 40-hex-char ML-DSA-65 peer ID
// when PeerPQAuthenticated is true, or "" otherwise.
func (c *Conn) RemotePQPeerID() string {
	return c.remotePQID
}

// RemotePubKey returns the peer node key checked during Handshake.
// The caller still compares its address with the dialed node id. This
// package does not know which peer was intended.
func (c *Conn) RemotePubKey() crypto.PubKey {
	return c.remote
}

// Write encrypts data as one or more records. A write shorter than
// dataMaxSize is one record.
func (c *Conn) Write(data []byte) (int, error) {
	c.sendMu.Lock()
	defer c.sendMu.Unlock()
	written := 0
	for len(data) > 0 {
		n := len(data)
		if n > dataMaxSize {
			n = dataMaxSize
		}
		chunk := data[:n]
		data = data[n:]
		clear(c.sendFrame)
		// chunk is at most dataMaxSize, which fits in four bytes.
		binary.LittleEndian.PutUint32(c.sendFrame[:dataLenSize], uint32(len(chunk))) //nolint:gosec // G115: capped at dataMaxSize
		copy(c.sendFrame[dataLenSize:], chunk)
		sealed := c.sendAEAD.Seal(c.sendSealed[:0], c.sendNonce[:], c.sendFrame, nil)
		incrNonce(&c.sendNonce)
		if _, err := c.writer.Write(sealed); err != nil {
			return written, err
		}
		written += len(chunk)
	}
	if err := c.writer.Flush(); err != nil {
		return written, err
	}
	return written, nil
}

// Read decrypts one record when the leftover buffer is empty.
func (c *Conn) Read(data []byte) (int, error) {
	c.recvMu.Lock()
	defer c.recvMu.Unlock()
	if len(c.recvBuf) > 0 {
		n := copy(data, c.recvBuf)
		c.recvBuf = c.recvBuf[n:]
		return n, nil
	}
	if _, err := io.ReadFull(c.reader, c.recvSealed); err != nil {
		return 0, err
	}
	plain, err := c.recvAEAD.Open(c.recvFrame[:0], c.recvNonce[:], c.recvSealed, nil)
	if err != nil {
		return 0, ErrDecrypt
	}
	incrNonce(&c.recvNonce)
	if len(plain) < dataLenSize {
		return 0, ErrDecrypt
	}
	chunkLen := binary.LittleEndian.Uint32(plain[:dataLenSize])
	if chunkLen > dataMaxSize || dataLenSize+int(chunkLen) > len(plain) {
		return 0, ErrDecrypt
	}
	chunk := plain[dataLenSize : dataLenSize+int(chunkLen)]
	n := copy(data, chunk)
	if n < len(chunk) {
		c.recvBuf = append([]byte(nil), chunk[n:]...)
	}
	return n, nil
}

// Close closes the underlying connection.
func (c *Conn) Close() error { return c.raw.Close() }

// LocalAddr returns the underlying address when raw is a net.Conn.
func (c *Conn) LocalAddr() net.Addr { return connAddr(c.raw, true) }

// RemoteAddr returns the underlying address when raw is a net.Conn.
func (c *Conn) RemoteAddr() net.Addr { return connAddr(c.raw, false) }

// SetDeadline sets the deadline when raw is a net.Conn.
func (c *Conn) SetDeadline(t time.Time) error { return connDeadline(c.raw, t, 0) }

// SetReadDeadline sets the read deadline when raw is a net.Conn.
func (c *Conn) SetReadDeadline(t time.Time) error { return connDeadline(c.raw, t, 1) }

// SetWriteDeadline sets the write deadline when raw is a net.Conn.
func (c *Conn) SetWriteDeadline(t time.Time) error { return connDeadline(c.raw, t, 2) }

func incrNonce(nonce *[aeadNonceSize]byte) {
	counter := binary.LittleEndian.Uint64(nonce[4:])
	if counter == math.MaxUint64 {
		// A reused nonce would break ChaCha20-Poly1305. Ending the
		// process is the same reaction as SecretConnection.
		panic("hybridconn: nonce counter overflow")
	}
	counter++
	binary.LittleEndian.PutUint64(nonce[4:], counter)
}

type pipeAddr string

func (a pipeAddr) Network() string { return "pipe" }
func (a pipeAddr) String() string  { return string(a) }

func connAddr(raw io.ReadWriteCloser, local bool) net.Addr {
	nc, ok := raw.(net.Conn)
	if !ok {
		if local {
			return pipeAddr("local")
		}
		return pipeAddr("remote")
	}
	if local {
		return nc.LocalAddr()
	}
	return nc.RemoteAddr()
}

func connDeadline(raw io.ReadWriteCloser, t time.Time, which int) error {
	nc, ok := raw.(net.Conn)
	if !ok {
		return errors.New("hybridconn: underlying connection has no deadline")
	}
	switch which {
	case 1:
		return nc.SetReadDeadline(t)
	case 2:
		return nc.SetWriteDeadline(t)
	default:
		return nc.SetDeadline(t)
	}
}
