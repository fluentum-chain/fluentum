package pqbind

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"

	"github.com/cosmos/gogoproto/proto"
	protov2 "google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

var fileDescriptor []byte

func init() {
	fileDescriptor = gzipFileDescriptor()
	proto.RegisterType((*MsgBindAccountPQKey)(nil), msgProtoName)
	proto.RegisterType((*MsgBindAccountPQKeyResponse)(nil), msgResponseProtoName)
	proto.RegisterFile(protoFile, fileDescriptor)
}

func (*MsgBindAccountPQKey) Descriptor() ([]byte, []int) {
	return fileDescriptor, []int{0}
}
func (*MsgBindAccountPQKeyResponse) Descriptor() ([]byte, []int) {
	return fileDescriptor, []int{1}
}

func gzipFileDescriptor() []byte {
	name := protoFile
	pkg := protoPackage
	syntax := "proto3"
	msgName := "MsgBindAccountPQKey"
	respName := "MsgBindAccountPQKeyResponse"
	fd := &descriptorpb.FileDescriptorProto{
		Name:    &name,
		Package: &pkg,
		Syntax:  &syntax,
		MessageType: []*descriptorpb.DescriptorProto{
			{Name: &msgName, Field: []*descriptorpb.FieldDescriptorProto{
				stringField("account", 1),
				stringField("chain_id", 2),
				uint64Field("account_number", 3),
				uint64Field("sequence", 4),
				bytesField("pq_pub_key", 5),
				bytesField("classical_signature", 6),
				bytesField("pq_signature", 7),
			}},
			{Name: &respName, Field: []*descriptorpb.FieldDescriptorProto{
				stringField("account", 1),
			}},
		},
		Service: []*descriptorpb.ServiceDescriptorProto{
			{
				Name: protoString("Msg"),
				Method: []*descriptorpb.MethodDescriptorProto{
					{
						Name:       protoString("BindAccountPQKey"),
						InputType:  protoString(".fluentum.pqbind.v1.MsgBindAccountPQKey"),
						OutputType: protoString(".fluentum.pqbind.v1.MsgBindAccountPQKeyResponse"),
					},
				},
			},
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

func protoString(s string) *string { return &s }

func stringField(name string, number int32) *descriptorpb.FieldDescriptorProto {
	return typedField(name, number, descriptorpb.FieldDescriptorProto_TYPE_STRING)
}
func bytesField(name string, number int32) *descriptorpb.FieldDescriptorProto {
	return typedField(name, number, descriptorpb.FieldDescriptorProto_TYPE_BYTES)
}
func uint64Field(name string, number int32) *descriptorpb.FieldDescriptorProto {
	return typedField(name, number, descriptorpb.FieldDescriptorProto_TYPE_UINT64)
}
func typedField(name string, number int32, kind descriptorpb.FieldDescriptorProto_Type) *descriptorpb.FieldDescriptorProto {
	label := descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL
	jsonName := name
	return &descriptorpb.FieldDescriptorProto{
		Name:     &name,
		JsonName: &jsonName,
		Number:   &number,
		Label:    &label,
		Type:     &kind,
	}
}

func (m *MsgBindAccountPQKey) Reset()                { *m = MsgBindAccountPQKey{} }
func (*MsgBindAccountPQKey) ProtoMessage()           {}
func (*MsgBindAccountPQKey) XXX_MessageName() string { return msgProtoName }
func (m *MsgBindAccountPQKey) String() string {
	if m == nil {
		return "MsgBindAccountPQKey<nil>"
	}
	return "MsgBindAccountPQKey{" + m.Account + "}"
}
func (m *MsgBindAccountPQKey) GetAccount() string {
	if m == nil {
		return ""
	}
	return m.Account
}
func (m *MsgBindAccountPQKey) XXX_Size() int                { return m.Size() }
func (m *MsgBindAccountPQKey) XXX_Unmarshal(b []byte) error { return m.Unmarshal(b) }
func (m *MsgBindAccountPQKey) XXX_Marshal(b []byte, _ bool) ([]byte, error) {
	buf, err := m.Marshal()
	if err != nil {
		return nil, err
	}
	return append(b, buf...), nil
}
func (*MsgBindAccountPQKey) XXX_DiscardUnknown() {}
func (m *MsgBindAccountPQKey) XXX_Merge(src proto.Message) {
	other, ok := src.(*MsgBindAccountPQKey)
	if !ok || other == nil {
		return
	}
	*m = *other
	m.PQPubKey = append([]byte(nil), other.PQPubKey...)
	m.ClassicalSignature = append([]byte(nil), other.ClassicalSignature...)
	m.PQSignature = append([]byte(nil), other.PQSignature...)
}

func (m *MsgBindAccountPQKeyResponse) Reset()                { *m = MsgBindAccountPQKeyResponse{} }
func (*MsgBindAccountPQKeyResponse) ProtoMessage()           {}
func (*MsgBindAccountPQKeyResponse) XXX_MessageName() string { return msgResponseProtoName }
func (m *MsgBindAccountPQKeyResponse) String() string {
	if m == nil {
		return "MsgBindAccountPQKeyResponse<nil>"
	}
	return "MsgBindAccountPQKeyResponse{" + m.Account + "}"
}
func (m *MsgBindAccountPQKeyResponse) XXX_Size() int                { return m.Size() }
func (m *MsgBindAccountPQKeyResponse) XXX_Unmarshal(b []byte) error { return m.Unmarshal(b) }
func (m *MsgBindAccountPQKeyResponse) XXX_Marshal(b []byte, _ bool) ([]byte, error) {
	buf, err := m.Marshal()
	if err != nil {
		return nil, err
	}
	return append(b, buf...), nil
}
func (*MsgBindAccountPQKeyResponse) XXX_DiscardUnknown() {}
func (m *MsgBindAccountPQKeyResponse) XXX_Merge(src proto.Message) {
	other, ok := src.(*MsgBindAccountPQKeyResponse)
	if ok && other != nil {
		m.Account = other.Account
	}
}

func (m *MsgBindAccountPQKey) Marshal() ([]byte, error) {
	if m == nil {
		return nil, nil
	}
	var buf []byte
	buf = appendStringField(buf, 1, m.Account)
	buf = appendStringField(buf, 2, m.ChainID)
	buf = appendUint64Field(buf, 3, m.AccountNumber)
	buf = appendUint64Field(buf, 4, m.Sequence)
	buf = appendBytesField(buf, 5, m.PQPubKey)
	buf = appendBytesField(buf, 6, m.ClassicalSignature)
	buf = appendBytesField(buf, 7, m.PQSignature)
	return buf, nil
}

func (m *MsgBindAccountPQKeyResponse) Marshal() ([]byte, error) {
	if m == nil {
		return nil, nil
	}
	return appendStringField(nil, 1, m.Account), nil
}

func (m *MsgBindAccountPQKey) Size() int {
	if m == nil {
		return 0
	}
	n := 0
	n += sizeStringField(1, m.Account)
	n += sizeStringField(2, m.ChainID)
	n += sizeUint64Field(3, m.AccountNumber)
	n += sizeUint64Field(4, m.Sequence)
	n += sizeBytesField(5, m.PQPubKey)
	n += sizeBytesField(6, m.ClassicalSignature)
	n += sizeBytesField(7, m.PQSignature)
	return n
}

func (m *MsgBindAccountPQKeyResponse) Size() int {
	if m == nil {
		return 0
	}
	return sizeStringField(1, m.Account)
}

func (m *MsgBindAccountPQKey) Unmarshal(bz []byte) error {
	*m = MsgBindAccountPQKey{}
	return walkFields(bz, func(num int, wire int, value []byte, u uint64) error {
		switch num {
		case 1:
			if wire != 2 {
				return fmt.Errorf("pqbind: account wire type")
			}
			m.Account = string(value)
		case 2:
			if wire != 2 {
				return fmt.Errorf("pqbind: chain_id wire type")
			}
			m.ChainID = string(value)
		case 3:
			if wire != 0 {
				return fmt.Errorf("pqbind: account_number wire type")
			}
			m.AccountNumber = u
		case 4:
			if wire != 0 {
				return fmt.Errorf("pqbind: sequence wire type")
			}
			m.Sequence = u
		case 5:
			if wire != 2 {
				return fmt.Errorf("pqbind: pq_pub_key wire type")
			}
			m.PQPubKey = append([]byte(nil), value...)
		case 6:
			if wire != 2 {
				return fmt.Errorf("pqbind: classical_signature wire type")
			}
			m.ClassicalSignature = append([]byte(nil), value...)
		case 7:
			if wire != 2 {
				return fmt.Errorf("pqbind: pq_signature wire type")
			}
			m.PQSignature = append([]byte(nil), value...)
		}
		return nil
	})
}

func (m *MsgBindAccountPQKeyResponse) Unmarshal(bz []byte) error {
	*m = MsgBindAccountPQKeyResponse{}
	return walkFields(bz, func(num int, wire int, value []byte, _ uint64) error {
		if num == 1 {
			if wire != 2 {
				return fmt.Errorf("pqbind: account wire type")
			}
			m.Account = string(value)
		}
		return nil
	})
}

func (m *MsgBindAccountPQKey) MarshalJSON() ([]byte, error) {
	type alias MsgBindAccountPQKey
	return json.Marshal((*alias)(m))
}
func (m *MsgBindAccountPQKey) UnmarshalJSON(bz []byte) error {
	type alias MsgBindAccountPQKey
	return json.Unmarshal(bz, (*alias)(m))
}
func (m *MsgBindAccountPQKeyResponse) MarshalJSON() ([]byte, error) {
	type alias MsgBindAccountPQKeyResponse
	return json.Marshal((*alias)(m))
}
func (m *MsgBindAccountPQKeyResponse) UnmarshalJSON(bz []byte) error {
	type alias MsgBindAccountPQKeyResponse
	return json.Unmarshal(bz, (*alias)(m))
}

func appendStringField(dst []byte, num int, s string) []byte {
	return appendBytesField(dst, num, []byte(s))
}
func appendBytesField(dst []byte, num int, bz []byte) []byte {
	if len(bz) == 0 {
		return dst
	}
	dst = appendTag(dst, num, 2)
	dst = appendVarint(dst, uint64(len(bz))) //nolint:gosec // G115: slice length is non-negative
	return append(dst, bz...)
}
func appendUint64Field(dst []byte, num int, v uint64) []byte {
	if v == 0 {
		return dst
	}
	dst = appendTag(dst, num, 0)
	return appendVarint(dst, v)
}
func appendTag(dst []byte, num, wire int) []byte {
	return appendVarint(dst, uint64(num)<<3|uint64(wire)) //nolint:gosec // G115: protobuf field numbers used here are 1..7
}
func appendVarint(dst []byte, v uint64) []byte {
	var buf [binary.MaxVarintLen64]byte
	n := binary.PutUvarint(buf[:], v)
	return append(dst, buf[:n]...)
}

func sizeStringField(num int, s string) int { return sizeBytesField(num, []byte(s)) }
func sizeBytesField(num int, bz []byte) int {
	if len(bz) == 0 {
		return 0
	}
	return sizeVarint(uint64(num)<<3|2) + sizeVarint(uint64(len(bz))) + len(bz) //nolint:gosec // G115: field numbers are 1..7
}
func sizeUint64Field(num int, v uint64) int {
	if v == 0 {
		return 0
	}
	return sizeVarint(uint64(num)<<3) + sizeVarint(v) //nolint:gosec // G115: field numbers are 1..7
}
func sizeVarint(v uint64) int {
	n := 1
	for v >= 0x80 {
		v >>= 7
		n++
	}
	return n
}

func walkFields(bz []byte, fn func(num, wire int, value []byte, u uint64) error) error {
	i := 0
	for i < len(bz) {
		key, n := binary.Uvarint(bz[i:])
		if n <= 0 {
			return io.ErrUnexpectedEOF
		}
		i += n
		num := int(key >> 3) //nolint:gosec // G115: protobuf field numbers fit in int
		wire := int(key & 7)
		switch wire {
		case 0:
			u, n := binary.Uvarint(bz[i:])
			if n <= 0 {
				return io.ErrUnexpectedEOF
			}
			i += n
			if err := fn(num, wire, nil, u); err != nil {
				return err
			}
		case 2:
			l, n := binary.Uvarint(bz[i:])
			if n <= 0 {
				return io.ErrUnexpectedEOF
			}
			i += n
			remain := len(bz) - i
			if remain < 0 || l > uint64(remain) { //nolint:gosec // G115: remain is a non-negative slice length
				return io.ErrUnexpectedEOF
			}
			nlen := int(l) //nolint:gosec // G115: length is bounded by the remaining buffer
			value := bz[i : i+nlen]
			i += nlen
			if err := fn(num, wire, value, 0); err != nil {
				return err
			}
		default:
			return fmt.Errorf("pqbind: unsupported wire type %d", wire)
		}
	}
	return nil
}
