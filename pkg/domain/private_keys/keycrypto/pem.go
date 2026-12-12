package keycrypto

import (
	"crypto"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"strings"
)

// pemEncode returns the crypto.Signer as PEM encoded PKCS#8
func pemEncode(key crypto.Signer) (string, error) {
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return "", fmt.Errorf("%w: failed to marshal: %w", ErrInvalidKey, err)
	}

	block := &pem.Block{
		Type:  "PRIVATE KEY",
		Bytes: der,
	}

	return string(pem.EncodeToMemory(block)), nil
}

// PEMDecode returns a crypto.Signer and the key's algorithm after parsing the
// key pem string; if the key pem is invalid or not a supported algorithm, an error is
// returned
func PEMDecode(keyPEM string) (crypto.Signer, Algorithm, error) {
	// decode
	block, err := pemDecodeSingleBlock(keyPEM)
	if err != nil {
		return nil, AlgorithmUnknown, err
	}

	// parse the key
	var privKey crypto.PrivateKey

	switch block.Type {
	case "PRIVATE KEY": // PKCS#8 (RSA, ECDSA, Ed25519, ...)
		privKey, err = x509.ParsePKCS8PrivateKey(block.Bytes)
	case "RSA PRIVATE KEY": // PKCS#1
		privKey, err = x509.ParsePKCS1PrivateKey(block.Bytes)
	case "EC PRIVATE KEY": // SEC 1
		privKey, err = x509.ParseECPrivateKey(block.Bytes)
	case "ENCRYPTED PRIVATE KEY": // PKCS#8 encrypted
		return nil, AlgorithmUnknown, ErrEncryptedKey
	default:
		return nil, AlgorithmUnknown, fmt.Errorf("%w: unsupported PEM block type %q", ErrInvalidPEM, block.Type)
	}

	// failed to parse?
	if err != nil {
		return nil, AlgorithmUnknown, fmt.Errorf("%w: %w", ErrInvalidKey, err)
	}

	// check Algorithm
	alg, err := identifyKey(privKey)
	if err != nil {
		return nil, AlgorithmUnknown, err
	}

	// validate key type
	signer, ok := privKey.(crypto.Signer)
	if !ok {
		return nil, AlgorithmUnknown, fmt.Errorf("%w: %T", ErrUnsupportedAlgorithm, privKey)
	}

	return signer, alg, nil
}

// pemDecodeSingleBlock decodes input that must consist of exactly one PEM block
// with no leading text, no trailing data, and no headers.
func pemDecodeSingleBlock(keyPEM string) (*pem.Block, error) {
	keyPEM = strings.TrimSpace(keyPEM)

	// pem.Decode skips leading garbage; we don't want to
	if !strings.HasPrefix(keyPEM, "-----BEGIN") {
		return nil, fmt.Errorf("%w: input must start with a PEM BEGIN line", ErrInvalidPEM)
	}

	block, rest := pem.Decode([]byte(keyPEM))
	if block == nil {
		return nil, fmt.Errorf("%w: failed to decode PEM block", ErrInvalidPEM)
	}

	// pem.Decode ignores anything after the first block; we don't want to
	if strings.TrimSpace(string(rest)) != "" {
		return nil, fmt.Errorf("%w: unexpected data after PEM block", ErrInvalidPEM)
	}

	// headers are not supported
	if len(block.Headers) > 0 {
		if strings.Contains(block.Headers["Proc-Type"], "ENCRYPTED") {
			return nil, ErrEncryptedKey
		}
		return nil, fmt.Errorf("%w: unexpected PEM headers", ErrInvalidPEM)
	}

	return block, nil
}
