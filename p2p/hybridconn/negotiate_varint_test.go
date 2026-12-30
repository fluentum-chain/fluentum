package hybridconn

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"testing"
)

func TestReadDelimitedAcceptsCanonicalFrame(t *testing.T) {
	payload := []byte("offer-body")
	var frame bytes.Buffer
	if err := writeDelimited(&frame, payload); err != nil {
		t.Fatal(err)
	}
	got, err := readDelimited(&frame, offerReadLimit)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("payload %q", got)
	}
}

func TestReadDelimitedRejectsMalformedVarint(t *testing.T) {
	cases := []struct {
		name string
		raw  []byte
	}{
		{
			name: "ten-byte-varint-last-byte-gt-1",
			raw:  []byte{0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x02},
		},
		{
			name: "ten-byte-varint-all-ones",
			raw:  []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x02},
		},
		{
			name: "ten-byte-varint-high-bit",
			raw:  []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x7f},
		},
		{
			name: "max-uint64-length",
			raw:  []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01},
		},
		{
			name: "unterminated-varint",
			raw:  []byte{0x80, 0x80, 0x80},
		},
		{
			name: "overlong-eleven-byte-varint",
			raw:  []byte{0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x00},
		},
		{
			name: "huge-length",
			raw:  append([]byte{0xff, 0xff, 0xff, 0x7f}, make([]byte, 8)...),
		},
		{
			name: "truncated-payload",
			raw:  []byte{0x05, 0x01, 0x02},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recovered := recover(); recovered != nil {
					t.Fatalf("readDelimited panicked on %x: %v", tc.raw, recovered)
				}
			}()
			if _, err := readDelimited(bytes.NewReader(tc.raw), offerReadLimit); err == nil {
				t.Fatalf("accepted malformed varint %x", tc.raw)
			}
		})
	}
}

func TestReadDelimitedRejectsNegativeMax(t *testing.T) {
	var frame bytes.Buffer
	if err := writeDelimited(&frame, []byte{0x01}); err != nil {
		t.Fatal(err)
	}
	if _, err := readDelimited(&frame, -1); err == nil {
		t.Fatal("negative max accepted")
	}
}

func TestReadDelimitedEmptyReader(t *testing.T) {
	_, err := readDelimited(bytes.NewReader(nil), offerReadLimit)
	if !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("empty reader: %v", err)
	}
}

func TestWriteDelimitedRoundTripMaxOffer(t *testing.T) {
	payload := bytes.Repeat([]byte{0x5a}, 32)
	var prefix [binary.MaxVarintLen64]byte
	n := binary.PutUvarint(prefix[:], uint64(len(payload)))
	raw := append(append([]byte{}, prefix[:n]...), payload...)
	got, err := readDelimited(bytes.NewReader(raw), offerReadLimit)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatal("round trip changed payload")
	}
}

func TestReadDelimitedExactCapAndCapPlusOne(t *testing.T) {
	for _, max := range []int{offerReadLimit, authMessageLimit} {
		t.Run(fmtCap(max)+"-exact", func(t *testing.T) {
			payload := bytes.Repeat([]byte{0x5a}, max)
			var frame bytes.Buffer
			if err := writeDelimited(&frame, payload); err != nil {
				t.Fatal(err)
			}
			got, err := readDelimited(&frame, max)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, payload) {
				t.Fatal("exact-cap payload changed")
			}
		})
		t.Run(fmtCap(max)+"-plus-one", func(t *testing.T) {
			payload := bytes.Repeat([]byte{0x5a}, max+1)
			var frame bytes.Buffer
			if err := writeDelimited(&frame, payload); err != nil {
				t.Fatal(err)
			}
			if _, err := readDelimited(&frame, max); err == nil {
				t.Fatal("cap+1 payload accepted")
			}
		})
	}
}

func fmtCap(max int) string {
	if max == offerReadLimit {
		return "offer-16KiB"
	}
	return "auth-8KiB"
}

func TestReadDelimitedMidVarintEOF(t *testing.T) {
	cases := [][]byte{
		{0x80},
		{0x80, 0x80},
		{0xff, 0xff, 0xff},
	}
	for _, raw := range cases {
		_, err := readDelimited(bytes.NewReader(raw), offerReadLimit)
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("mid-varint %x: got %v, want unexpected EOF", raw, err)
		}
	}
}
