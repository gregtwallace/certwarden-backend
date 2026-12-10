package key_crypto

import (
	"crypto/x509"
	"encoding/json"
	"errors"
)

var errUnsupportedAlgorithm = errors.New("unsupported algorithm")

// Algorithm is used as an enum of the supported private key algorithms
type Algorithm int

// define available Algorithms
const (
	UnknownAlgorithm Algorithm = iota

	AlgorithmRSA2048
	AlgorithmRSA3072
	AlgorithmRSA4096
	AlgorithmECDSAp256
	AlgorithmECDSAp384
)

// MarshalJSON implements JSON Marshalling for Algorithm (returning a json struct
// with the value and name details)
func (alg Algorithm) MarshalJSON() (data []byte, err error) {
	// get alg details
	details := alg.details()

	// put the exportable details into an exportable struct
	output := struct {
		StorageValue string `json:"value"`
		Name         string `json:"name"`
	}{
		StorageValue: details.storageValue,
		Name:         details.name,
	}

	// return details marshalled
	return json.Marshal(output)
}

// custom UnmarshalJSON not needed at present

// details returns the full details for the Algorithm.
func (alg Algorithm) details() algorithmDetails {
	for i := range keyAlgorithmDetails {
		if alg == keyAlgorithmDetails[i].algorithm {
			return keyAlgorithmDetails[i]
		}
	}

	// no details exist
	return algorithmDetails{}
}

// CsrSigningAlg returns the x509.SignatureAlgorithm for the Algorithm.
func (alg Algorithm) CsrSigningAlg() x509.SignatureAlgorithm {
	return alg.details().csrSignatureAlgorithm
}

// StorageValue returns the storage value of the Algorithm
func (alg Algorithm) StorageValue() string {
	return alg.details().storageValue
}
