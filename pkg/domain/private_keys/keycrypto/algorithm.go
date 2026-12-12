package keycrypto

import (
	"crypto/x509"
	"encoding/json"
	"fmt"
)

// Algorithm is a unique string value for each supported algorithm
type Algorithm string

// algorithmJSON is the exported JSON shape of an Algorithm.
type algorithmJSON struct {
	UniqueValue string `json:"value"` // Algorithm's unique string value
	Name        string `json:"name"`
}

// MarshalJSON implements JSON Marshalling for Algorithm (returning a json struct
// with the value and name details)
func (alg Algorithm) MarshalJSON() (data []byte, err error) {
	// get alg details
	detail, _ := alg.details()

	// put the exportable details into an exportable struct
	output := algorithmJSON{
		UniqueValue: string(detail.algorithm),
		Name:        detail.name,
	}

	// return details marshalled
	return json.Marshal(output)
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
	if detail, ok := alg.details(); ok {
		return string(detail.algorithm)
	}

	return "unknown"
}

// CSRSignatureAlgorithm returns the x509.SignatureAlgorithm to use when signing a CSR
// with a key of this Algorithm (x509.UnknownSignatureAlgorithm if unknown).
func (alg Algorithm) CSRSignatureAlgorithm() (x509.SignatureAlgorithm, error) {
	detail, ok := alg.details()
	if !ok {
		return x509.UnknownSignatureAlgorithm, ErrUnsupportedAlgorithm
	}

	// algorithm doesn't support signing CSR
	if detail.csrSignatureAlgorithm == x509.UnknownSignatureAlgorithm {
		return x509.UnknownSignatureAlgorithm, fmt.Errorf("%w: %s", ErrCSRSigningNotSupported, alg)
	}

	return detail.csrSignatureAlgorithm, nil
}
