package keycrypto

import "errors"

var (
	// ErrInvalidPEM means the input is not a single, well-formed, unencrypted PEM block.
	ErrInvalidPEM = errors.New("keycrypto: invalid PEM input")

	// ErrEncryptedKey means the input is a password-protected key, which is not supported.
	ErrEncryptedKey = errors.New("keycrypto: encrypted private keys are not supported")

	// ErrInvalidKey means the PEM block was well-formed but the key inside failed to
	// parse or failed validation.
	ErrInvalidKey = errors.New("keycrypto: invalid private key")

	// ErrUnsupportedAlgorithm means the key (or requested algorithm) is not one of the
	// known algorithms
	ErrUnsupportedAlgorithm = errors.New("keycrypto: unsupported private key algorithm")

	// ErrCSRSigningNotSupported means the algorithm doesn't support signing CSRs
	ErrCSRSigningNotSupported = errors.New("keycrypto: CSR signing not supported by algorithm")
)
