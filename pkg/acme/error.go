package acme

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Error is a Problem Detail as defined in RFC 7807, and SHOULD be used by ACME to return error
// responses. (See RFC 8555 section 6.7)
type Error struct {
	Type   string `json:"type"`
	Status int    `json:"status"`
	Detail string `json:"detail"`
}

// Error implements the error interface for Problem Detail
func (e *Error) Error() string {
	return fmt.Sprintf("type: %s; status: %d; detail: %s", e.Type, e.Status, e.Detail)
}

// unmarshalErrorResponse attempts to unmarshal into the error response object. If
// it returns nil, the bodyBytes are not an ACME error.
func unmarshalErrorResponse(bodyBytes []byte) *Error {
	acmeErr := new(Error)
	err := json.Unmarshal(bodyBytes, acmeErr)
	// if error decoding was not succesful, not an error
	if err != nil {
		return nil
	}

	// validate the unmarshalled thing is an error, and not just something else that
	// unmarshalled without golang error
	if !strings.HasPrefix(acmeErr.Type, "urn:ietf:params:acme:error") {
		return nil
	}

	// if we did get an error response from ACME
	return acmeErr
}
