package keycrypto

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/rsa"
	"fmt"
)

// generateKey generates a new private key of the type specified
// by Algorithm. An error is returned if it fails for any reason.
func (alg Algorithm) generateKey() (crypto.Signer, error) {
	d, ok := alg.details()
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedAlgorithm, alg)
	}

	switch {
	case d.rsaBits > 0:
		key, err := rsa.GenerateKey(rand.Reader, d.rsaBits)
		if err != nil {
			return nil, fmt.Errorf("keycrypto: generating %q key: %w", alg, err)
		}
		return key, nil

	case d.curve != nil:
		key, err := ecdsa.GenerateKey(d.curve, rand.Reader)
		if err != nil {
			return nil, fmt.Errorf("keycrypto: generating %q key: %w", alg, err)
		}
		return key, nil

	case d.params.String() != "":
		key, err := mldsa.GenerateKey(d.params)
		if err != nil {
			return nil, fmt.Errorf("keycrypto: generating %q key: %w", alg, err)
		}
		return key, nil
	}

	// should be unreachable due to buildDetailsByAlgorithm validation
	return nil, fmt.Errorf("%w: %s", ErrUnsupportedAlgorithm, alg)
}

// GenerateKeyPEM generates a new private key of the type specified
// by Algorithm and then encodes it into a standardized PEM PKCS#8
// format. An error is returned if it fails for any reason.
func (alg Algorithm) GenerateKeyPEM() (string, error) {
	key, err := alg.generateKey()
	if err != nil {
		return "", err
	}

	// encode into our standardized PEM PKCS#8 format
	return pemEncode(key)
}
