package purepq

import (
	"github.com/cosmos/cosmos-sdk/codec"
	"github.com/cosmos/cosmos-sdk/codec/legacy"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
)

func init() {
	// Register on legacy.Cdc so --gas auto simulation can amino-encode
	// stored pure ML-DSA-65 public keys.
	RegisterLegacyAminoCodec(legacy.Cdc)
}

// RegisterInterfaces registers the scheme id 2 pure ML-DSA-65 key with the protobuf interface registry.
func RegisterInterfaces(registry codectypes.InterfaceRegistry) {
	registry.RegisterImplementations((*cryptotypes.PubKey)(nil), &PubKey{})
	registry.RegisterImplementations((*cryptotypes.PrivKey)(nil), &PrivKey{})
}

// RegisterLegacyAminoCodec registers the scheme id 2 pure ML-DSA-65 key for amino encoding.
func RegisterLegacyAminoCodec(cdc *codec.LegacyAmino) {
	cdc.RegisterConcrete(&PubKey{}, PubKeyAminoName, nil)
	cdc.RegisterConcrete(&PrivKey{}, PrivKeyAminoName, nil)
}
