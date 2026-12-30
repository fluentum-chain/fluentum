package app

import (
	"bytes"
	"testing"
	"time"

	"github.com/cometbft/cometbft/crypto/ed25519"
	cryptoenc "github.com/cometbft/cometbft/crypto/encoding"
	"github.com/cometbft/cometbft/libs/log"
	"github.com/cometbft/cometbft/privval"
	privvalproto "github.com/cometbft/cometbft/proto/tendermint/privval"

	"github.com/fluentum-chain/fluentum/crypto/cometkey"
	"github.com/fluentum-chain/fluentum/crypto/hybrid"
	"github.com/fluentum-chain/fluentum/crypto/purepq"
)

func TestPubKeyFromTypeAndBytesPureAndHybrid(t *testing.T) {
	purePriv, err := cometkey.GeneratePure(bytes.Repeat([]byte{3}, purepq.SeedSize))
	if err != nil {
		t.Fatal(err)
	}
	purePub := purePriv.PubKey()
	got, err := cryptoenc.PubKeyFromTypeAndBytes(purepq.KeyType, purePub.Bytes())
	if err != nil {
		t.Fatalf("pure PubKeyFromTypeAndBytes: %v", err)
	}
	if !purePub.Equals(got) || got.Type() != purepq.KeyType {
		t.Fatalf("pure key round trip type=%q", got.Type())
	}
	if _, err := cryptoenc.PubKeyFromTypeAndBytes(purepq.KeyType, purePub.Bytes()[:10]); err == nil {
		t.Fatal("truncated pure key accepted")
	}
	badHeader := append([]byte(nil), purePub.Bytes()...)
	badHeader[1] = 1
	if _, err := cryptoenc.PubKeyFromTypeAndBytes(purepq.KeyType, badHeader); err == nil {
		t.Fatal("hybrid-scheme header accepted as pure_ml_dsa_65")
	}

	hyb, err := cometkey.Generate(bytes.Repeat([]byte{4}, hybrid.SeedSize))
	if err != nil {
		t.Fatal(err)
	}
	hybGot, err := cryptoenc.PubKeyFromTypeAndBytes(hybrid.KeyType, hyb.PubKey().Bytes())
	if err != nil {
		t.Fatalf("hybrid PubKeyFromTypeAndBytes: %v", err)
	}
	if !hyb.PubKey().Equals(hybGot) {
		t.Fatal("hybrid key did not round-trip")
	}
	if _, err := cryptoenc.PubKeyFromTypeAndBytes(purepq.KeyType, hyb.PubKey().Bytes()); err == nil {
		t.Fatal("hybrid bytes accepted as pure_ml_dsa_65")
	}
}

func TestPrivvalProtoRoundTripPureKey(t *testing.T) {
	priv, err := cometkey.GeneratePure(bytes.Repeat([]byte{8}, purepq.SeedSize))
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := cryptoenc.PubKeyToProto(priv.PubKey())
	if err != nil {
		t.Fatalf("PubKeyToProto pure key: %v", err)
	}
	raw, err := encoded.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	var decodedProto = encoded
	if err := decodedProto.Unmarshal(raw); err != nil {
		t.Fatal(err)
	}
	back, err := cryptoenc.PubKeyFromProto(decodedProto)
	if err != nil {
		t.Fatalf("PubKeyFromProto pure key: %v", err)
	}
	if back.Type() != purepq.KeyType || !bytes.Equal(back.Bytes(), priv.PubKey().Bytes()) {
		t.Fatalf("privval proto round trip type=%q", back.Type())
	}
}

func TestRemoteSignerHandlerServesPureKey(t *testing.T) {
	priv, err := cometkey.GeneratePure(bytes.Repeat([]byte{8}, purepq.SeedSize))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	pv := privval.NewFilePV(priv, dir+"/priv_validator_key.json", dir+"/priv_validator_state.json")
	pv.Save()

	req := privvalproto.Message{
		Sum: &privvalproto.Message_PubKeyRequest{
			PubKeyRequest: &privvalproto.PubKeyRequest{ChainId: ChainIDLocal},
		},
	}
	res, err := privval.DefaultValidationRequestHandler(pv, req, ChainIDLocal)
	if err != nil {
		t.Fatal(err)
	}
	resp := res.GetPubKeyResponse()
	if resp == nil || resp.Error != nil {
		t.Fatalf("pubkey response %+v", resp)
	}
	got, err := cryptoenc.PubKeyFromProto(resp.PubKey)
	if err != nil {
		t.Fatalf("handler pubkey decode: %v", err)
	}
	if got.Type() != purepq.KeyType || !bytes.Equal(got.Bytes(), priv.PubKey().Bytes()) {
		t.Fatalf("handler returned type=%q", got.Type())
	}

	loaded := privval.LoadFilePV(dir+"/priv_validator_key.json", dir+"/priv_validator_state.json")
	loadedPub, err := loaded.GetPubKey()
	if err != nil {
		t.Fatal(err)
	}
	if loadedPub.Type() != purepq.KeyType {
		t.Fatalf("reloaded file pv type %q", loadedPub.Type())
	}
}

func TestRemoteSignerUnixSocketPureKey(t *testing.T) {
	priv, err := cometkey.GeneratePure(bytes.Repeat([]byte{9}, purepq.SeedSize))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	pv := privval.NewFilePV(priv, dir+"/priv_validator_key.json", dir+"/priv_validator_state.json")
	pv.Save()
	socket := dir + "/privval.sock"
	logger := log.NewNopLogger()

	listener, err := privval.NewSignerListener("unix://"+socket, logger)
	if err != nil {
		t.Fatal(err)
	}
	if err := listener.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Stop() })

	dialer := privval.DialUnixFn(socket)
	kmsEP := privval.NewSignerDialerEndpoint(logger, dialer)
	if err := kmsEP.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = kmsEP.Stop() })

	server := privval.NewSignerServer(kmsEP, ChainIDLocal, pv)
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Stop() })

	client, err := privval.NewSignerClient(listener, ChainIDLocal)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.WaitForConnection(5 * time.Second); err != nil {
		t.Fatal(err)
	}
	got, err := client.GetPubKey()
	if err != nil {
		t.Fatalf("unix remote GetPubKey: %v", err)
	}
	if got.Type() != purepq.KeyType || !got.Equals(priv.PubKey()) {
		t.Fatalf("unix remote pubkey type=%q", got.Type())
	}
}

func TestEd25519NodeKeyStillAcceptedByCodec(t *testing.T) {
	pk := ed25519.GenPrivKey().PubKey()
	got, err := cryptoenc.PubKeyFromTypeAndBytes(pk.Type(), pk.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if !pk.Equals(got) {
		t.Fatal("ed25519 codec path changed")
	}
}
