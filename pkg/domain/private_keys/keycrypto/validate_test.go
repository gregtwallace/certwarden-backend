package keycrypto

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/mldsa"
	"crypto/rsa"
	"errors"
	"math/big"
	"strings"
	"testing"
)

func TestIdentifyKey(t *testing.T) {
	t.Run("supported keys", func(t *testing.T) {
		forEachAlgorithm(t, func(t *testing.T, d algorithmDetails) {
			got, err := identifyKey(fixtureFor(t, d, 0))
			if err != nil {
				t.Fatalf("error: %v", err)
			}
			if got != d.algorithm {
				t.Errorf("got %s, want %s", got, d.algorithm)
			}
		})
	})

	t.Run("unsupported key types", func(t *testing.T) {
		rsaValue := *rsaFixture(t, 2048, 0) // a value, not the *rsa.PrivateKey we accept

		tests := []struct {
			name string
			key  any
		}{
			{"nil", nil},
			{"Ed25519", ed25519Fixture(t)},
			{"ECDSA public key", &ecdsa.PublicKey{Curve: elliptic.P256()}},
			{"RSA key by value", rsaValue},
			{"string", "not a key"},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				got, err := identifyKey(tc.key)

				requireErrorIs(t, err, ErrUnsupportedAlgorithm)
				if got != AlgorithmUnknown {
					t.Errorf("algorithm = %q, want AlgorithmUnknown", string(got))
				}
			})
		}
	})

	t.Run("dispatches to the type-specific validators", func(t *testing.T) {
		// an invalid RSA key reports ErrInvalidKey, not "unsupported"
		_, err := identifyKey(&rsa.PrivateKey{})
		requireErrorIs(t, err, ErrInvalidKey)

		// an unsupported ECDSA curve reports "unsupported"
		_, err = identifyKey(ecFixture(t, elliptic.P521(), 0))
		requireErrorIs(t, err, ErrUnsupportedAlgorithm)

		// an unsupported ML-DSA parameter set reports "unsupported"
		_, err = identifyKey(mldsaFixture(t, mldsa.MLDSA65(), 0))
		requireErrorIs(t, err, ErrUnsupportedAlgorithm)
	})
}

func TestValidateMLDSAKey(t *testing.T) {
	t.Run("supported parameter set", func(t *testing.T) {
		got, err := validateMLDSAKey(mldsaFixture(t, mldsa.MLDSA44(), 0))
		if err != nil {
			t.Fatalf("error: %v", err)
		}
		if got != AlgorithmMLDSA44 {
			t.Errorf("got %s, want %s", got, AlgorithmMLDSA44)
		}
	})

	t.Run("unsupported parameter sets", func(t *testing.T) {
		tests := []struct {
			name   string
			params mldsa.Parameters
		}{
			{"ML-DSA-65", mldsa.MLDSA65()},
			{"ML-DSA-87", mldsa.MLDSA87()},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				got, err := validateMLDSAKey(mldsaFixture(t, tc.params, 0))

				requireErrorIs(t, err, ErrUnsupportedAlgorithm)
				if errors.Is(err, ErrInvalidKey) {
					t.Errorf("a valid key of an unlisted parameter set must not be reported as invalid: %v", err)
				}
				if !strings.Contains(err.Error(), tc.name) {
					t.Errorf("error %q does not mention the parameter set", err)
				}
				if got != AlgorithmUnknown {
					t.Errorf("algorithm = %q, want AlgorithmUnknown", string(got))
				}
			})
		}
	})
}

func TestValidateRSAKey(t *testing.T) {
	good := rsaFixture(t, 2048, 0)

	t.Run("supported sizes", func(t *testing.T) {
		for _, d := range knownAlgorithms {
			if d.rsaBits == 0 {
				continue
			}

			t.Run(string(d.algorithm), func(t *testing.T) {
				if testing.Short() && d.rsaBits > 2048 {
					t.Skip("skipping slow RSA key generation in -short mode")
				}

				got, err := validateRSAKey(rsaFixture(t, d.rsaBits, 0))
				if err != nil {
					t.Fatalf("error: %v", err)
				}
				if got != d.algorithm {
					t.Errorf("got %s, want %s", got, d.algorithm)
				}
			})
		}
	})

	t.Run("unsupported size", func(t *testing.T) {
		got, err := validateRSAKey(rsaFixture(t, 1024, 0))

		requireErrorIs(t, err, ErrUnsupportedAlgorithm)
		if !strings.Contains(err.Error(), "1024-bit") {
			t.Errorf("error %q does not mention the key size", err)
		}
		if got != AlgorithmUnknown {
			t.Errorf("algorithm = %q, want AlgorithmUnknown", string(got))
		}
	})

	t.Run("non-standard public exponent", func(t *testing.T) {
		got, err := validateRSAKey(exponent3Key(t))

		requireErrorIs(t, err, ErrUnsupportedAlgorithm)
		if !strings.Contains(err.Error(), "exponent 3") {
			t.Errorf("error %q does not mention the exponent", err)
		}
		if got != AlgorithmUnknown {
			t.Errorf("algorithm = %q, want AlgorithmUnknown", string(got))
		}
	})

	t.Run("defective keys", func(t *testing.T) {
		tests := []struct {
			name string
			key  *rsa.PrivateKey
		}{
			{
				name: "modulus does not match the primes",
				key: &rsa.PrivateKey{
					N:      new(big.Int).Add(good.N, big.NewInt(2)),
					E:      good.E,
					D:      good.D,
					Primes: good.Primes,
				},
			},
			{
				name: "missing primes",
				key:  &rsa.PrivateKey{PublicKey: good.PublicKey, D: good.D},
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				got, err := validateRSAKey(tc.key)

				requireErrorIs(t, err, ErrInvalidKey)
				if errors.Is(err, ErrUnsupportedAlgorithm) {
					t.Errorf("defective key must not be reported as merely unsupported: %v", err)
				}
				if got != AlgorithmUnknown {
					t.Errorf("algorithm = %q, want AlgorithmUnknown", string(got))
				}
			})
		}
	})
}

func TestValidateECDSAKey(t *testing.T) {
	t.Run("supported curves", func(t *testing.T) {
		for _, d := range knownAlgorithms {
			if d.curve == nil {
				continue
			}

			t.Run(string(d.algorithm), func(t *testing.T) {
				got, err := validateECDSAKey(ecFixture(t, d.curve, 0))
				if err != nil {
					t.Fatalf("error: %v", err)
				}
				if got != d.algorithm {
					t.Errorf("got %s, want %s", got, d.algorithm)
				}
			})
		}
	})

	t.Run("unsupported curves", func(t *testing.T) {
		tests := []struct {
			curve elliptic.Curve
			name  string
		}{
			{elliptic.P521(), "P-521"},
			{elliptic.P224(), "P-224"},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				got, err := validateECDSAKey(ecFixture(t, tc.curve, 0))

				requireErrorIs(t, err, ErrUnsupportedAlgorithm)
				if !strings.Contains(err.Error(), tc.name) {
					t.Errorf("error %q does not mention the curve", err)
				}
				if got != AlgorithmUnknown {
					t.Errorf("algorithm = %q, want AlgorithmUnknown", string(got))
				}
			})
		}
	})

	t.Run("defective keys", func(t *testing.T) {
		curve := elliptic.P256()
		good := ecFixture(t, curve, 0)

		tests := []struct {
			name string
			key  *ecdsa.PrivateKey
		}{
			{
				name: "no curve",
				key:  &ecdsa.PrivateKey{},
			},
			{
				name: "private scalar is zero",
				//nolint:staticcheck // Deliberately creating something bad
				key: &ecdsa.PrivateKey{PublicKey: good.PublicKey, D: big.NewInt(0)},
			},
			{
				name: "private scalar equals the group order",
				//nolint:staticcheck // Deliberately creating something bad
				key: &ecdsa.PrivateKey{PublicKey: good.PublicKey, D: new(big.Int).Set(curve.Params().N)},
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				got, err := validateECDSAKey(tc.key)

				requireErrorIs(t, err, ErrInvalidKey)
				if errors.Is(err, ErrUnsupportedAlgorithm) {
					t.Errorf("defective key must not be reported as merely unsupported: %v", err)
				}
				if got != AlgorithmUnknown {
					t.Errorf("algorithm = %q, want AlgorithmUnknown", string(got))
				}
			})
		}
	})
}
