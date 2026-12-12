package keycrypto

import (
	"crypto/elliptic"
	"crypto/mldsa"
	"testing"
)

func TestValidateAndStandardizeKeyPEM(t *testing.T) {
	t.Run("every accepted encoding converges to one canonical form", func(t *testing.T) {
		forEachAlgorithm(t, func(t *testing.T, d algorithmDetails) {
			key := fixtureFor(t, d, 0)

			want, err := pemEncode(key)
			if err != nil {
				t.Fatalf("pemEncode error: %v", err)
			}

			inputs := map[string]string{}
			for name, v := range pemVariants(t, pkcs8PEM(t, key)) {
				inputs["PKCS8/"+name] = v
			}
			// only if there is a legacy version
			legacy := legacyPEM(t, key)
			if legacy != "" {
				for name, v := range pemVariants(t, legacy) {
					inputs["legacy/"+name] = v
				}
			}

			for name, input := range inputs {
				t.Run(name, func(t *testing.T) {
					got, alg, err := ValidateAndStandardizeKeyPEM(input)
					if err != nil {
						t.Fatalf("error: %v", err)
					}

					if got != want {
						t.Errorf("standardized PEM differs from the canonical encoding")
					}
					if alg != d.algorithm {
						t.Errorf("algorithm = %s, want %s", alg, d.algorithm)
					}
				})
			}
		})
	})

	t.Run("output is canonical and idempotent", func(t *testing.T) {
		forEachAlgorithm(t, func(t *testing.T, d algorithmDetails) {
			input := legacyPEM(t, fixtureFor(t, d, 0))
			if input == "" {
				// no legacy, skip test
				return
			}

			first, _, err := ValidateAndStandardizeKeyPEM(input)
			if err != nil {
				t.Fatalf("error: %v", err)
			}

			requireCanonicalFormat(t, first)

			second, _, err := ValidateAndStandardizeKeyPEM(first)
			if err != nil {
				t.Fatalf("second pass error: %v", err)
			}
			if second != first {
				t.Errorf("standardizing twice changed the output")
			}
		})
	})

	t.Run("different keys stay different", func(t *testing.T) {
		tests := []struct {
			name string
			a, b any
		}{
			{"RSA 2048", rsaFixture(t, 2048, 0), rsaFixture(t, 2048, 1)},
			{"ECDSA P-256", ecFixture(t, elliptic.P256(), 0), ecFixture(t, elliptic.P256(), 1)},
			{"ML-DSA-44", mlFixture(t, mldsa.MLDSA44(), 0), mlFixture(t, mldsa.MLDSA44(), 1)},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				a, _, err := ValidateAndStandardizeKeyPEM(pkcs8PEM(t, tc.a))
				if err != nil {
					t.Fatal(err)
				}
				b, _, err := ValidateAndStandardizeKeyPEM(pkcs8PEM(t, tc.b))
				if err != nil {
					t.Fatal(err)
				}

				if a == b {
					t.Errorf("two different keys standardized to the same PEM")
				}
			})
		}
	})

	t.Run("rejects invalid input", func(t *testing.T) {
		for _, tc := range invalidKeyInputs(t) {
			t.Run(tc.name, func(t *testing.T) {
				got, alg, err := ValidateAndStandardizeKeyPEM(tc.input)

				if err == nil {
					t.Fatalf("expected an error, got PEM (%s)", alg)
				}
				requireErrorIs(t, err, tc.wantErr)

				if got != "" {
					t.Errorf("PEM = %q, want empty", got)
				}
				if alg != AlgorithmUnknown {
					t.Errorf("algorithm = %q, want AlgorithmUnknown", string(alg))
				}

				requireNoKeyMaterial(t, err, tc.input)
			})
		}
	})
}
