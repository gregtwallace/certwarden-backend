package keycrypto

// ValidateAndStandardizeKeyPEM parses a PEM private key, validates it, and
// returns it re-encoded in the package's canonical PEM format along with its
// Algorithm. An error is returned if the input is not a single, valid,
// supported key.
func ValidateAndStandardizeKeyPEM(rawKeyPEM string) (string, Algorithm, error) {
	key, alg, err := PEMDecode(rawKeyPEM)
	if err != nil {
		return "",
			AlgorithmUnknown, err
	}

	standardizedKeyPEM, err := pemEncode(key)
	if err != nil {
		return "", AlgorithmUnknown, err
	}

	return standardizedKeyPEM, alg, nil
}
