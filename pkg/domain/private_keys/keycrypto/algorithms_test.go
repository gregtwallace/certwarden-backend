package keycrypto

import (
	"crypto/elliptic"
	"crypto/mldsa"
	"crypto/x509"
	"testing"
)

func TestKnownAlgorithms(t *testing.T) {
	t.Run("identifiers are stable", func(t *testing.T) {
		// These strings are persisted in storage. Changing or removing one
		// orphans every key stored under it, so this test must fail loudly.
		want := map[Algorithm]string{
			AlgorithmUnknown:   "",
			AlgorithmRSA2048:   "rsa2048",
			AlgorithmRSA3072:   "rsa3072",
			AlgorithmRSA4096:   "rsa4096",
			AlgorithmECDSAp256: "ecdsap256",
			AlgorithmECDSAp384: "ecdsap384",
			AlgorithmMLDSA44:   "mldsa44",
		}

		for alg, literal := range want {
			if string(alg) != literal {
				t.Errorf("identifier changed: got %q, want %q", string(alg), literal)
			}
		}
	})

	t.Run("registry contains exactly the expected algorithms", func(t *testing.T) {
		// If you add or remove an algorithm, update this list on purpose.
		registered := []Algorithm{
			AlgorithmRSA2048,
			AlgorithmRSA3072,
			AlgorithmRSA4096,
			AlgorithmECDSAp256,
			AlgorithmECDSAp384,
			AlgorithmMLDSA44,
		}

		for _, alg := range registered {
			if _, ok := alg.details(); !ok {
				t.Errorf("%s is not in the registry", alg)
			}
		}

		if len(knownAlgorithms) != len(registered) {
			t.Errorf("registry has %d entries, test expects %d", len(knownAlgorithms), len(registered))
		}
	})

	t.Run("entries are well formed", func(t *testing.T) {
		for _, d := range knownAlgorithms {
			if d.algorithm == AlgorithmUnknown {
				t.Errorf("entry %q uses AlgorithmUnknown", d.name)
			}
			if d.name == "" {
				t.Errorf("%s: empty name", d.algorithm)
			}
			if d.csrSignatureAlgorithm == x509.UnknownSignatureAlgorithm {
				t.Errorf("%s: no CSR signature algorithm", d.algorithm)
			}
			if d.keyTypeCount() != 1 {
				t.Errorf("%s: must set exactly one of rsaBits, curve, or params", d.algorithm)
			}
		}
	})

	t.Run("lookup map matches the list", func(t *testing.T) {
		if len(detailsByAlgorithm) != len(knownAlgorithms) {
			t.Errorf("map has %d entries, list has %d", len(detailsByAlgorithm), len(knownAlgorithms))
		}

		for _, d := range knownAlgorithms {
			got, ok := detailsByAlgorithm[d.algorithm]
			if !ok || got.algorithm != d.algorithm || got.name != d.name {
				t.Errorf("%s: map entry %+v does not match list entry", d.algorithm, got)
			}
		}
	})
}

func TestBuildDetailsByAlgorithm(t *testing.T) {
	validRSA := algorithmDetails{
		algorithm:             "test-rsa",
		name:                  "test RSA",
		csrSignatureAlgorithm: x509.SHA256WithRSA,
		rsaBits:               2048,
	}
	validEC := algorithmDetails{
		algorithm:             "test-ec",
		name:                  "test EC",
		csrSignatureAlgorithm: x509.ECDSAWithSHA256,
		curve:                 elliptic.P256(),
	}
	validMLDSA := algorithmDetails{
		algorithm: "test-mldsa",
		name:      "test ML-DSA",
		params:    mldsa.MLDSA44(),
	}

	t.Run("valid lists", func(t *testing.T) {
		tests := []struct {
			name string
			list []algorithmDetails
		}{
			{"empty", nil},
			{"one entry", []algorithmDetails{validRSA}},
			{"mixed entries", []algorithmDetails{validRSA, validEC, validMLDSA}},
			{"the real registry", knownAlgorithms},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				got := buildDetailsByAlgorithm(tc.list)

				if got == nil {
					t.Fatal("returned nil map")
				}
				if len(got) != len(tc.list) {
					t.Errorf("map has %d entries, want %d", len(got), len(tc.list))
				}
				for _, d := range tc.list {
					if _, ok := got[d.algorithm]; !ok {
						t.Errorf("missing entry for %s", d.algorithm)
					}
				}
			})
		}
	})

	t.Run("malformed lists panic", func(t *testing.T) {
		tests := []struct {
			name      string
			list      []algorithmDetails
			wantPanic string
		}{
			{
				name:      "unknown algorithm identifier",
				list:      []algorithmDetails{{algorithm: AlgorithmUnknown, rsaBits: 2048}},
				wantPanic: "AlgorithmUnknown",
			},
			{
				name:      "no key type set",
				list:      []algorithmDetails{{algorithm: "test-neither"}},
				wantPanic: "exactly one of rsaBits, curve, or params",
			},
			{
				name:      "rsaBits and curve",
				list:      []algorithmDetails{{algorithm: "test-both", rsaBits: 2048, curve: elliptic.P256()}},
				wantPanic: "exactly one of rsaBits, curve, or params",
			},
			{
				name:      "rsaBits and params",
				list:      []algorithmDetails{{algorithm: "test-rsa-mldsa", rsaBits: 2048, params: mldsa.MLDSA44()}},
				wantPanic: "exactly one of rsaBits, curve, or params",
			},
			{
				name:      "curve and params",
				list:      []algorithmDetails{{algorithm: "test-ec-mldsa", curve: elliptic.P256(), params: mldsa.MLDSA44()}},
				wantPanic: "exactly one of rsaBits, curve, or params",
			},
			{
				name: "all three key types",
				list: []algorithmDetails{{
					algorithm: "test-all", rsaBits: 2048, curve: elliptic.P256(), params: mldsa.MLDSA44(),
				}},
				wantPanic: "exactly one of rsaBits, curve, or params",
			},
			{
				name:      "duplicate identifier",
				list:      []algorithmDetails{validRSA, validEC, validRSA},
				wantPanic: "duplicate algorithm",
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				requirePanic(t, tc.wantPanic, func() { buildDetailsByAlgorithm(tc.list) })
			})
		}
	})
}

func TestAllAlgorithmInfos(t *testing.T) {
	got := AllAlgorithmInfos()

	if len(got) != len(knownAlgorithms) {
		t.Fatalf("got %d infos, want %d", len(got), len(knownAlgorithms))
	}

	seen := map[string]bool{}
	for i, info := range got {
		// same order as the registry
		if want := knownAlgorithms[i].algorithm.Info(); info != want {
			t.Errorf("infos[%d] = %+v, want %+v", i, info, want)
		}

		if info.UniqueValue == "" || info.Name == "" {
			t.Errorf("infos[%d] has empty fields: %+v", i, info)
		}
		if seen[info.UniqueValue] {
			t.Errorf("duplicate value %q", info.UniqueValue)
		}
		seen[info.UniqueValue] = true
	}
}

func TestAlgorithmByUniqueValue(t *testing.T) {
	tests := []struct {
		value string
		want  Algorithm
	}{
		{"rsa2048", AlgorithmRSA2048},
		{"rsa3072", AlgorithmRSA3072},
		{"rsa4096", AlgorithmRSA4096},
		{"ecdsap256", AlgorithmECDSAp256},
		{"ecdsap384", AlgorithmECDSAp384},
		{"mldsa44", AlgorithmMLDSA44},

		// everything else is unknown; matching is exact
		{"", AlgorithmUnknown},
		{"unknown", AlgorithmUnknown},
		{"rsa1024", AlgorithmUnknown},
		{"RSA2048", AlgorithmUnknown},
		{" rsa2048", AlgorithmUnknown},
		{"rsa2048 ", AlgorithmUnknown},
		{"ecdsap521", AlgorithmUnknown},
		{"mldsa65", AlgorithmUnknown},
		{"ML-DSA-44", AlgorithmUnknown},
	}

	for _, tc := range tests {
		if got := AlgorithmByUniqueValue(tc.value); got != tc.want {
			t.Errorf("AlgorithmByUniqueValue(%q) = %q, want %q", tc.value, string(got), string(tc.want))
		}
	}

	// every registered algorithm round-trips through its own identifier
	for _, d := range knownAlgorithms {
		if got := AlgorithmByUniqueValue(string(d.algorithm)); got != d.algorithm {
			t.Errorf("%s does not round-trip: got %q", d.algorithm, string(got))
		}
	}
}

func TestAlgorithmDetails_keyTypes(t *testing.T) {
	t.Run("every registered entry is exactly one key type", func(t *testing.T) {
		for _, d := range knownAlgorithms {
			kinds := 0
			for _, is := range []bool{d.isRSA(), d.isECDSA(), d.isMLDSA()} {
				if is {
					kinds++
				}
			}

			if kinds != 1 || d.keyTypeCount() != 1 {
				t.Errorf("%s: %d key type predicates are true, keyTypeCount() = %d, want exactly 1",
					d.algorithm, kinds, d.keyTypeCount())
			}
		}
	})

	t.Run("predicates and count", func(t *testing.T) {
		tests := []struct {
			name              string
			d                 algorithmDetails
			rsa, ecdsa, mldsa bool
			wantCount         int
		}{
			{name: "no key type", d: algorithmDetails{}, wantCount: 0},
			{name: "RSA", d: algorithmDetails{rsaBits: 2048}, rsa: true, wantCount: 1},
			{name: "ECDSA", d: algorithmDetails{curve: elliptic.P256()}, ecdsa: true, wantCount: 1},
			{name: "ML-DSA", d: algorithmDetails{params: mldsa.MLDSA44()}, mldsa: true, wantCount: 1},
			{
				name: "RSA and ECDSA",
				d:    algorithmDetails{rsaBits: 2048, curve: elliptic.P256()},
				rsa:  true, ecdsa: true, wantCount: 2,
			},
			{
				name: "all three",
				d:    algorithmDetails{rsaBits: 2048, curve: elliptic.P256(), params: mldsa.MLDSA44()},
				rsa:  true, ecdsa: true, mldsa: true, wantCount: 3,
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				if got := tc.d.isRSA(); got != tc.rsa {
					t.Errorf("isRSA() = %v, want %v", got, tc.rsa)
				}
				if got := tc.d.isECDSA(); got != tc.ecdsa {
					t.Errorf("isECDSA() = %v, want %v", got, tc.ecdsa)
				}
				if got := tc.d.isMLDSA(); got != tc.mldsa {
					t.Errorf("isMLDSA() = %v, want %v", got, tc.mldsa)
				}
				if got := tc.d.keyTypeCount(); got != tc.wantCount {
					t.Errorf("keyTypeCount() = %d, want %d", got, tc.wantCount)
				}
			})
		}
	})
}
