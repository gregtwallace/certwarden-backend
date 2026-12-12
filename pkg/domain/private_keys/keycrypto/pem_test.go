package keycrypto

import (
	"bytes"
	"crypto/elliptic"
	"crypto/x509"
	"encoding/pem"
	"testing"
)

func TestPemEncode(t *testing.T) {
	t.Run("canonical PKCS#8 output for every algorithm", func(t *testing.T) {
		forEachAlgorithm(t, func(t *testing.T, d algorithmDetails) {
			key := fixtureFor(t, d, 0)

			got, err := pemEncode(key)
			if err != nil {
				t.Fatalf("pemEncode error: %v", err)
			}

			requireCanonicalFormat(t, got)

			// deterministic
			again, err := pemEncode(key)
			if err != nil {
				t.Fatalf("second pemEncode error: %v", err)
			}
			if got != again {
				t.Errorf("pemEncode is not deterministic")
			}

			// round-trips to the same key and algorithm
			decoded, alg, err := PEMDecode(got)
			if err != nil {
				t.Fatalf("PEMDecode error: %v", err)
			}
			if alg != d.algorithm {
				t.Errorf("algorithm = %s, want %s", alg, d.algorithm)
			}
			if !keysEqual(key, decoded) {
				t.Errorf("decoded key differs from the original")
			}
		})
	})

	t.Run("key that cannot be marshalled", func(t *testing.T) {
		got, err := pemEncode(fakeSigner{})

		requireErrorIs(t, err, ErrInvalidKey)
		if got != "" {
			t.Errorf("output = %q, want empty", got)
		}
	})
}

func TestPEMDecode(t *testing.T) {
	t.Run("accepts every supported encoding of every algorithm", func(t *testing.T) {
		forEachAlgorithm(t, func(t *testing.T, d algorithmDetails) {
			key := fixtureFor(t, d, 0)

			encodings := map[string]string{
				"PKCS8": pkcs8PEM(t, key),
			}

			// is there a legacy option?
			legacy := legacyPEM(t, key)
			if legacy != "" {
				encodings["legacy"] = legacy
			}

			for encName, canonical := range encodings {
				for variantName, input := range pemVariants(t, canonical) {
					t.Run(encName+"/"+variantName, func(t *testing.T) {
						got, alg, err := PEMDecode(input)
						if err != nil {
							t.Fatalf("PEMDecode error: %v", err)
						}
						if alg != d.algorithm {
							t.Errorf("algorithm = %s, want %s", alg, d.algorithm)
						}
						if !keysEqual(key, got) {
							t.Errorf("decoded key differs from the original")
						}
					})
				}
			}
		})
	})

	t.Run("rejects invalid input", func(t *testing.T) {
		for _, tc := range invalidKeyInputs(t) {
			t.Run(tc.name, func(t *testing.T) {
				key, alg, err := PEMDecode(tc.input)

				if err == nil {
					t.Fatalf("expected an error, got key %T (%s)", key, alg)
				}
				requireErrorIs(t, err, tc.wantErr)

				if key != nil {
					t.Errorf("key = %v, want nil", key)
				}
				if alg != AlgorithmUnknown {
					t.Errorf("algorithm = %q, want AlgorithmUnknown", string(alg))
				}

				requireNoKeyMaterial(t, err, tc.input)
			})
		}
	})
}

func TestPemDecodeSingleBlock(t *testing.T) {
	key := ecFixture(t, elliptic.P256(), 0)
	canonical := pkcs8PEM(t, key)
	der := pkcs8DER(t, key)

	t.Run("accepts a single block", func(t *testing.T) {
		for name, input := range pemVariants(t, canonical) {
			t.Run(name, func(t *testing.T) {
				block, err := pemDecodeSingleBlock(input)
				if err != nil {
					t.Fatalf("error: %v", err)
				}

				if block.Type != "PRIVATE KEY" {
					t.Errorf("Type = %q, want %q", block.Type, "PRIVATE KEY")
				}
				if !bytes.Equal(block.Bytes, der) {
					t.Errorf("Bytes differ from the encoded DER")
				}
			})
		}
	})

	t.Run("rejects anything else", func(t *testing.T) {
		pubDER, err := x509.MarshalPKIXPublicKey(key.Public())
		if err != nil {
			t.Fatal(err)
		}

		tests := []struct {
			name    string
			input   string
			wantErr error
		}{
			{"empty", "", ErrInvalidPEM},
			{"not PEM", "hello", ErrInvalidPEM},
			{"text before block", "hello\n" + canonical, ErrInvalidPEM},
			{"text after block", canonical + "hello", ErrInvalidPEM},
			{"two blocks", canonical + canonical, ErrInvalidPEM},
			{"unterminated block", "-----BEGIN PRIVATE KEY-----\nAAAA\n", ErrInvalidPEM},
			{"legacy encryption headers", string(pem.EncodeToMemory(&pem.Block{
				Type:    "RSA PRIVATE KEY",
				Headers: map[string]string{"Proc-Type": "4,ENCRYPTED", "DEK-Info": "AES-128-CBC,00"},
				Bytes:   []byte("x"),
			})), ErrEncryptedKey},
			{"other headers", string(pem.EncodeToMemory(&pem.Block{
				Type:    "PRIVATE KEY",
				Headers: map[string]string{"Comment": "hi"},
				Bytes:   der,
			})), ErrInvalidPEM},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				block, err := pemDecodeSingleBlock(tc.input)

				requireErrorIs(t, err, tc.wantErr)
				if block != nil {
					t.Errorf("block = %v, want nil", block)
				}
			})
		}

		// block *type* is not this function's concern: it returns any single,
		// header-free block and leaves type checking to PEMDecode
		block, err := pemDecodeSingleBlock(encodePEM("PUBLIC KEY", pubDER))
		if err != nil || block == nil || block.Type != "PUBLIC KEY" {
			t.Errorf("single PUBLIC KEY block: got (%v, %v), want the block back", block, err)
		}
	})
}
