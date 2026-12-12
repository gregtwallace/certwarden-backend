package keycrypto

import (
	"crypto/x509"
	"fmt"
)

// Algorithm is a unique string value for each supported algorithm
type Algorithm string

// AlgorithmInfo is the exported JSON shape of an Algorithm for use in
// the API.
type AlgorithmInfo struct {
	UniqueValue string `json:"value"` // Algorithm's unique string value
	Name        string `json:"name"`
}

// Info returns a JSON struct for transmitting details about an Algorithm over
// the API
func (alg Algorithm) Info() AlgorithmInfo {
	// get alg details
	detail, ok := alg.details()
	if !ok {
		return AlgorithmInfo{
			UniqueValue: "",
			Name:        "unknown",
		}
	}

	return AlgorithmInfo{
		UniqueValue: string(detail.algorithm),
		Name:        detail.name,
	}
}

// details returns the algorithmDetails for the specified Algorithm;
// ok is set to false if the Algorithm is not supported (i.e., doesn't
// exist in the list)
func (alg Algorithm) details() (_ algorithmDetails, ok bool) {
	det, ok := detailsByAlgorithm[alg]
	return det, ok
}

// String implements the fmt.Stringer interface
func (alg Algorithm) String() string {
	if alg == AlgorithmUnknown {
		return "unknown"
	}

	return string(alg)
}

// CSRSignatureAlgorithm returns the x509.SignatureAlgorithm to use when signing a CSR
// with a key of this Algorithm. If the Algorithm is invalid or does not support
// signing a CSR, an error is returned instead.
func (alg Algorithm) CSRSignatureAlgorithm() (x509.SignatureAlgorithm, error) {
	detail, ok := alg.details()
	if !ok {
		return x509.UnknownSignatureAlgorithm, fmt.Errorf("%w: %s", ErrUnsupportedAlgorithm, alg)
	}

	// algorithm doesn't support signing CSR
	if detail.csrSignatureAlgorithm == x509.UnknownSignatureAlgorithm {
		return x509.UnknownSignatureAlgorithm, fmt.Errorf("%w: %s", ErrCSRSigningNotSupported, alg)
	}

	return detail.csrSignatureAlgorithm, nil
}
