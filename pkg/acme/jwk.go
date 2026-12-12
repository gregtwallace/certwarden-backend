package acme

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/mldsa"
	"crypto/rsa"
	"crypto/sha256"
	"errors"
	"fmt"
)

// jsonWebKey is the JWK in the ACME protectedHeader. Members MUST be in lexicographical
// order to ensure proper thumbprint generation.
type jsonWebKey struct {
	KeyType        string `json:"kty,omitempty"`
	PublicExponent string `json:"e,omitempty"`   // RSA
	Modulus        string `json:"n,omitempty"`   // RSA
	CurveName      string `json:"crv,omitempty"` // EC
	CurvePointX    string `json:"x,omitempty"`   // EC
	CurvePointY    string `json:"y,omitempty"`   // EC
	Algorithm      string `json:"alg,omitempty"` // ML-DSA
	Pub            string `json:"pub,omitempty"` // ML-DSA
}

// jwk return a jwk for the AccountKey
func (accountKey *AccountKey) jwk() (jwk *jsonWebKey, err error) {
	jwk = new(jsonWebKey)

	switch privateKey := accountKey.Key.(type) {
	case *rsa.PrivateKey:
		jwk.KeyType = "RSA"

		jwk.PublicExponent, err = encodeInt(privateKey.E)
		if err != nil {
			return nil, err
		}
		keyBitSize := privateKey.N.BitLen()
		jwk.Modulus = encodeBigInt(privateKey.N, keyBitSize)

		return jwk, nil

	case *ecdsa.PrivateKey:
		jwk.KeyType = "EC"
		jwk.CurveName = privateKey.Curve.Params().Name

		// Bytes(): 0x04 || X || Y
		pubBytes, err := privateKey.PublicKey.Bytes()
		if err != nil {
			return nil, err
		}

		// octet length (essentially divide by 8 and round up)
		coordLen := (privateKey.Curve.Params().BitSize + 7) >> 3
		if len(pubBytes) != 1+2*coordLen || pubBytes[0] != 0x04 {
			return nil, fmt.Errorf("unexpected pub key len: %d", len(pubBytes))
		}

		jwk.CurvePointX = encodeString(pubBytes[1 : 1+coordLen])
		jwk.CurvePointY = encodeString(pubBytes[1+coordLen:])

		return jwk, nil

	case *mldsa.PrivateKey:
		if privateKey.PublicKey().Parameters().String() != "ML-DSA-44" {
			return nil, errors.New("acme: jwk: unsupported ml-dsa parameters")
		} else {
			jwk.Algorithm = "ML-DSA-44"
		}

		jwk.KeyType = "AKP"
		jwk.Pub = encodeString(privateKey.PublicKey().Bytes())

		return jwk, nil

	default:
		// break to final error return
	}

	return nil, errors.New("acme: jwk: unsupported private key type")
}

// jwkThumbprint returns the SHA-256 thumbprint for the JWK. This is calculated
// as specified in RFC7638, section 3. RFC8555 8.1 requires this for responding
// to challenges.
// TODO: Update this as well (check that DNS and HTTP validation both work)
func (jwk *jsonWebKey) encodedSHA256PublicThumbprint() (thumbprint string, err error) {
	// rfc 7638 s3.1 - construct json object containing only the required PUBLIC members
	// of a JWK representing the key and with no whitespace or line breaks before
	// or after any syntactic elements and with the	required members ordered
	// lexicographically by the Unicode	[UNICODE] code points of the member names.
	var buf bytes.Buffer
	switch jwk.KeyType {
	case "RSA":
		buf.WriteString(`{"e":"`)
		buf.WriteString(jwk.PublicExponent)
		buf.WriteString(`","kty":"RSA","n":"`)
		buf.WriteString(jwk.Modulus)
		buf.WriteString(`"}`)
	case "EC":
		buf.WriteString(`{"crv":"`)
		buf.WriteString(jwk.CurveName)
		buf.WriteString(`","kty":"EC","x":"`)
		buf.WriteString(jwk.CurvePointX)
		buf.WriteString(`","y":"`)
		buf.WriteString(jwk.CurvePointY)
		buf.WriteString(`"}`)
	case "AKP":
		buf.WriteString(`{"alg":"`)
		buf.WriteString(jwk.Algorithm)
		buf.WriteString(`","kty":"AKP","pub":"`)
		buf.WriteString(jwk.Pub)
		buf.WriteString(`"}`)
	default:
		return "", errors.New("acme: jwk thumbprint: unsupported private key type")
	}

	// calculare the hash for the JSON object
	sum256 := sha256.Sum256(buf.Bytes())

	// encode as base64url
	thumbprint = encodeString(sum256[:])

	return thumbprint, nil
}
