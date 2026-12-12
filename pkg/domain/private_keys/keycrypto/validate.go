package keycrypto

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/mldsa"
	"crypto/rsa"
	"fmt"
)

// identifyKey validates the key and returns the Algorithm it matches. The
// error distinguishes a defective key (ErrInvalidKey) from a well-formed key
// whose type, size, or curve is not supported (ErrUnsupportedAlgorithm).
func identifyKey(key crypto.PrivateKey) (Algorithm, error) {
	switch k := key.(type) {
	case *rsa.PrivateKey:
		return validateRSAKey(k)

	case *ecdsa.PrivateKey:
		return validateECDSAKey(k)

	case *mldsa.PrivateKey:
		return validateMLDSAKey(k)
	}

	// unsupported key.(type)
	return AlgorithmUnknown, fmt.Errorf("%w: %T", ErrUnsupportedAlgorithm, key)
}

// validateRSAKey validates an RSA key
func validateRSAKey(key *rsa.PrivateKey) (Algorithm, error) {
	if err := key.Validate(); err != nil {
		return AlgorithmUnknown, fmt.Errorf("%w: %w", ErrInvalidKey, err)
	}

	// require the standard exponent value
	if key.E != 65537 {
		return AlgorithmUnknown, fmt.Errorf("%w: RSA public exponent %d", ErrUnsupportedAlgorithm, key.E)
	}

	bits := key.N.BitLen()
	for _, d := range knownAlgorithms {
		if d.rsaBits == bits {
			return d.algorithm, nil
		}
	}

	return AlgorithmUnknown, fmt.Errorf("%w: RSA %d-bit", ErrUnsupportedAlgorithm, bits)
}

// validateECDSAKey validates an ECDSA key
func validateECDSAKey(key *ecdsa.PrivateKey) (Algorithm, error) {
	if key.Curve == nil {
		return AlgorithmUnknown, fmt.Errorf("%w: ECDSA key has no curve", ErrInvalidKey)
	}

	// compare by curve name rather than interface equality
	name := key.Curve.Params().Name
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
	if _, err := key.ECDH(); err != nil {
		return AlgorithmUnknown, fmt.Errorf("%w: %w", ErrInvalidKey, err)
	}
	return match, nil
}

// validateMLDSAKey validates an MLDSA key
func validateMLDSAKey(key *mldsa.PrivateKey) (Algorithm, error) {
	if key.PublicKey() == nil || key.PublicKey().Parameters().String() == "" {
		return AlgorithmUnknown, fmt.Errorf("%w: MLDSA key has no parameters", ErrInvalidKey)
	}

	// compare by parameters String
	name := key.PublicKey().Parameters().String()
	var match Algorithm
	for _, d := range knownAlgorithms {
		if d.params.String() == name {
			match = d.algorithm
			break
		}
	}
	if match == AlgorithmUnknown {
		return AlgorithmUnknown, fmt.Errorf("%w: MLDSA params %q", ErrUnsupportedAlgorithm, name)
	}

	return match, nil
}
