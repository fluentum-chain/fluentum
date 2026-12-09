package hybrid

import "testing"

func FuzzParse(f *testing.F) {
	f.Add([]byte(nil))
	f.Add([]byte{Version1, SchemeEd25519MLDSA65, 0, 0})
	f.Add(make([]byte, PublicKeySize))
	f.Add(make([]byte, SignatureSize))
	f.Add(make([]byte, PrivateKeySize))
	f.Fuzz(func(t *testing.T, data []byte) {
		_ = ParsePublicKey(data)
		_ = ParseSignature(data)
		_ = ParsePrivateKey(data)
	})
}

func FuzzVerify(f *testing.F) {
	f.Add([]byte(nil), []byte(nil), []byte(nil))
	f.Add([]byte{1}, []byte("m"), []byte{2})
	f.Fuzz(func(t *testing.T, publicKey, message, signature []byte) {
		_ = Verify(publicKey, message, signature)
	})
}
