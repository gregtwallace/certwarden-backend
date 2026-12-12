package keycrypto

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/rsa"
	"fmt"
)

// identifyKey validates the key and returns the Algorithm it matches. The
// error distinguishes a defective key (ErrInvalidKey) from a well-formed key
// whose type, size, or curve is not supported (ErrUnsupportedAlgorithm).
func identifyKey(key crypto.PrivateKey) (Algorithm, error) {
	switch k := key.(type) {
	case *rsa.PrivateKey:
		if err := k.Validate(); err != nil {
			return AlgorithmUnknown, fmt.Errorf("%w: %w", ErrInvalidKey, err)
		}

		bits := k.N.BitLen()
		for _, d := range knownAlgorithms {
			if d.rsaBits == bits {
				return d.algorithm, nil
			}
		}
		return AlgorithmUnknown, fmt.Errorf("%w: RSA %d-bit", ErrUnsupportedAlgorithm, bits)

	case *ecdsa.PrivateKey:
		if k.Curve == nil {
			return AlgorithmUnknown, fmt.Errorf("%w: ECDSA key has no curve", ErrInvalidKey)
		}

		// compare by curve name rather than interface equality
		name := k.Curve.Params().Name
		var match Algorithm
		for _, d := range knownAlgorithms {
			if d.curve != nil && d.curve.Params().Name == name {
				match = d.algorithm
				break
			}
		}
		if match == AlgorithmUnknown {
			return AlgorithmUnknown, fmt.Errorf("%w: ECDSA curve %q", ErrUnsupportedAlgorithm, name)
		}

		// ECDH() performs the standard checks (point on curve, scalar in range)
		if _, err := k.ECDH(); err != nil {
			return AlgorithmUnknown, fmt.Errorf("%w: %w", ErrInvalidKey, err)
		}
		return match, nil
	}

	// no match
	return AlgorithmUnknown, fmt.Errorf("%w: %T", ErrUnsupportedAlgorithm, key)
}
