package acme

import (
	"encoding/json"
	"time"
)

// Authorization is an ACME Authorization Object as defined in RFC 8555 section 7.1.4
type Authorization struct {
	Identifier Identifier  `json:"identifier"` // see orders
	Status     string      `json:"status"`
	Expires    time.Time   `json:"expires"`
	Challenges []Challenge `json:"challenges"`
	Wildcard   bool        `json:"wildcard,omitempty"`
}

// Account response decoder
func unmarshalAuthorization(jsonResp json.RawMessage) (auth Authorization, err error) {
	err = json.Unmarshal(jsonResp, &auth)
	if err != nil {
		return Authorization{}, err
	}

	return auth, nil
}

// GetAuth does a POST-as-GET to fetch an authorization object
func (service *Service) GetAuth(authUrl string, accountKey AccountKey) (auth Authorization, err error) {

	// POST-as-GET
	jsonResp, _, err := service.PostAsGet(authUrl, accountKey)
	if err != nil {
		return Authorization{}, err
	}

	// unmarshal response
	auth, err = unmarshalAuthorization(jsonResp)
	if err != nil {
		return Authorization{}, err
	}

	return auth, nil
}
