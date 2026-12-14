package keycrypto

import (
	"crypto/elliptic"
	"crypto/mldsa"
	"crypto/x509"
	"fmt"
)

// Unique Algorithm identifier definitions - do NOT remove or change any even if
// disabled or deprecated from app as they may still exist in storage; these
// string values are used to identify key types within storage
const (
	AlgorithmUnknown Algorithm = ""

	AlgorithmRSA2048   Algorithm = "rsa2048"
	AlgorithmRSA3072   Algorithm = "rsa3072"
	AlgorithmRSA4096   Algorithm = "rsa4096"
	AlgorithmECDSAp256 Algorithm = "ecdsap256"
	AlgorithmECDSAp384 Algorithm = "ecdsap384"
	AlgorithmMLDSA44   Algorithm = "mldsa44"
)

// algorithmDetails contains all of the information about any known Algorithm
type algorithmDetails struct {
	algorithm             Algorithm
	name                  string
	csrSignatureAlgorithm x509.SignatureAlgorithm

	rsaBits int              // set for RSA algorithms
	curve   elliptic.Curve   // set for ECDSA algorithms
	params  mldsa.Parameters // set for ML-DSA algorithms
}

// isRSA reports whether the entry describes an RSA algorithm.
func (d *algorithmDetails) isRSA() bool { return d.rsaBits > 0 }

// isECDSA reports whether the entry describes an ECDSA algorithm.
func (d *algorithmDetails) isECDSA() bool { return d.curve != nil }

// isMLDSA reports whether the entry describes an ML-DSA algorithm.
func (d *algorithmDetails) isMLDSA() bool { return d.params.String() != "" }

// keyTypeCount returns how many of rsaBits, curve, and params are set. A valid
// entry sets exactly one.
func (d *algorithmDetails) keyTypeCount() int {
	count := 0
	if d.isRSA() {
		count++
	}
	if d.isECDSA() {
		count++
	}
	if d.isMLDSA() {
		count++
	}
	return count
}

// knownAlgorithms is the single source of truth for all key Algorithms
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
	{
		algorithm:             AlgorithmMLDSA44,
		name:                  "ML-DSA-44",
		csrSignatureAlgorithm: x509.MLDSA44,
		params:                mldsa.MLDSA44(),
	},
}

// detailsByAlgorithm is a map derived from knownAlgorithms
var detailsByAlgorithm = buildDetailsByAlgorithm(knownAlgorithms)

// buildDetailsByAlgorithm builds the lookup map for a list of algorithms. It panics
// if the list is malformed
func buildDetailsByAlgorithm(list []algorithmDetails) map[Algorithm]algorithmDetails {
	result := make(map[Algorithm]algorithmDetails, len(list))

	for _, detail := range list {
		if detail.algorithm == AlgorithmUnknown {
			panic("keycrypto: registry entry uses AlgorithmUnknown")
		}

		// ensure exactly 1 key type
		if detail.keyTypeCount() != 1 {
			panic(fmt.Sprintf("keycrypto: %s must set exactly one of rsaBits, curve, or params", detail.algorithm))
		}

		_, dupe := result[detail.algorithm]
		if dupe {
			panic(fmt.Sprintf("keycrypto: duplicate algorithm %q", detail.algorithm))
		}

		result[detail.algorithm] = detail
	}

	return result
}

// AllAlgorithmInfos returns a slice of all supported Algorithms Infos
func AllAlgorithmInfos() []AlgorithmInfo {
	algInfos := make([]AlgorithmInfo, 0, len(knownAlgorithms))

	for i := range knownAlgorithms {
		algInfos = append(algInfos, knownAlgorithms[i].algorithm.Info())
	}

	return algInfos
}

// AlgorithmByUniqueValue returns an Algorithm based on its unique string
// value, or AlgorithmUnknown if there is no match.
func AlgorithmByUniqueValue(value string) Algorithm {
	if d, ok := detailsByAlgorithm[Algorithm(value)]; ok {
		return d.algorithm
	}
	return AlgorithmUnknown
}
