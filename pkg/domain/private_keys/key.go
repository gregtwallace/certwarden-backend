package private_keys

import (
	"certwarden-backend/pkg/domain/private_keys/keycrypto"
	"crypto"
	"fmt"
	"time"
)

// Key is a single private key with all data
type Key struct {
	ID             int
	Name           string
	Description    string
	Algorithm      keycrypto.Algorithm
	Pem            string
	ApiKey         string
	ApiKeyNew      string
	ApiKeyDisabled bool
	ApiKeyViaUrl   bool
	LastAccess     *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// KeySummaryResponse is a JSON response containing only
// fields desired for the summary
type KeySummaryResponse struct {
	ID             int                     `json:"id"`
	Name           string                  `json:"name"`
	Description    string                  `json:"description"`
	Algorithm      keycrypto.AlgorithmInfo `json:"algorithm"`
	ApiKeyDisabled bool                    `json:"api_key_disabled"`
	ApiKeyViaUrl   bool                    `json:"api_key_via_url"`
	LastAccess     *int64                  `json:"last_access"`
}

func (key *Key) SummaryResponse() KeySummaryResponse {
	var la *int64
	if key.LastAccess != nil {
		la = new(key.LastAccess.Unix())
	}

	return KeySummaryResponse{
		ID:             key.ID,
		Name:           key.Name,
		Description:    key.Description,
		Algorithm:      key.Algorithm.Info(),
		ApiKeyDisabled: key.ApiKeyDisabled,
		ApiKeyViaUrl:   key.ApiKeyViaUrl,
		LastAccess:     la,
	}
}

// keyDetailedResponse is a JSON response containing all
// fields that can be returned as JSON
type keyDetailedResponse struct {
	KeySummaryResponse

	ApiKey    string `json:"api_key"`
	ApiKeyNew string `json:"api_key_new,omitempty"`
	CreatedAt int64  `json:"created_at"`
	UpdatedAt int64  `json:"updated_at"`
	// exclude PEM
}

func (key *Key) detailedResponse() keyDetailedResponse {
	return keyDetailedResponse{
		KeySummaryResponse: key.SummaryResponse(),

		ApiKey:    key.ApiKey,
		ApiKeyNew: key.ApiKeyNew,
		CreatedAt: key.CreatedAt.Unix(),
		UpdatedAt: key.UpdatedAt.Unix(),
	}
}

// Output Methods

func (key *Key) FilenameNoExt() string {
	return fmt.Sprintf("%s.key", key.Name)
}

func (key *Key) PemContent() string {
	return key.Pem
}

func (key *Key) Modtime() time.Time {
	return key.UpdatedAt
}

// end Output Methods

// CryptoSigner returns the crypto.Signer from the key's PEM data
func (key *Key) CryptoSigner() (crypto.Signer, error) {
	cryptKey, _, err := keycrypto.PEMDecode(key.Pem)

	return cryptKey, err
}
