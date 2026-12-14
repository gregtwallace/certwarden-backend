package keycrypto

import (
	"crypto/ecdsa"
	"crypto/mldsa"
	"crypto/rsa"
	"strings"
	"testing"
)

func TestAlgorithm_generateKey(t *testing.T) {
	t.Run("generates the requested type and parameters", func(t *testing.T) {
		forEachAlgorithm(t, func(t *testing.T, d algorithmDetails) {
			key, err := d.algorithm.generateKey()
			if err != nil {
				t.Fatalf("generateKey() error: %v", err)
			}

			switch k := key.(type) {
			case *rsa.PrivateKey:
				if d.rsaBits == 0 {
					t.Fatalf("got an RSA key for %s", d.algorithm)
				}
				if got := k.N.BitLen(); got != d.rsaBits {
					t.Errorf("modulus is %d bits, want %d", got, d.rsaBits)
				}
				if k.E != 65537 {
					t.Errorf("public exponent = %d, want 65537", k.E)
				}
				if err := k.Validate(); err != nil {
					t.Errorf("generated key fails Validate: %v", err)
				}

			case *ecdsa.PrivateKey:
				if d.curve == nil {
					t.Fatalf("got an ECDSA key for %s", d.algorithm)
				}
				if got, want := k.Curve.Params().Name, d.curve.Params().Name; got != want {
					t.Errorf("curve = %s, want %s", got, want)
				}

			case *mldsa.PrivateKey:
				if d.params.String() == "" {
					t.Fatalf("got an ML-DSA key for %s", d.algorithm)
				}
				if got := k.PublicKey().Parameters(); got != d.params {
					t.Errorf("parameters = %s, want %s", got, d.params)
				}
				if got := len(k.Bytes()); got != mldsa.PrivateKeySize {
					t.Errorf("seed is %d bytes, want %d", got, mldsa.PrivateKeySize)
				}

			default:
				t.Fatalf("unexpected key type %T", key)
			}

			// what we generate must be recognized as what we asked for
			got, err := identifyKey(key)
			if err != nil {
				t.Fatalf("identifyKey on generated key: %v", err)
			}
			if got != d.algorithm {
				t.Errorf("identifyKey = %s, want %s", got, d.algorithm)
			}

			// keys must be fresh each time (skipped for slow RSA sizes)
			if d.curve != nil || d.rsaBits <= 2048 {
				other, err := d.algorithm.generateKey()
				if err != nil {
					t.Fatalf("second generateKey() error: %v", err)
				}
				if keysEqual(key, other) {
					t.Errorf("two generated keys are identical")
				}
			}
		})
	})

	t.Run("unsupported algorithms", func(t *testing.T) {
		for _, alg := range []Algorithm{AlgorithmUnknown, "rsa1024", "ecdsap521"} {
			key, err := alg.generateKey()

			requireErrorIs(t, err, ErrUnsupportedAlgorithm)
			if key != nil {
				t.Errorf("Algorithm(%q): key = %v, want nil", string(alg), key)
			}
		}

		// the error names the offending value
		_, err := Algorithm("rsa1024").generateKey()
		if !strings.Contains(err.Error(), "rsa1024") {
			t.Errorf("error %q does not mention the algorithm", err)
		}
	})
}

func TestAlgorithm_GenerateKeyPEM(t *testing.T) {
	t.Run("produces canonical PKCS#8 PEM for the requested algorithm", func(t *testing.T) {
		forEachAlgorithm(t, func(t *testing.T, d algorithmDetails) {
			got, err := d.algorithm.GenerateKeyPEM()
			if err != nil {
				t.Fatalf("GenerateKeyPEM() error: %v", err)
			}

			requireCanonicalFormat(t, got)

			// decodes back to the same algorithm
			_, alg, err := PEMDecode(got)
			if err != nil {
				t.Fatalf("PEMDecode(generated) error: %v", err)
			}
			if alg != d.algorithm {
				t.Errorf("decoded algorithm = %s, want %s", alg, d.algorithm)
			}

			// already standardized: standardizing changes nothing
			standardized, _, err := ValidateAndStandardizeKeyPEM(got)
			if err != nil {
				t.Fatalf("ValidateAndStandardizeKeyPEM(generated) error: %v", err)
			}
			if standardized != got {
				t.Errorf("generated PEM is not already in standardized form")
			}
		})
	})

	t.Run("generates a different key each call", func(t *testing.T) {
		a, err := AlgorithmECDSAp256.GenerateKeyPEM()
		if err != nil {
			t.Fatal(err)
		}
		b, err := AlgorithmECDSAp256.GenerateKeyPEM()
		if err != nil {
			t.Fatal(err)
		}

		if a == b {
			t.Errorf("two calls returned the same PEM")
		}
	})

	t.Run("unsupported algorithms", func(t *testing.T) {
		for _, alg := range []Algorithm{AlgorithmUnknown, "rsa1024"} {
			got, err := alg.GenerateKeyPEM()

			requireErrorIs(t, err, ErrUnsupportedAlgorithm)
			if got != "" {
				t.Errorf("Algorithm(%q): PEM = %q, want empty", string(alg), got)
			}
		}
	})
}
