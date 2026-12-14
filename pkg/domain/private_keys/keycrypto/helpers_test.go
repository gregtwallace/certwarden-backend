package keycrypto

// Shared test support. Every other *_test.go file mirrors one source file;
// this one only holds fixtures and helpers used by several of them.

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"strings"
	"sync"
	"testing"
)

// ---------------------------------------------------------------------------
// fixture keys
//
// Fixtures are generated with the standard library (never with the code under
// test) and cached, because RSA key generation is slow.
// ---------------------------------------------------------------------------

var (
	fixtureMu    sync.Mutex
	fixtureCache = map[string]crypto.Signer{}
)

func cachedKey(t *testing.T, name string, gen func() (crypto.Signer, error)) crypto.Signer {
	t.Helper()

	fixtureMu.Lock()
	defer fixtureMu.Unlock()

	if key, ok := fixtureCache[name]; ok {
		return key
	}

	key, err := gen()
	if err != nil {
		t.Fatalf("generating fixture key %q: %v", name, err)
	}
	fixtureCache[name] = key

	return key
}

// rsaFixture returns the n-th cached RSA key of the given size.
func rsaFixture(t *testing.T, bits, n int) *rsa.PrivateKey {
	t.Helper()

	key := cachedKey(t, fmt.Sprintf("rsa%d/%d", bits, n), func() (crypto.Signer, error) {
		k, err := rsa.GenerateKey(rand.Reader, bits)
		if err != nil {
			return nil, err
		}
		return k, nil
	})

	k, ok := key.(*rsa.PrivateKey)
	if !ok {
		panic("key is not *rsa.PrivateKey")
	}

	return k
}

// ecFixture returns the n-th cached ECDSA key on the given curve.
func ecFixture(t *testing.T, curve elliptic.Curve, n int) *ecdsa.PrivateKey {
	t.Helper()

	key := cachedKey(t, fmt.Sprintf("ec-%s/%d", curve.Params().Name, n), func() (crypto.Signer, error) {
		k, err := ecdsa.GenerateKey(curve, rand.Reader)
		if err != nil {
			return nil, err
		}
		return k, nil
	})

	k, ok := key.(*ecdsa.PrivateKey)
	if !ok {
		panic("key is not *ecdsa.PrivateKey")
	}

	return k
}

// ed25519Fixture returns a cached Ed25519 key (a valid key of an unsupported type).
func ed25519Fixture(t *testing.T) ed25519.PrivateKey {
	t.Helper()

	key := cachedKey(t, "ed25519", func() (crypto.Signer, error) {
		_, k, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return nil, err
		}
		return k, nil
	})

	k, ok := key.(ed25519.PrivateKey)
	if !ok {
		panic("key is not ed25519.PrivateKey")
	}

	return k
}

// mldsaFixture returns the n-th cached ML-DSA key for the given parameter set.
func mldsaFixture(t *testing.T, params mldsa.Parameters, n int) *mldsa.PrivateKey {
	t.Helper()

	key := cachedKey(t, fmt.Sprintf("mldsa-%s/%d", params, n), func() (crypto.Signer, error) {
		k, err := mldsa.GenerateKey(params)
		if err != nil {
			return nil, err
		}
		return k, nil
	})

	k, ok := key.(*mldsa.PrivateKey)
	if !ok {
		panic("key is not *mldsa.PrivateKey")
	}

	return k
}

// exponent3Key returns a cached, otherwise valid, 2048-bit RSA key whose public
// exponent is 3 instead of the standard 65537.
func exponent3Key(t *testing.T) *rsa.PrivateKey {
	t.Helper()

	key := cachedKey(t, "rsa2048/e3", func() (crypto.Signer, error) {
		return rsaKeyWithExponent(3)
	})

	k, ok := key.(*rsa.PrivateKey)
	if !ok {
		panic("key is not *rsa.PrivateKey")
	}

	return k
}

func rsaKeyWithExponent(e int) (*rsa.PrivateKey, error) {
	one := big.NewInt(1)
	bigE := big.NewInt(int64(e))

	// find a 1024-bit prime p where gcd(e, p-1) == 1
	newPrime := func() (*big.Int, error) {
		for {
			p, err := rand.Prime(rand.Reader, 1024)
			if err != nil {
				return nil, err
			}

			gcd := new(big.Int).GCD(nil, nil, bigE, new(big.Int).Sub(p, one))
			if gcd.Cmp(one) == 0 {
				return p, nil
			}
		}
	}

	p, err := newPrime()
	if err != nil {
		return nil, err
	}
	q, err := newPrime()
	if err != nil {
		return nil, err
	}

	phi := new(big.Int).Mul(new(big.Int).Sub(p, one), new(big.Int).Sub(q, one))

	key := &rsa.PrivateKey{
		N:      new(big.Int).Mul(p, q),
		E:      e,
		D:      new(big.Int).ModInverse(bigE, phi),
		Primes: []*big.Int{p, q},
	}
	key.Precompute()

	if err := key.Validate(); err != nil {
		return nil, fmt.Errorf("fixture key with e=%d is not valid: %w", e, err)
	}

	return key, nil
}

// fixtureFor returns the n-th cached key for a registry entry.
// nolint:gocritic // its just a test, and it isnt THAT heavy
func fixtureFor(t *testing.T, d algorithmDetails, n int) crypto.Signer {
	t.Helper()

	switch {
	case d.rsaBits > 0:
		return rsaFixture(t, d.rsaBits, n)
	case d.curve != nil:
		return ecFixture(t, d.curve, n)
	case d.params.String() != "":
		return mldsaFixture(t, d.params, n)
	}

	panic("invalid key type for fixture")
}

// keyTypeCount returns how many of rsaBits, curve, and params an entry sets.
// nolint:gocritic // its just a test, and it isnt THAT heavy
func keyTypeCount(d algorithmDetails) int {
	count := 0
	if d.rsaBits > 0 {
		count++
	}
	if d.curve != nil {
		count++
	}
	if d.params.String() != "" {
		count++
	}
	return count
}

// hasLegacyEncoding reports whether keys of this algorithm have a pre-PKCS#8
// PEM encoding (PKCS#1 for RSA, SEC 1 for ECDSA). ML-DSA only exists as PKCS#8.
// nolint:gocritic // its just a test, and it isnt THAT heavy
func hasLegacyEncoding(d algorithmDetails) bool {
	return d.params.String() == ""
}

// oidMLDSA44 is id-ml-dsa-44 (FIPS 204 / RFC 9881).
var oidMLDSA44 = asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 3, 17}

// rawPKCS8 hand-builds a PKCS#8 PrivateKeyInfo, so tests can produce encodings
// that crypto/x509 would never marshal itself.
func rawPKCS8(t *testing.T, oid asn1.ObjectIdentifier, privateKey []byte) []byte {
	t.Helper()

	der, err := asn1.Marshal(struct {
		Version    int
		Algo       pkix.AlgorithmIdentifier
		PrivateKey []byte
	}{
		Algo:       pkix.AlgorithmIdentifier{Algorithm: oid},
		PrivateKey: privateKey,
	})
	if err != nil {
		t.Fatalf("marshal raw PKCS#8: %v", err)
	}

	return der
}

// forEachAlgorithm runs fn as a subtest for every registered algorithm. RSA
// sizes above 2048 are skipped under -short because generating them is slow.
func forEachAlgorithm(t *testing.T, fn func(t *testing.T, d algorithmDetails)) {
	t.Helper()

	for _, d := range knownAlgorithms {
		t.Run(string(d.algorithm), func(t *testing.T) {
			if testing.Short() && d.rsaBits > 2048 {
				t.Skip("skipping slow RSA key generation in -short mode")
			}

			fn(t, d)
		})
	}
}

// keysEqual reports whether two private keys are the same key.
func keysEqual(a, b crypto.PrivateKey) bool {
	type equaler interface {
		Equal(x crypto.PrivateKey) bool
	}

	ea, ok := a.(equaler)
	return ok && ea.Equal(b)
}

// fakeSigner is a crypto.Signer that x509 cannot marshal.
type fakeSigner struct{}

func (fakeSigner) Public() crypto.PublicKey { return nil }

func (fakeSigner) Sign(io.Reader, []byte, crypto.SignerOpts) ([]byte, error) {
	return nil, errors.New("fakeSigner cannot sign")
}

// ---------------------------------------------------------------------------
// PEM helpers
// ---------------------------------------------------------------------------

func encodePEM(typ string, der []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: typ, Bytes: der}))
}

func pkcs8DER(t *testing.T, key crypto.PrivateKey) []byte {
	t.Helper()

	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("marshal PKCS#8: %v", err)
	}

	return der
}

// pkcs8PEM encodes key as a "PRIVATE KEY" PEM block (PKCS#8).
func pkcs8PEM(t *testing.T, key crypto.PrivateKey) string {
	t.Helper()
	return encodePEM("PRIVATE KEY", pkcs8DER(t, key))
}

// legacyPEM encodes key in its pre-PKCS#8 form: PKCS#1 ("RSA PRIVATE KEY") for
// RSA keys and SEC 1 ("EC PRIVATE KEY") for ECDSA keys.
func legacyPEM(t *testing.T, key crypto.PrivateKey) string {
	t.Helper()

	switch k := key.(type) {
	case *rsa.PrivateKey:
		return encodePEM("RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(k))

	case *ecdsa.PrivateKey:
		der, err := x509.MarshalECPrivateKey(k)
		if err != nil {
			t.Fatalf("marshal SEC 1: %v", err)
		}
		return encodePEM("EC PRIVATE KEY", der)

	case *mldsa.PrivateKey:
		// there is no legacy case here
		return ""
	}

	t.Fatalf("no legacy encoding for %T", key)
	return ""
}

// pemBody returns the concatenated base64 lines of a PEM string.
func pemBody(s string) string {
	var b strings.Builder

	for line := range strings.SplitSeq(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "-----") {
			continue
		}
		b.WriteString(line)
	}

	return b.String()
}

// pemVariants returns equivalent re-formattings of a canonical, single-block PEM
// string: different line endings, wrapping, and surrounding whitespace.
func pemVariants(t *testing.T, canonical string) map[string]string {
	t.Helper()

	lines := strings.Split(strings.TrimSpace(canonical), "\n")
	if len(lines) < 3 {
		t.Fatalf("pemVariants: input is not a PEM block: %q", canonical)
	}

	header, footer := lines[0], lines[len(lines)-1]
	body := strings.Join(lines[1:len(lines)-1], "")

	wrap := func(width int) string {
		var sb strings.Builder
		sb.WriteString(header)
		sb.WriteString("\n")
		for i := 0; i < len(body); i += width {
			end := min(i+width, len(body))
			sb.WriteString(body[i:end])
			sb.WriteString("\n")
		}
		sb.WriteString(footer)
		sb.WriteString("\n")
		return sb.String()
	}

	return map[string]string{
		"canonical":              canonical,
		"CRLF line endings":      strings.ReplaceAll(canonical, "\n", "\r\n"),
		"surrounding whitespace": "\n \t\n" + canonical + "\n\n \t",
		"no trailing newline":    strings.TrimRight(canonical, "\n"),
		"wrapped at 76":          wrap(76),
		"wrapped at 32":          wrap(32),
		"single line body":       wrap(len(body)),
	}
}

// requireCanonicalFormat fails the test if s is not in the package's canonical
// PEM format: PKCS#8, LF line endings, 64-character lines, exactly one
// trailing newline.
func requireCanonicalFormat(t *testing.T, s string) {
	t.Helper()

	const (
		header = "-----BEGIN PRIVATE KEY-----"
		footer = "-----END PRIVATE KEY-----"
	)

	if strings.Contains(s, "\r") {
		t.Errorf("output contains CR characters")
	}
	if !strings.HasSuffix(s, "\n") || strings.HasSuffix(s, "\n\n") {
		t.Errorf("output must end with exactly one newline")
	}

	lines := strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	if len(lines) < 3 {
		t.Fatalf("output has %d lines, want at least 3", len(lines))
	}

	if lines[0] != header {
		t.Errorf("first line = %q, want %q", lines[0], header)
	}
	if lines[len(lines)-1] != footer {
		t.Errorf("last line = %q, want %q", lines[len(lines)-1], footer)
	}

	body := lines[1 : len(lines)-1]
	for i, line := range body {
		switch {
		case len(line) > 64:
			t.Errorf("body line %d is %d chars, want at most 64", i, len(line))
		case i < len(body)-1 && len(line) != 64:
			t.Errorf("body line %d is %d chars; only the last line may be short", i, len(line))
		}
	}
}

// invalidInput is a PEM-ish input that must be rejected, with the sentinel
// error it must be rejected with.
type invalidInput struct {
	name    string
	input   string
	wantErr error
}

// invalidKeyInputs returns inputs that both PEMDecode and
// ValidateAndStandardizeKeyPEM must reject.
func invalidKeyInputs(t *testing.T) []invalidInput {
	t.Helper()

	ec := ecFixture(t, elliptic.P256(), 0)
	ec2 := ecFixture(t, elliptic.P256(), 1)
	rsa2048 := rsaFixture(t, 2048, 0)
	rsa1024 := rsaFixture(t, 1024, 0)
	p521 := ecFixture(t, elliptic.P521(), 0)
	p224 := ecFixture(t, elliptic.P224(), 0)
	ed := ed25519Fixture(t)
	e3 := exponent3Key(t)
	mldsa65 := mldsaFixture(t, mldsa.MLDSA65(), 0)
	mldsa87 := mldsaFixture(t, mldsa.MLDSA87(), 0)

	mldsaDER := pkcs8DER(t, mldsaFixture(t, mldsa.MLDSA44(), 0))
	seed := make([]byte, mldsa.PrivateKeySize)

	good := pkcs8PEM(t, ec)
	goodDER := pkcs8DER(t, ec)

	pubDER, err := x509.MarshalPKIXPublicKey(ec.Public())
	if err != nil {
		t.Fatalf("marshal public key: %v", err)
	}

	legacyEncrypted := string(pem.EncodeToMemory(&pem.Block{
		Type: "RSA PRIVATE KEY",
		Headers: map[string]string{
			"Proc-Type": "4,ENCRYPTED",
			"DEK-Info":  "AES-128-CBC,00112233445566778899AABBCCDDEEFF",
		},
		Bytes: []byte("ciphertext"),
	}))

	otherHeaders := string(pem.EncodeToMemory(&pem.Block{
		Type:    "PRIVATE KEY",
		Headers: map[string]string{"Comment": "hello"},
		Bytes:   goodDER,
	}))

	return []invalidInput{
		// malformed PEM
		{"empty", "", ErrInvalidPEM},
		{"whitespace only", " \n\t ", ErrInvalidPEM},
		{"not PEM", "this is not a key", ErrInvalidPEM},
		{"text before block", "# my key\n" + good, ErrInvalidPEM},
		{"text after block", good + "extra", ErrInvalidPEM},
		{"two blocks", good + pkcs8PEM(t, ec2), ErrInvalidPEM},
		{"public key block", encodePEM("PUBLIC KEY", pubDER), ErrInvalidPEM},
		{"certificate block", encodePEM("CERTIFICATE", []byte{1, 2, 3}), ErrInvalidPEM},
		{"unexpected headers", otherHeaders, ErrInvalidPEM},

		// encrypted
		{"encrypted PKCS#8 block", encodePEM("ENCRYPTED PRIVATE KEY", []byte{1, 2, 3}), ErrEncryptedKey},
		{"legacy encrypted headers", legacyEncrypted, ErrEncryptedKey},

		// well-formed PEM, bad key bytes
		{"garbage PKCS#8", encodePEM("PRIVATE KEY", []byte("garbage")), ErrInvalidKey},
		{"garbage PKCS#1", encodePEM("RSA PRIVATE KEY", []byte("garbage")), ErrInvalidKey},
		{"garbage SEC 1", encodePEM("EC PRIVATE KEY", []byte("garbage")), ErrInvalidKey},
		{"truncated PKCS#8", encodePEM("PRIVATE KEY", goodDER[:len(goodDER)/2]), ErrInvalidKey},
		{"PKCS#1 label on PKCS#8 bytes", encodePEM("RSA PRIVATE KEY", pkcs8DER(t, rsa2048)), ErrInvalidKey},
		{"SEC 1 label on PKCS#8 bytes", encodePEM("EC PRIVATE KEY", goodDER), ErrInvalidKey},

		// valid keys of unsupported types, sizes, or parameters
		{"RSA 1024 PKCS#8", pkcs8PEM(t, rsa1024), ErrUnsupportedAlgorithm},
		{"RSA 1024 PKCS#1", legacyPEM(t, rsa1024), ErrUnsupportedAlgorithm},
		{"RSA exponent 3 PKCS#8", pkcs8PEM(t, e3), ErrUnsupportedAlgorithm},
		{"RSA exponent 3 PKCS#1", legacyPEM(t, e3), ErrUnsupportedAlgorithm},
		{"ECDSA P-521 PKCS#8", pkcs8PEM(t, p521), ErrUnsupportedAlgorithm},
		{"ECDSA P-521 SEC 1", legacyPEM(t, p521), ErrUnsupportedAlgorithm},
		{"ECDSA P-224 PKCS#8", pkcs8PEM(t, p224), ErrUnsupportedAlgorithm},
		{"Ed25519 PKCS#8", pkcs8PEM(t, ed), ErrUnsupportedAlgorithm},
		{"ML-DSA-65 PKCS#8", pkcs8PEM(t, mldsa65), ErrUnsupportedAlgorithm},
		{"ML-DSA-87 PKCS#8", pkcs8PEM(t, mldsa87), ErrUnsupportedAlgorithm},

		// ML-DSA-44 with bad or unsupported private key encodings
		{"truncated ML-DSA PKCS#8", encodePEM("PRIVATE KEY", mldsaDER[:len(mldsaDER)-5]), ErrInvalidKey},
		{"PKCS#1 label on ML-DSA bytes", encodePEM("RSA PRIVATE KEY", mldsaDER), ErrInvalidKey},
		{"SEC 1 label on ML-DSA bytes", encodePEM("EC PRIVATE KEY", mldsaDER), ErrInvalidKey},
		{
			"ML-DSA semi-expanded key (no seed)",
			encodePEM("PRIVATE KEY", rawPKCS8(t, oidMLDSA44, append([]byte{0x04, 0x20}, seed...))),
			ErrInvalidKey,
		},
		{
			"ML-DSA seed and expanded key",
			encodePEM("PRIVATE KEY", rawPKCS8(t, oidMLDSA44, append([]byte{0x30, 0x20}, seed...))),
			ErrInvalidKey,
		},
		{
			"ML-DSA unknown private key tag",
			encodePEM("PRIVATE KEY", rawPKCS8(t, oidMLDSA44, append([]byte{0x01, 0x20}, seed...))),
			ErrInvalidKey,
		},
		{
			"ML-DSA seed of the wrong length",
			encodePEM("PRIVATE KEY", rawPKCS8(t, oidMLDSA44, append([]byte{0x80, 0x1f}, seed[:31]...))),
			ErrInvalidKey,
		},
	}
}

// ---------------------------------------------------------------------------
// assertions
// ---------------------------------------------------------------------------

func requireErrorIs(t *testing.T, err, target error) {
	t.Helper()

	if !errors.Is(err, target) {
		t.Fatalf("error = %v, want errors.Is(%v)", err, target)
	}
}

// requireNoKeyMaterial fails if err's text echoes the start of input's base64 body.
func requireNoKeyMaterial(t *testing.T, err error, input string) {
	t.Helper()

	body := pemBody(input)
	if len(body) >= 32 && strings.Contains(err.Error(), body[:32]) {
		t.Errorf("error message leaks key material: %v", err)
	}
}

// requirePanic fails unless fn panics with a message containing want.
func requirePanic(t *testing.T, want string, fn func()) {
	t.Helper()

	defer func() {
		t.Helper()

		r := recover()
		if r == nil {
			t.Fatalf("expected panic containing %q, but did not panic", want)
		}
		if msg := fmt.Sprint(r); !strings.Contains(msg, want) {
			t.Fatalf("panic = %q, want it to contain %q", msg, want)
		}
	}()

	fn()
}
