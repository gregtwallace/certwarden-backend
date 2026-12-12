package keycrypto

import (
	"crypto/elliptic"
	"crypto/x509"
	"fmt"
)

// Unique Algorithm idenfitier definitions - do NOT remove or change any even if
// disabled or deprecated from app as they may still exist in storage; these
// string values are used to identify key types within storage
const (
	AlgorithmUnknown Algorithm = ""

	AlgorithmRSA2048   Algorithm = "rsa2048"
	AlgorithmRSA3072   Algorithm = "rsa3072"
	AlgorithmRSA4096   Algorithm = "rsa4096"
	AlgorithmECDSAp256 Algorithm = "ecdsap256"
	AlgorithmECDSAp384 Algorithm = "ecdsap384"
)

// algorithmDetail contains all of the information about any known Algorithm
type algorithmDetails struct {
	algorithm             Algorithm
	name                  string
	csrSignatureAlgorithm x509.SignatureAlgorithm

	rsaBits int            // set for RSA algorithms
	curve   elliptic.Curve // set for ECDSA algorithms
}

// knownAlgorithms is the single source of truth for all key Algorithm's
// supported by this application
var knownAlgorithms = []algorithmDetails{
	{
		algorithm:             AlgorithmRSA2048,
		name:                  "RSA 2048-bit",
		csrSignatureAlgorithm: x509.SHA256WithRSA,
		rsaBits:               2048,
	},
	{
		algorithm:             AlgorithmRSA3072,
		name:                  "RSA 3072-bit",
		csrSignatureAlgorithm: x509.SHA256WithRSA,
		rsaBits:               3072,
	},
	{
		algorithm:             AlgorithmRSA4096,
		name:                  "RSA 4096-bit",
		csrSignatureAlgorithm: x509.SHA256WithRSA,
		rsaBits:               4096,
	},
	{
		algorithm:             AlgorithmECDSAp256,
		name:                  "ECDSA P-256",
		csrSignatureAlgorithm: x509.ECDSAWithSHA256,
		curve:                 elliptic.P256(),
	},
	{
		algorithm:             AlgorithmECDSAp384,
		name:                  "ECDSA P-384",
		csrSignatureAlgorithm: x509.ECDSAWithSHA384,
		curve:                 elliptic.P384(),
	},
}

// use init to parse and validate the Algorithm list
var (
	detailsByAlgorithm map[Algorithm]algorithmDetails
)

func init() {
	detailsByAlgorithm = make(map[Algorithm]algorithmDetails, len(knownAlgorithms))

	for _, alg := range knownAlgorithms {
		switch {
		case alg.algorithm == AlgorithmUnknown:
			panic("keycrypto: registry entry uses AlgorithmUnknown")
		case (alg.rsaBits > 0) == (alg.curve != nil):
			panic(fmt.Sprintf("keycrypto: %s must set exactly one of rsaBits or curve", alg.algorithm))
		}

		_, dupe := detailsByAlgorithm[alg.algorithm]
		if dupe {
			panic(fmt.Sprintf("keycrypto: duplicate algorithm %q", alg.algorithm))
		}

		detailsByAlgorithm[alg.algorithm] = alg
	}
}

// ListOfAlgorithms returns a slice of all supported Algorithms
func ListOfAlgorithms() []Algorithm {
	algs := make([]Algorithm, 0, len(knownAlgorithms))
	for i := range knownAlgorithms {
		algs = append(algs, knownAlgorithms[i].algorithm)
	}
	return algs
}

// AlgorithmByUniqueValue returns an Algorithm based on its unique string
// value, or AlgorithmUnknown if there is no match.
func AlgorithmByUniqueValue(value string) Algorithm {
	if d, ok := detailsByAlgorithm[(Algorithm)(value)]; ok {
		return d.algorithm
	}
	return AlgorithmUnknown
}
