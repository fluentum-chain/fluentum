package pqbind

import (
	"context"
	"fmt"

	"github.com/cosmos/cosmos-sdk/codec"
	"github.com/cosmos/cosmos-sdk/codec/legacy"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/msgservice"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

const aminoMsgName = "fluentum/MsgBindAccountPQKey"

func init() {
	RegisterLegacyAminoCodec(legacy.Cdc)
}

// RegisterInterfaces registers the binding message.
func RegisterInterfaces(registry codectypes.InterfaceRegistry) {
	registry.RegisterImplementations((*sdk.Msg)(nil), &MsgBindAccountPQKey{})
	msgservice.RegisterMsgServiceDesc(registry, &MsgServiceDesc)
}

// RegisterLegacyAminoCodec registers the binding message for amino JSON.
func RegisterLegacyAminoCodec(cdc *codec.LegacyAmino) {
	legacy.RegisterAminoMsg(cdc, &MsgBindAccountPQKey{}, aminoMsgName)
}

// CustomGetSigners extracts the account signer from a binding message.
// The signing context passes a protoreflect message, which may be a
// dynamic unpack of the handwritten gogo type.
func CustomGetSigners(msg proto.Message) ([][]byte, error) {
	if msg == nil {
		return nil, fmt.Errorf("pqbind: nil binding message")
	}
	if named, ok := msg.(interface{ GetAccount() string }); ok {
		return signerBytes(named.GetAccount())
	}
	ref := msg.ProtoReflect()
	field := ref.Descriptor().Fields().ByName("account")
	if field == nil {
		return nil, fmt.Errorf("pqbind: binding message has no account field")
	}
	return signerBytes(ref.Get(field).String())
}

func signerBytes(account string) ([][]byte, error) {
	addr, err := sdk.AccAddressFromBech32(account)
	if err != nil {
		return nil, err
	}
	return [][]byte{addr}, nil
}

// MsgServerAPI is the gRPC service interface.
type MsgServerAPI interface {
	BindAccountPQKey(context.Context, *MsgBindAccountPQKey) (*MsgBindAccountPQKeyResponse, error)
}

// RegisterMsgServer registers the binding service.
func RegisterMsgServer(s grpc.ServiceRegistrar, srv MsgServerAPI) {
	s.RegisterService(&MsgServiceDesc, srv)
}

func bindHandler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(MsgBindAccountPQKey)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(MsgServerAPI).BindAccountPQKey(ctx, in)
	}
	info := &grpc.UnaryServerInfo{Server: srv, FullMethod: "/fluentum.pqbind.v1.Msg/BindAccountPQKey"}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(MsgServerAPI).BindAccountPQKey(ctx, req.(*MsgBindAccountPQKey))
	}
	return interceptor(ctx, in, info, handler)
}

// MsgServiceDesc is the handwritten gRPC service descriptor.
var MsgServiceDesc = grpc.ServiceDesc{
	ServiceName: "fluentum.pqbind.v1.Msg",
	HandlerType: (*MsgServerAPI)(nil),
	Methods: []grpc.MethodDesc{
		{MethodName: "BindAccountPQKey", Handler: bindHandler},
	},
	Streams:  []grpc.StreamDesc{},
	Metadata: protoFile,
}

// ProtoMessageName is the protobuf full name of the binding message.
func ProtoMessageName() protoreflect.FullName {
	return protoreflect.FullName(msgProtoName)
}
