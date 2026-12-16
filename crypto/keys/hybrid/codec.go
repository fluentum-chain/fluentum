package hybrid

import (
	"github.com/cosmos/cosmos-sdk/codec"
	"github.com/cosmos/cosmos-sdk/codec/legacy"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
)

func init() {
	// legacy.Cdc is intentionally unsealed. --gas auto amino-encodes the
	// stored account public key with this global codec, which is not the
	// application's codec, so the hybrid type is registered here after the
	// SDK's own init.
	RegisterLegacyAminoCodec(legacy.Cdc)
}

// RegisterInterfaces registers the hybrid key with the protobuf interface registry.
func RegisterInterfaces(registry codectypes.InterfaceRegistry) {
	registry.RegisterImplementations((*cryptotypes.PubKey)(nil), &PubKey{})
	registry.RegisterImplementations((*cryptotypes.PrivKey)(nil), &PrivKey{})
}

// RegisterLegacyAminoCodec registers the hybrid key for amino encoding.
func RegisterLegacyAminoCodec(cdc *codec.LegacyAmino) {
	cdc.RegisterConcrete(&PubKey{}, PubKeyAminoName, nil)
	cdc.RegisterConcrete(&PrivKey{}, PrivKeyAminoName, nil)
}
