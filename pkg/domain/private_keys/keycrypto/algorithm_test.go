package keycrypto

import (
	"crypto/x509"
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
		// ML-DSA-44 is registered without a csrSignatureAlgorithm
		got, err := AlgorithmMLDSA44.CSRSignatureAlgorithm()

		requireErrorIs(t, err, ErrCSRSigningNotSupported)
		if got != x509.UnknownSignatureAlgorithm {
			t.Errorf("got %v, want UnknownSignatureAlgorithm", got)
		}
		if !strings.Contains(err.Error(), "mldsa44") {
			t.Errorf("error %q does not mention the algorithm", err)
		}
	})
}
