package hybridconn

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/cometbft/cometbft/crypto/ed25519"
	cmtconn "github.com/cometbft/cometbft/p2p/conn"
	"github.com/cosmos/gogoproto/proto"
	gogotypes "github.com/cosmos/gogoproto/types"

	cmtcfg "github.com/cometbft/cometbft/config"
)

func TestHandshakeConfigDefaultsToClassical(t *testing.T) {
	cfg := cmtcfg.DefaultConfig()
	if cfg.P2P.Handshake != ModeClassical {
		t.Fatalf("default handshake %q", cfg.P2P.Handshake)
	}
	if err := cfg.P2P.ValidateBasic(); err != nil {
		t.Fatal(err)
	}
	cfg.P2P.Handshake = ""
	if err := cfg.P2P.ValidateBasic(); err != nil {
		t.Fatal(err)
	}
	cfg.P2P.Handshake = ModePreferred
	if err := cfg.P2P.ValidateBasic(); err != nil {
		t.Fatal(err)
	}
	cfg.P2P.Handshake = ModeRequired
	if err := cfg.P2P.ValidateBasic(); err != nil {
		t.Fatal(err)
	}
	cfg.P2P.Handshake = "hybrid"
	if err := cfg.P2P.ValidateBasic(); err == nil {
		t.Fatal("unknown handshake was accepted")
	}
}

func TestClassicalParserIgnoresEncapsulationKey(t *testing.T) {
	var x [32]byte
	x[0] = 9
	ek := bytes.Repeat([]byte{0x11}, 1184)
	body := encodeProtoOffer(&x, ek)
	var msg gogotypes.BytesValue
	if err := proto.Unmarshal(body, &msg); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(msg.Value, x[:]) {
		t.Fatalf("classical parse got %x", msg.Value)
	}
}

func TestPreferredConnectsToClassical(t *testing.T) {
	left, right := netPipe(t)
	classicalKey := ed25519.GenPrivKey()
	preferredKey := ed25519.GenPrivKey()
	errc := make(chan error, 1)
	var classical *cmtconn.SecretConnection
	go func() {
		sc, err := cmtconn.MakeSecretConnection(left, classicalKey)
		classical = sc
		errc <- err
	}()
	negotiated, pub, name, err := Negotiate(right, preferredKey, ModePreferred)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = negotiated.Close() })
	if err := <-errc; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = classical.Close() })
	if name != "classical" || negotiated.(interface{ HandshakeName() string }).HandshakeName() != "classical" {
		t.Fatalf("preferred side used %q", name)
	}
	if classical.HandshakeName() != "classical" {
		t.Fatal(classical.HandshakeName())
	}
	if !bytes.Equal(pub.Bytes(), classicalKey.PubKey().Bytes()) {
		t.Fatal("preferred accepted a node key other than the classical peer")
	}
	if !bytes.Equal(classical.RemotePubKey().Bytes(), preferredKey.PubKey().Bytes()) {
		t.Fatal("classical accepted a node key other than the preferred peer")
	}
	readc := make(chan []byte, 1)
	go func() {
		buf := make([]byte, 8)
		if _, err := io.ReadFull(classical, buf); err != nil {
			t.Errorf("read: %v", err)
		}
		readc <- buf
	}()
	if _, err := negotiated.Write([]byte("still-up")); err != nil {
		t.Fatal(err)
	}
	if string(<-readc) != "still-up" {
		t.Fatal("payload mismatch")
	}
}

func TestPreferredConnectsToPreferredAsHybrid(t *testing.T) {
	assertHybridPair(t, ModePreferred, ModePreferred)
}

func TestPreferredConnectsToRequiredAsHybrid(t *testing.T) {
	assertHybridPair(t, ModePreferred, ModeRequired)
}

func TestRequiredRefusesClassical(t *testing.T) {
	left, right := netPipe(t)
	errc := make(chan error, 1)
	go func() {
		_, err := cmtconn.MakeSecretConnection(left, ed25519.GenPrivKey())
		errc <- err
	}()
	_, _, _, err := Negotiate(right, ed25519.GenPrivKey(), ModeRequired)
	if !errors.Is(err, ErrClassicalPeer) {
		t.Fatalf("required: %v", err)
	}
	select {
	case other := <-errc:
		if other == nil {
			t.Fatal("classical peer completed a required-only handshake")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("classical peer did not fail")
	}
}

func TestOneWayStripReportsModeMismatch(t *testing.T) {
	left, right := netPipe(t)
	// Hold the hybrid ciphertext until the classical peer has queued its
	// post-offer auth write. Classical auth reads and writes in parallel, and
	// decrypting the hybrid ciphertext can abort before that write is queued.
	// Without this gate the hybrid side can observe EOF instead of
	// ErrModeMismatch. The real Negotiate path stays in place.
	authQueued := make(chan struct{})
	classical := newQueuedWriteSignalConn(t, right, authQueued)
	hybrid := &holdWritesAfterOffer{
		ReadWriteCloser: &stripFirstEncapsulationKey{ReadWriteCloser: left},
		tb:              t,
		release:         authQueued,
		timeout:         5 * time.Second,
		closeEnds:       []io.Closer{left, right, classical},
	}
	errc := make(chan error, 1)
	go func() {
		_, _, _, err := Negotiate(hybrid, ed25519.GenPrivKey(), ModePreferred)
		errc <- err
	}()
	_, _, _, err := Negotiate(classical, ed25519.GenPrivKey(), ModePreferred)
	if err == nil {
		t.Fatal("peer completed after a one-way strip")
	}
	var stripped error
	select {
	case stripped = <-errc:
	case <-time.After(5 * time.Second):
		closePipeEnds(left, right, classical, hybrid)
		t.Fatal("hybrid peer did not finish after the one-way strip")
	}
	if !errors.Is(stripped, ErrModeMismatch) {
		t.Fatalf("side that still saw the encapsulation key: %v", stripped)
	}
	if stringsContainsFrameLength(stripped) {
		t.Fatalf("mode mismatch still reports a frame length: %v", stripped)
	}
}

func TestHoldWritesAfterOfferMissingWriteFailsFast(t *testing.T) {
	left, right := netPipe(t)
	never := make(chan struct{})
	hybrid := &holdWritesAfterOffer{
		ReadWriteCloser: nopConn{},
		release:         never,
		timeout:         50 * time.Millisecond,
		closeEnds:       []io.Closer{left, right},
	}
	if _, err := hybrid.Write([]byte("offer")); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := hybrid.Write([]byte("ciphertext"))
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, errAuthWriteTimeout) {
			t.Fatalf("missing auth write: got %v, want timeout", err)
		}
	case <-time.After(time.Second):
		closePipeEnds(left, right)
		t.Fatal("missing auth write hung instead of timing out")
	}
}

type nopConn struct{}

func (nopConn) Read([]byte) (int, error)    { return 0, io.EOF }
func (nopConn) Write(p []byte) (int, error) { return len(p), nil }
func (nopConn) Close() error                { return nil }

func closePipeEnds(ends ...io.Closer) {
	for _, end := range ends {
		if end != nil {
			_ = end.Close()
		}
	}
}

var errAuthWriteTimeout = errors.New("classical peer did not queue the post-offer auth write")

// queuedWriteSignalConn buffers writes so they can be queued before the peer
// reads, and closes queued after the second Write (the post-offer auth frame).
type queuedWriteSignalConn struct {
	*bufferedConn
	mu     sync.Mutex
	writes int
	queued chan struct{}
	once   sync.Once
}

func newQueuedWriteSignalConn(tb testing.TB, c io.ReadWriteCloser, queued chan struct{}) *queuedWriteSignalConn {
	return &queuedWriteSignalConn{bufferedConn: newBufferedConn(tb, c), queued: queued}
}

func (c *queuedWriteSignalConn) Write(p []byte) (int, error) {
	n, err := c.bufferedConn.Write(p)
	if err != nil {
		return n, err
	}
	c.mu.Lock()
	c.writes++
	writes := c.writes
	c.mu.Unlock()
	if writes >= 2 {
		c.once.Do(func() { close(c.queued) })
	}
	return n, nil
}

// holdWritesAfterOffer lets the offer through and then waits until the
// classical peer has queued its auth write before delivering later frames.
type holdWritesAfterOffer struct {
	io.ReadWriteCloser
	tb        testing.TB
	mu        sync.Mutex
	writes    int
	release   <-chan struct{}
	timeout   time.Duration
	closeEnds []io.Closer
}

func (h *holdWritesAfterOffer) Write(p []byte) (int, error) {
	h.mu.Lock()
	h.writes++
	writes := h.writes
	h.mu.Unlock()
	if writes > 1 {
		select {
		case <-h.release:
		case <-time.After(h.timeout):
			closePipeEnds(h.closeEnds...)
			if h.tb != nil {
				h.tb.Fatal(errAuthWriteTimeout)
			}
			return 0, errAuthWriteTimeout
		}
	}
	return h.ReadWriteCloser.Write(p)
}

// bufferedConn lets Write return before the peer reads, then Close drains
// any queued bytes before closing the underlying pipe.
type bufferedConn struct {
	io.ReadWriteCloser
	tb      testing.TB
	mu      sync.Mutex
	cond    *sync.Cond
	pending []byte
	closed  bool
	done    chan struct{}
}

func newBufferedConn(tb testing.TB, c io.ReadWriteCloser) *bufferedConn {
	b := &bufferedConn{ReadWriteCloser: c, tb: tb, done: make(chan struct{})}
	b.cond = sync.NewCond(&b.mu)
	go b.pump()
	return b
}

func (b *bufferedConn) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return 0, io.ErrClosedPipe
	}
	b.pending = append(b.pending, p...)
	b.cond.Signal()
	return len(p), nil
}

func (b *bufferedConn) pump() {
	defer close(b.done)
	for {
		b.mu.Lock()
		for len(b.pending) == 0 && !b.closed {
			b.cond.Wait()
		}
		if len(b.pending) == 0 && b.closed {
			b.mu.Unlock()
			return
		}
		chunk := b.pending
		b.pending = nil
		b.mu.Unlock()
		if _, err := b.ReadWriteCloser.Write(chunk); err != nil {
			return
		}
	}
}

func (b *bufferedConn) Close() error {
	b.mu.Lock()
	b.closed = true
	b.cond.Signal()
	b.mu.Unlock()
	select {
	case <-b.done:
	case <-time.After(2 * time.Second):
		_ = b.ReadWriteCloser.Close()
		if b.tb != nil {
			b.tb.Fatal("bufferedConn close drain timed out")
		}
		return errors.New("bufferedConn close drain timed out")
	}
	return b.ReadWriteCloser.Close()
}

func stringsContainsFrameLength(err error) bool {
	return err != nil && bytes.Contains([]byte(err.Error()), []byte("frame length"))
}

type stripFirstEncapsulationKey struct {
	io.ReadWriteCloser
	mu     sync.Mutex
	writes int
}

func (s *stripFirstEncapsulationKey) Write(p []byte) (int, error) {
	s.mu.Lock()
	s.writes++
	writes := s.writes
	s.mu.Unlock()
	if writes == 1 {
		if stripped, ok := stripEncapsulationKey(p); ok {
			if _, err := s.ReadWriteCloser.Write(stripped); err != nil {
				return 0, err
			}
			return len(p), nil
		}
	}
	return s.ReadWriteCloser.Write(p)
}

func stripEncapsulationKey(frame []byte) ([]byte, bool) {
	length, n := binary.Uvarint(frame)
	if n <= 0 || n > len(frame) || length > uint64(len(frame)-n) { //nolint:gosec // G115: n is a varint prefix of this test frame
		return nil, false
	}
	body := frame[n : n+int(length)] //nolint:gosec // G115: length was bounded by the remaining frame
	xPub, ek, err := parseProtoOffer(body)
	if err != nil || len(ek) == 0 {
		return nil, false
	}
	payload := encodeProtoOffer(&xPub, nil)
	var prefix [binary.MaxVarintLen64]byte
	pn := binary.PutUvarint(prefix[:], uint64(len(payload)))
	out := append(append([]byte{}, prefix[:pn]...), payload...)
	return out, true
}

func TestNegotiatedTamperedTranscriptFails(t *testing.T) {
	left, right := netPipe(t)
	errc := make(chan error, 1)
	go func() {
		_, _, _, err := Negotiate(left, ed25519.GenPrivKey(), ModePreferred)
		errc <- err
	}()
	flipped := &flipSecondWrite{ReadWriteCloser: right}
	_, _, _, err := Negotiate(flipped, ed25519.GenPrivKey(), ModePreferred)
	if err == nil {
		t.Fatal("tampered transcript completed")
	}
	other := <-errc
	if other == nil {
		t.Fatal("peer accepted a tampered transcript")
	}
}

func assertHybridPair(t *testing.T, leftMode, rightMode string) {
	t.Helper()
	left, right := netPipe(t)
	leftKey := ed25519.GenPrivKey()
	rightKey := ed25519.GenPrivKey()
	type done struct {
		conn *Conn
		name string
		err  error
	}
	leftc := make(chan done, 1)
	go func() {
		c, _, name, err := Negotiate(left, leftKey, leftMode)
		var hc *Conn
		if c != nil {
			hc, _ = c.(*Conn)
		}
		leftc <- done{conn: hc, name: name, err: err}
	}()
	rightConn, rightPub, rightName, err := Negotiate(right, rightKey, rightMode)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rightConn.Close() })
	got := <-leftc
	if got.err != nil {
		t.Fatal(got.err)
	}
	t.Cleanup(func() { _ = got.conn.Close() })
	if got.name != "hybrid" || rightName != "hybrid" {
		t.Fatalf("names %q %q", got.name, rightName)
	}
	if got.conn.HandshakeName() != "hybrid" || got.conn.RemotePubKey().Type() != nodeKeyType {
		t.Fatal("left connection did not report the hybrid node key")
	}
	rightHybrid, ok := rightConn.(*Conn)
	if !ok || rightHybrid.HandshakeName() != "hybrid" {
		t.Fatalf("right connection type %T", rightConn)
	}
	if !bytes.Equal(got.conn.RemotePubKey().Bytes(), rightKey.PubKey().Bytes()) {
		t.Fatal("left accepted a node key other than the right node key")
	}
	if !bytes.Equal(rightPub.Bytes(), leftKey.PubKey().Bytes()) {
		t.Fatal("right accepted a node key other than the left node key")
	}
	readc := make(chan []byte, 1)
	go func() {
		buf := make([]byte, 9)
		if _, err := io.ReadFull(got.conn, buf); err != nil {
			t.Errorf("read: %v", err)
		}
		readc <- buf
	}()
	if _, err := rightConn.Write([]byte("hybrid-ok")); err != nil {
		t.Fatal(err)
	}
	if string(<-readc) != "hybrid-ok" {
		t.Fatal("payload mismatch")
	}
}
