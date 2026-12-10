package acme

// Identifier is the ACME Identifier object as defined under the Authorization
// object in RFC 8555 section 7.1.4 (See also section 9.7.7)
type Identifier struct {
	Type  IdentifierType `json:"type"`
	Value string         `json:"value"`
}

// IdentifierType is the string `type` for an ACME Identifier as defined under
// RFC 8555 section 9.7.7
type IdentifierType string

const (
	UnknownIdentifierType IdentifierType = ""

	IdentifierTypeDns = "dns"
)

// IdentifierSlice is a slice of Identifier
type IdentifierSlice []Identifier

// DnsIdentifiers returns a slice of the value strings for a slice of Identifiers
func (ids *IdentifierSlice) DnsIdentifiers() []string {
	var s []string

	for _, id := range *ids {
		if id.Type == IdentifierTypeDns {
			s = append(s, id.Value)
		}
	}

	return s
}
