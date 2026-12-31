package hybrid

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"

	"github.com/cosmos/gogoproto/proto"
	protov2 "google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"

	"github.com/fluentum-chain/fluentum/crypto/hybrid"
)

const (
	pubKeyProtoName  = "fluentum.crypto.hybrid.v1.PubKey"
	privKeyProtoName = "fluentum.crypto.hybrid.v1.PrivKey"
)

var hybridFileDescriptor []byte

func init() {
	hybridFileDescriptor = gzipFileDescriptor()
	proto.RegisterType((*PubKey)(nil), pubKeyProtoName)
	proto.RegisterType((*PrivKey)(nil), privKeyProtoName)
	proto.RegisterFile("fluentum/crypto/hybrid/v1/keys.proto", hybridFileDescriptor)
}

func (*PubKey) Descriptor() ([]byte, []int)  { return hybridFileDescriptor, []int{0} }
func (*PrivKey) Descriptor() ([]byte, []int) { return hybridFileDescriptor, []int{1} }

func gzipFileDescriptor() []byte {
	name := "fluentum/crypto/hybrid/v1/keys.proto"
	pkg := "fluentum.crypto.hybrid.v1"
	syntax := "proto3"
	field := "key"
	number := int32(1)
	kind := descriptorpb.FieldDescriptorProto_TYPE_BYTES
	label := descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL
	pubName := "PubKey"
	privName := "PrivKey"
	fd := &descriptorpb.FileDescriptorProto{
		Name:    &name,
		Package: &pkg,
		Syntax:  &syntax,
		MessageType: []*descriptorpb.DescriptorProto{
			{Name: &pubName, Field: []*descriptorpb.FieldDescriptorProto{bytesField(field, number, label, kind)}},
			{Name: &privName, Field: []*descriptorpb.FieldDescriptorProto{bytesField(field, number, label, kind)}},
		},
	}
	raw, err := protov2.Marshal(fd)
	if err != nil {
		panic(err)
	}
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(raw); err != nil {
		panic(err)
	}
	if err := zw.Close(); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func bytesField(name string, number int32, label descriptorpb.FieldDescriptorProto_Label, kind descriptorpb.FieldDescriptorProto_Type) *descriptorpb.FieldDescriptorProto {
	return &descriptorpb.FieldDescriptorProto{
		Name:     &name,
		JsonName: &name,
		Number:   &number,
		Label:    &label,
		Type:     &kind,
	}
}

func (m *PubKey) Reset()                       { *m = PubKey{} }
func (*PubKey) ProtoMessage()                  {}
func (m *PubKey) XXX_MessageName() string      { return pubKeyProtoName }
func (m *PubKey) XXX_Size() int                { return m.Size() }
func (m *PubKey) XXX_Unmarshal(b []byte) error { return m.Unmarshal(b) }
func (m *PubKey) XXX_Marshal(b []byte, _ bool) ([]byte, error) {
	buf, err := m.Marshal()
	if err != nil {
		return nil, err
	}
	return append(b, buf...), nil
}
func (*PubKey) XXX_DiscardUnknown() {}
func (m *PubKey) XXX_Merge(src proto.Message) {
	other, ok := src.(*PubKey)
	if !ok {
		return
	}
	if len(other.Key) == 0 {
		return
	}
	if err := hybrid.ParsePublicKey(other.Key); err != nil {
		return
	}
	m.Key = append([]byte(nil), other.Key...)
}

func (m *PrivKey) Reset()                       { *m = PrivKey{} }
func (*PrivKey) ProtoMessage()                  {}
func (m *PrivKey) XXX_MessageName() string      { return privKeyProtoName }
func (m *PrivKey) XXX_Size() int                { return m.Size() }
func (m *PrivKey) XXX_Unmarshal(b []byte) error { return m.Unmarshal(b) }
func (m *PrivKey) XXX_Marshal(b []byte, _ bool) ([]byte, error) {
	buf, err := m.Marshal()
	if err != nil {
		return nil, err
	}
	return append(b, buf...), nil
}
func (*PrivKey) XXX_DiscardUnknown() {}
func (m *PrivKey) XXX_Merge(src proto.Message) {
	other, ok := src.(*PrivKey)
	if !ok {
		return
	}
	if len(other.Key) == 0 {
		return
	}
	if err := hybrid.ParsePrivateKey(other.Key); err != nil {
		return
	}
	m.Key = append([]byte(nil), other.Key...)
}

func (m *PubKey) Marshal() ([]byte, error)  { return marshalBytes(m.Key) }
func (m *PrivKey) Marshal() ([]byte, error) { return marshalBytes(m.Key) }

func (m *PubKey) Size() int {
	if m == nil {
		return 0
	}
	return sizeBytes(m.Key)
}
func (m *PrivKey) Size() int {
	if m == nil {
		return 0
	}
	return sizeBytes(m.Key)
}

func (m *PubKey) Unmarshal(b []byte) error {
	raw, err := unmarshalBytes(b)
	if err != nil {
		return err
	}
	if err := hybrid.ParsePublicKey(raw); err != nil {
		return err
	}
	m.Key = append([]byte(nil), raw...)
	return nil
}

func (m *PrivKey) Unmarshal(b []byte) error {
	raw, err := unmarshalBytes(b)
	if err != nil {
		return err
	}
	if err := hybrid.ParsePrivateKey(raw); err != nil {
		return err
	}
	m.Key = append([]byte(nil), raw...)
	return nil
}

func (m *PubKey) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Key []byte `json:"key,omitempty"`
	}{Key: m.Key})
}

func (m *PubKey) UnmarshalJSON(b []byte) error {
	var body struct {
		Key []byte `json:"key,omitempty"`
	}
	if err := json.Unmarshal(b, &body); err != nil {
		return err
	}
	if err := hybrid.ParsePublicKey(body.Key); err != nil {
		return err
	}
	m.Key = append([]byte(nil), body.Key...)
	return nil
}

func (m *PrivKey) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Key []byte `json:"key,omitempty"`
	}{Key: m.Key})
}

func (m *PrivKey) UnmarshalJSON(b []byte) error {
	var body struct {
		Key []byte `json:"key,omitempty"`
	}
	if err := json.Unmarshal(b, &body); err != nil {
		return err
	}
	if err := hybrid.ParsePrivateKey(body.Key); err != nil {
		return err
	}
	m.Key = append([]byte(nil), body.Key...)
	return nil
}

func marshalBytes(key []byte) ([]byte, error) {
	size := sizeBytes(key)
	buf := make([]byte, size)
	n, err := marshalBytesTo(buf, key)
	if err != nil {
		return nil, err
	}
	return buf[size-n:], nil
}

func marshalBytesTo(buf, key []byte) (int, error) {
	i := len(buf)
	if len(key) > 0 {
		i -= len(key)
		copy(buf[i:], key)
		i = encodeVarint(buf, i, uint64(len(key)))
		i--
		if i < 0 {
			return 0, io.ErrShortBuffer
		}
		buf[i] = 0x0a
	}
	return len(buf) - i, nil
}

func sizeBytes(key []byte) int {
	if len(key) == 0 {
		return 0
	}
	return 1 + len(key) + sov(uint64(len(key)))
}

func unmarshalBytes(b []byte) ([]byte, error) {
	var key []byte
	i := 0
	for i < len(b) {
		if i >= len(b) {
			return nil, io.ErrUnexpectedEOF
		}
		tag := b[i]
		i++
		if tag != 0x0a {
			return nil, fmt.Errorf("hybrid: unexpected protobuf tag %d", tag)
		}
		length, n, err := decodeVarint(b[i:])
		if err != nil {
			return nil, err
		}
		i += n
		if length < 0 || length > len(b)-i {
			return nil, io.ErrUnexpectedEOF
		}
		if key != nil {
			return nil, fmt.Errorf("hybrid: repeated key field")
		}
		key = append([]byte(nil), b[i:i+length]...)
		i += length
	}
	return key, nil
}

func encodeVarint(buf []byte, offset int, v uint64) int {
	n := sov(v)
	offset -= n
	base := offset
	for v >= 1<<7 {
		buf[offset] = byte(v&0x7f) | 0x80 //nolint:gosec // G115: masked to 7 bits
		v >>= 7
		offset++
	}
	buf[offset] = byte(v) //nolint:gosec // G115: the remainder is below 128
	return base
}

func decodeVarint(b []byte) (int, int, error) {
	var x uint64
	for i := 0; i < len(b) && i < 10; i++ {
		if i == 9 && b[9] > 1 {
			return 0, 0, fmt.Errorf("hybrid: key field is too long")
		}
		x |= uint64(b[i]&0x7f) << (7 * uint(i))
		if b[i] < 0x80 {
			if x > uint64(^uint(0)>>1) {
				return 0, 0, fmt.Errorf("hybrid: key field is too long")
			}
			return int(x), i + 1, nil
		}
	}
	return 0, 0, io.ErrUnexpectedEOF
}

func sov(x uint64) int {
	n := 1
	for x >= 0x80 {
		x >>= 7
		n++
	}
	return n
}
