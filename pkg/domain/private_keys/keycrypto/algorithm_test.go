package keycrypto

import (
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"strings"
	"testing"
)

func TestAlgorithm_Info(t *testing.T) {
	t.Run("known algorithms", func(t *testing.T) {
		for _, d := range knownAlgorithms {
			got := d.algorithm.Info()
			want := AlgorithmInfo{UniqueValue: string(d.algorithm), Name: d.name}

			if got != want {
				t.Errorf("%s: Info() = %+v, want %+v", d.algorithm, got, want)
			}
			if got.Name == "" {
				t.Errorf("%s: Info().Name is empty", d.algorithm)
			}
		}
	})

	t.Run("unknown algorithms", func(t *testing.T) {
		want := AlgorithmInfo{UniqueValue: "", Name: "unknown"}

		for _, alg := range []Algorithm{AlgorithmUnknown, "rsa1024", "RSA2048", " rsa2048"} {
			if got := alg.Info(); got != want {
				t.Errorf("Algorithm(%q).Info() = %+v, want %+v", string(alg), got, want)
			}
		}
	})

	t.Run("API JSON shape", func(t *testing.T) {
		got, err := json.Marshal(AlgorithmRSA2048.Info())
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}

		const want = `{"value":"rsa2048","name":"RSA 2048-bit"}`
		if string(got) != want {
			t.Errorf("JSON = %s, want %s", got, want)
		}
	})

	t.Run("Algorithm itself serializes as a plain string", func(t *testing.T) {
		got, err := json.Marshal(AlgorithmRSA2048)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}

		if string(got) != `"rsa2048"` {
			t.Errorf("JSON = %s, want %q", got, `"rsa2048"`)
		}
	})
}

func TestAlgorithm_details(t *testing.T) {
	t.Run("known algorithms", func(t *testing.T) {
		for _, d := range knownAlgorithms {
			got, ok := d.algorithm.details()
			if !ok {
				t.Errorf("%s: details() ok = false, want true", d.algorithm)
				continue
			}
			if got.algorithm != d.algorithm || got.name != d.name {
				t.Errorf("%s: details() = %+v, want entry for %s", d.algorithm, got, d.algorithm)
			}
		}
	})

	t.Run("unknown algorithms", func(t *testing.T) {
		for _, alg := range []Algorithm{AlgorithmUnknown, "rsa1024", "RSA2048"} {
			if _, ok := alg.details(); ok {
				t.Errorf("Algorithm(%q).details() ok = true, want false", string(alg))
			}
		}
	})
}

func TestAlgorithm_String(t *testing.T) {
	tests := []struct {
		alg  Algorithm
		want string
	}{
		{AlgorithmUnknown, "unknown"},
		{AlgorithmRSA2048, "rsa2048"},
		{AlgorithmECDSAp384, "ecdsap384"},
		// an unsupported value must still show up as itself (it helps debugging)
		{"rsa1024", "rsa1024"},
	}

	for _, tc := range tests {
		if got := tc.alg.String(); got != tc.want {
			t.Errorf("Algorithm(%q).String() = %q, want %q", string(tc.alg), got, tc.want)
		}
	}
}

func TestAlgorithm_CSRSignatureAlgorithm(t *testing.T) {
	t.Run("supported algorithms", func(t *testing.T) {
		tests := []struct {
			alg  Algorithm
			want x509.SignatureAlgorithm
		}{
			{AlgorithmRSA2048, x509.SHA256WithRSA},
			{AlgorithmRSA3072, x509.SHA256WithRSA},
			{AlgorithmRSA4096, x509.SHA256WithRSA},
			{AlgorithmECDSAp256, x509.ECDSAWithSHA256},
			{AlgorithmECDSAp384, x509.ECDSAWithSHA384},
			{AlgorithmMLDSA44, x509.MLDSA44},
		}

		for _, tc := range tests {
			got, err := tc.alg.CSRSignatureAlgorithm()
			if err != nil {
				t.Errorf("%s: unexpected error: %v", tc.alg, err)
			}
			if got != tc.want {
				t.Errorf("%s: got %v, want %v", tc.alg, got, tc.want)
			}
		}
	})

	t.Run("unknown algorithms", func(t *testing.T) {
		for _, alg := range []Algorithm{AlgorithmUnknown, "rsa1024"} {
			got, err := alg.CSRSignatureAlgorithm()

			requireErrorIs(t, err, ErrUnsupportedAlgorithm)
			if got != x509.UnknownSignatureAlgorithm {
				t.Errorf("Algorithm(%q): got %v, want UnknownSignatureAlgorithm", string(alg), got)
			}
		}

		// the error names the offending value
		_, err := Algorithm("rsa1024").CSRSignatureAlgorithm()
		if !strings.Contains(err.Error(), "rsa1024") {
			t.Errorf("error %q does not mention the algorithm", err)
		}
	})

	t.Run("registered algorithm without CSR support", func(t *testing.T) {
		// no real registry entry lacks CSR support, so register a temporary one.
		// This mutates package state, so tests in this file must not run in parallel.
		const alg Algorithm = "test-no-csr"

		detailsByAlgorithm[alg] = algorithmDetails{algorithm: alg, name: "test", rsaBits: 2048}
		t.Cleanup(func() { delete(detailsByAlgorithm, alg) })

		got, err := alg.CSRSignatureAlgorithm()

		requireErrorIs(t, err, ErrCSRSigningNotSupported)
		if got != x509.UnknownSignatureAlgorithm {
			t.Errorf("got %v, want UnknownSignatureAlgorithm", got)
		}
		if !strings.Contains(err.Error(), string(alg)) {
			t.Errorf("error %q does not mention the algorithm", err)
		}
	})
}

// TestAlgorithm_CSRSignatureAlgorithm_signsRealCSRs checks the actual contract:
// the signature algorithm the registry names for each Algorithm must produce a
// CSR that x509 accepts and verifies.
func TestAlgorithm_CSRSignatureAlgorithm_signsRealCSRs(t *testing.T) {
	forEachAlgorithm(t, func(t *testing.T, d algorithmDetails) {
		sigAlg, err := d.algorithm.CSRSignatureAlgorithm()
		if err != nil {
			t.Fatalf("CSRSignatureAlgorithm error: %v", err)
		}

		der, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{
			Subject:            pkix.Name{CommonName: "example.test"},
			SignatureAlgorithm: sigAlg,
		}, fixtureFor(t, d, 0))
		if err != nil {
			t.Fatalf("CreateCertificateRequest error: %v", err)
		}

		csr, err := x509.ParseCertificateRequest(der)
		if err != nil {
			t.Fatalf("ParseCertificateRequest error: %v", err)
		}

		if err := csr.CheckSignature(); err != nil {
			t.Errorf("CheckSignature error: %v", err)
		}
		if csr.SignatureAlgorithm != sigAlg {
			t.Errorf("CSR signature algorithm = %v, want %v", csr.SignatureAlgorithm, sigAlg)
		}
	})
}
