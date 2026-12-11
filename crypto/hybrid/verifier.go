package hybrid

import (
	"crypto/ed25519"
	"fmt"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
)

// Verifier checks a hybrid signature. Account and consensus code call this
// interface instead of the underlying schemes.
type Verifier interface {
	Verify(publicKey, message, signature []byte) error
}

type schemeVerifier struct{}

func (schemeVerifier) Verify(publicKey, message, signature []byte) error {
	return verify(publicKey, message, signature)
}

// DefaultVerifier is the process-wide verifier.
var DefaultVerifier Verifier = schemeVerifier{}

// Verify checks signature with DefaultVerifier.
func Verify(publicKey, message, signature []byte) error {
	return DefaultVerifier.Verify(publicKey, message, signature)
}

func verify(publicKey, message, signature []byte) error {
	if err := ParsePublicKey(publicKey); err != nil {
		return err
	}
	if err := ParseSignature(signature); err != nil {
		return err
	}
	var ml mldsa65.PublicKey
	if err := ml.UnmarshalBinary(mlPublic(publicKey)); err != nil {
		return fmt.Errorf("%w: %v", ErrScheme, err)
	}
	edOK := ed25519.Verify(edPublic(publicKey), edMessage(message), edSig(signature))
	mlOK := mldsa65.Verify(&ml, message, mldsaContext, mlSig(signature))
	if !edOK || !mlOK {
		return ErrSignature
	}
	return nil
}
