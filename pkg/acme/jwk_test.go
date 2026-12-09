package acme_test

import (
	"certwarden-backend/pkg/acme"
	"crypto/ecdsa"
	"crypto/elliptic"
	"fmt"
	"math/big"
	"testing"
)

// comparator helper func to report if JWK structs match
func compareJWK(t *testing.T, actual *acme.JSONWebKey, expected *acme.JSONWebKey) {
	t.Helper()

	if actual.KeyType != expected.KeyType {
		t.Errorf("incorrect key type, expected '%s' but got '%s'", expected.KeyType, actual.KeyType)
	}

	// RSA
	if actual.PublicExponent != expected.PublicExponent {
		t.Errorf("incorrect public exponent, expected '%s' but got '%s'", expected.PublicExponent, actual.PublicExponent)
	}
	if actual.Modulus != expected.Modulus {
		t.Errorf("incorrect modulus, expected '%s' but got '%s'", expected.Modulus, actual.Modulus)
	}

	// ECDSA
	if actual.CurveName != expected.CurveName {
		t.Errorf("incorrect curve name, expected '%s' but got '%s'", expected.CurveName, actual.CurveName)
	}
	if actual.CurvePointX != expected.CurvePointX {
		t.Errorf("incorrect curve point X, expected '%s' but got '%s'", expected.CurvePointX, actual.CurvePointX)
	}
	if actual.CurvePointY != expected.CurvePointY {
		t.Errorf("incorrect curve point Y, expected '%s' but got '%s'", expected.CurvePointY, actual.CurvePointY)
	}
}

func TestJWKforECDSA(t *testing.T) {
	testCases := []struct {
		// private components not needed, so dont bother
		curve elliptic.Curve
		xVal  string
		yVal  string

		expectedJWK acme.JSONWebKey
	}{
		// P-256
		{
			curve: elliptic.P256(),
			xVal:  "5",
			yVal:  "84324075564118526167843364924090959423913731519542450286139900919689799730227",

			expectedJWK: acme.JSONWebKey{
				KeyType:     "EC",
				CurveName:   "P-256",
				CurvePointX: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAU",
				CurvePointY: "um28RVWn5_oBbsQxZn6FIe41r8SbJlw6zL6j9823BDM",
			},
		},
		{
			curve: elliptic.P256(),
			xVal:  "15258612091916661006443756506440271862433674238082565882668280970632166518004",
			yVal:  "51457816872916049748669831012621352834321191898883331050815223975300034286646",

			expectedJWK: acme.JSONWebKey{
				KeyType:     "EC",
				CurveName:   "P-256",
				CurvePointX: "IbwRgjkQdbEjDr5d7zcqO7CXtt77wovFcryK8RPKLPQ",
				CurvePointY: "ccQXnHWtDb0-RLysVlMKywrL_8nhcKkw1tH0foqdVDY",
			},
		},
		{
			curve: elliptic.P256(),
			xVal:  "96475490746355919733295328516305833700616401058251664819446227459363477457895",
			yVal:  "35602337108860275144863674766602784984299340299991406289592825802783001967385",

			expectedJWK: acme.JSONWebKey{
				KeyType:     "EC",
				CurveName:   "P-256",
				CurvePointX: "1UsxVKtx-PAXVizeQI5QbRH0CICJ-DqwkV7kaGsBC-c",
				CurvePointY: "TrY1bdSPkCoDdOO_V2NbPXewnSXXbVqood19SRc8exk",
			},
		},

		// P-384
		{
			curve: elliptic.P384(),
			xVal:  "3",
			yVal:  "15756964269278772761642123637738538983889365853827323282968555926208256374347828962914775757683526799804416294344922",

			expectedJWK: acme.JSONWebKey{
				KeyType:     "EC",
				CurveName:   "P-384",
				CurvePointX: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAD",
				CurvePointY: "ZmAEGxx5hGIOjX_XzNtQzDuoFtoU1BpNiv-rqEiIZ_DKWiT41C3X5EtTCifcW1ja",
			},
		},
		{
			curve: elliptic.P384(),
			xVal:  "19461483001957313308849410758060579577788473283624613891889290030722335942139308023361024939670283870333388690043277",
			yVal:  "18610089706012969413178765337274037627031457438382598238794610267179901486134332264198843718206675223301298496269781",

			expectedJWK: acme.JSONWebKey{
				KeyType:     "EC",
				CurveName:   "P-384",
				CurvePointX: "fnGdThAgC4VVavpN3oG7XLowfLsGai9Iz_GyTIl6c5NMLJ4dkIOa2ebC3V9SVDGN",
				CurvePointY: "eOmFdW5chdwsNHH1dpZxtsBgikNDslz0dSlSlAP9VpyX_6kbAYpgP5PgXIuWLO3V",
			},
		},
		{
			curve: elliptic.P384(),
			xVal:  "25385833842428332880328171355380625258021058274645793372497842354449612391733987265824975591063295521557955963453263",
			yVal:  "27417386972291790093782938976545194907012224095809449392791581790492265454738586251630421681781466092049107212942980",

			expectedJWK: acme.JSONWebKey{
				KeyType:     "EC",
				CurveName:   "P-384",
				CurvePointX: "pO9iGcIZUcJ3QPq0SDwKE-1cJR8BdcbF4oFCdCohWB960Z57gej2ZN5zcgCLlv9P",
				CurvePointY: "siJlQ7yzp8rCj0FBIvotGxzekXY4Liwk8LpkyJxgpy6A5nJD9GOBEXWN9w4Ueb6E",
			},
		},

		// P-521
		{
			curve: elliptic.P521(),
			xVal:  "0",
			yVal:  "4048383429867983019751561044577887008670900511270988491586045067096074500699366233977142476807339590725590122822528718811068784769681055635884271629972320376",

			expectedJWK: acme.JSONWebKey{
				KeyType:     "EC",
				CurveName:   "P-521",
				CurvePointX: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
				CurvePointY: "AS3xNgFZSog-8tk15Eu5C_TWYZt05Sr3VS-XdpARwHGetDnPqyqI1A_lmivtH0NVcWmi0KLM0oDGB7krv1H_4LB4",
			},
		},
		{
			curve: elliptic.P521(),
			xVal:  "2716625937044067040058092095051659479972862102462138070842391926220876706078724756207315882036022472359105157565521545189998552928886540902790977315143176436",
			yVal:  "6058057038301847327099415195744023393290972648586246285455825900677322370751222537108709743281115899814047941821704517777156337574260263161394193340044457174",

			expectedJWK: acme.JSONWebKey{
				KeyType:     "EC",
				CurveName:   "P-521",
				CurvePointX: "AMqdfvpOs06U_KwV5ln2r8-z6Xn25egUWBvqEhbYJ20-mUz1WnaiUAEaIxRyna5jH2uZDYDs8MDSWJPPJqkAWFD0",
				CurvePointY: "AcPUnftGQteNcxtCcZdi4UKyMUWLCzKWphE63hVWiShj9pJSQbg_zsZ8x6QiNhTj7RB9wrrCbVsyCm21z3MGcLTW",
			},
		},
		{
			curve: elliptic.P521(),
			xVal:  "5620902853199012794354265331523437359918285094918281462556403213576846043129243212873407040429802068535504711995324720464119164668000219285409799200599759703",
			yVal:  "2829584746793614947884519231185140545059641402151414329252766853020478899564777267186622241033624267751091988988409437981003801921439090571505956010669478836",

			expectedJWK: acme.JSONWebKey{
				KeyType:     "EC",
				CurveName:   "P-521",
				CurvePointX: "AaM54NXI_g_4HGlis4DDw6_l8SNhlB4HEqiUhB8DhvVzvy6hEPWF71fMN_3geO0xjsN-1NAEt3HBj2yuVB7SMNtX",
				CurvePointY: "ANMKQiN288ZAjtRJ5PeZFbNxyRkWiEPV4I5lRCCTy-r4iG6z2IlIrHsMHbVrjsMSvlT_N1LKokLmSfCbVRQ_OZO0",
			},
		},
	}

	for i, tc := range testCases {
		t.Run(fmt.Sprintf("#%d", i), func(t *testing.T) {
			// create artificial values for testing
			xBI, ok := new(big.Int).SetString(tc.xVal, 10)
			if !ok {
				t.Fatalf("failed to parse xVal")
			}

			yBI, ok := new(big.Int).SetString(tc.yVal, 10)
			if !ok {
				t.Fatalf("failed to parse yVal")
			}

			ak := acme.AccountKey{
				Key: &ecdsa.PrivateKey{
					// Public parts only
					Curve: tc.curve,
					X:     xBI,
					Y:     yBI,
				},
			}
			jwk, err := ak.JWK()
			if err != nil {
				t.Errorf("failed to make jwk: %v", err)
				return
			}

			compareJWK(t, (*acme.JSONWebKey)(jwk), &tc.expectedJWK)
		})
	}
}
