package orders

import (
	"certwarden-backend/pkg/acme"
	"certwarden-backend/pkg/domain/certificates"
	"certwarden-backend/pkg/validation"
	"crypto/x509"
	"encoding/asn1"
	"errors"
	"fmt"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config holds optional configuration for the orders service.
type Config struct {
	Policy PolicyConfig `yaml:"policy"`
}

// UnmarshalYAML strictly validates keys under `orders` so typos cannot silently
// disable policy enforcement.
func (c *Config) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind == yaml.ScalarNode && value.Tag == "!!null" {
		return nil
	}
	if value.Kind != yaml.MappingNode {
		return fmt.Errorf("%w: orders config must be a YAML mapping", ErrOrderPolicyInvalid)
	}

	for i := 0; i < len(value.Content); i += 2 {
		keyNode := value.Content[i]
		valNode := value.Content[i+1]
		switch keyNode.Value {
		case "policy":
			if err := valNode.Decode(&c.Policy); err != nil {
				return err
			}
		default:
			return fmt.Errorf("%w: unknown field %q in orders config", ErrOrderPolicyInvalid, keyNode.Value)
		}
	}

	return nil
}

// PolicyConfig restricts which DNS identifiers may be requested in ACME orders.
// It is loaded from config.yaml only and cannot be modified via the UI or API.
// When both fields are empty, no order identifier policy is enforced.
type PolicyConfig struct {
	// AllowedIdentifierSets enforces that an order's exact set of DNS identifiers
	// (Subject + SubjectAltNames, case-insensitive, order-independent) matches at
	// least one configured set.
	AllowedIdentifierSets [][]string `yaml:"allowed_identifier_sets"`

	// AllowedIdentifiers enforces that every DNS identifier in an order appears in
	// this list (literal match, case-insensitive; "*.example.com" matches only
	// "*.example.com").
	AllowedIdentifiers []string `yaml:"allowed_identifiers"`
}

// UnmarshalYAML strictly validates keys under `orders.policy` so typos (e.g.
// `allowed_identifier_set` instead of `allowed_identifier_sets`) fail fast at
// startup instead of silently disabling enforcement.
func (pc *PolicyConfig) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind == yaml.ScalarNode && value.Tag == "!!null" {
		return nil
	}
	if value.Kind != yaml.MappingNode {
		return fmt.Errorf("%w: orders.policy must be a YAML mapping", ErrOrderPolicyInvalid)
	}

	for i := 0; i < len(value.Content); i += 2 {
		keyNode := value.Content[i]
		valNode := value.Content[i+1]
		switch keyNode.Value {
		case "allowed_identifier_sets":
			if err := valNode.Decode(&pc.AllowedIdentifierSets); err != nil {
				return fmt.Errorf("%w: invalid allowed_identifier_sets (%w)", ErrOrderPolicyInvalid, err)
			}
		case "allowed_identifiers":
			if err := valNode.Decode(&pc.AllowedIdentifiers); err != nil {
				return fmt.Errorf("%w: invalid allowed_identifiers (%w)", ErrOrderPolicyInvalid, err)
			}
		default:
			return fmt.Errorf("%w: unknown field %q in orders.policy", ErrOrderPolicyInvalid, keyNode.Value)
		}
	}

	return nil
}

var (
	// ErrOrderPolicyInvalid indicates an invalid orders.policy configuration.
	ErrOrderPolicyInvalid = errors.New("orders: invalid order policy configuration")

	// ErrOrderPolicyDenied indicates an ACME order was blocked by orders.policy.
	ErrOrderPolicyDenied = errors.New("orders: order identifiers denied by policy")
)

type orderPolicy struct {
	allowedSets        map[string]struct{}
	allowedIdentifiers map[string]struct{}
}

func newOrderPolicy(cfg *PolicyConfig) (*orderPolicy, error) {
	if cfg == nil || (len(cfg.AllowedIdentifierSets) == 0 && len(cfg.AllowedIdentifiers) == 0) {
		return nil, nil
	}

	policy := &orderPolicy{}

	if len(cfg.AllowedIdentifierSets) > 0 {
		policy.allowedSets = make(map[string]struct{}, len(cfg.AllowedIdentifierSets))
		for setIdx, rawSet := range cfg.AllowedIdentifierSets {
			if len(rawSet) == 0 {
				return nil, fmt.Errorf("%w: allowed_identifier_sets[%d] must not be empty", ErrOrderPolicyInvalid, setIdx)
			}

			seen := make(map[string]struct{}, len(rawSet))
			normalized := make([]string, 0, len(rawSet))
			for itemIdx, rawID := range rawSet {
				if !validation.DomainValid(rawID, true) {
					return nil, fmt.Errorf("%w: allowed_identifier_sets[%d][%d] (%q) is not a valid DNS identifier", ErrOrderPolicyInvalid, setIdx, itemIdx, rawID)
				}
				lowerID := strings.ToLower(rawID)
				if _, exists := seen[lowerID]; exists {
					return nil, fmt.Errorf("%w: allowed_identifier_sets[%d] contains duplicate identifier %q", ErrOrderPolicyInvalid, setIdx, lowerID)
				}
				seen[lowerID] = struct{}{}
				normalized = append(normalized, lowerID)
			}

			slices.Sort(normalized)
			policy.allowedSets[canonicalIdentifierSetKey(normalized)] = struct{}{}
		}
	}

	if len(cfg.AllowedIdentifiers) > 0 {
		policy.allowedIdentifiers = make(map[string]struct{}, len(cfg.AllowedIdentifiers))
		for idx, rawID := range cfg.AllowedIdentifiers {
			if !validation.DomainValid(rawID, true) {
				return nil, fmt.Errorf("%w: allowed_identifiers[%d] (%q) is not a valid DNS identifier", ErrOrderPolicyInvalid, idx, rawID)
			}
			policy.allowedIdentifiers[strings.ToLower(rawID)] = struct{}{}
		}
	}

	return policy, nil
}

// ValidateCertificate enforces the configured policy against a certificate's
// DNS identifiers and rejects CSR extra extensions that override SAN (OID 2.5.29.17).
func (p *orderPolicy) ValidateCertificate(cert *certificates.Certificate) error {
	if p == nil {
		return nil
	}
	if cert == nil {
		return fmt.Errorf("%w: certificate is nil", ErrOrderPolicyDenied)
	}

	for i := range cert.CSRExtraExtensions {
		if isSubjectAltNameOID(cert.CSRExtraExtensions[i].Id) {
			return fmt.Errorf("%w: CSR extra extension overrides Subject Alternative Name (OID 2.5.29.17)", ErrOrderPolicyDenied)
		}
	}

	return p.ValidateIdentifiers(certIdentifiers(cert))
}

// ValidateOrderPayload enforces the configured policy against the exact ACME
// newOrder payload before it is transmitted to the ACME server.
func (p *orderPolicy) ValidateOrderPayload(payload *acme.NewOrderPayload) error {
	if p == nil {
		return nil
	}
	if payload == nil || len(payload.Identifiers) == 0 {
		return fmt.Errorf("%w: order contains no identifiers", ErrOrderPolicyDenied)
	}

	names := make([]string, 0, len(payload.Identifiers))
	for _, id := range payload.Identifiers {
		if id.Type != "dns" {
			return fmt.Errorf("%w: unsupported identifier type %q", ErrOrderPolicyDenied, id.Type)
		}
		names = append(names, id.Value)
	}

	return p.ValidateIdentifiers(names)
}

// ValidateIdentifiers enforces the configured policy against a slice of DNS identifiers.
func (p *orderPolicy) ValidateIdentifiers(identifiers []string) error {
	if p == nil {
		return nil
	}

	normalized, err := normalizeAndValidateIdentifiers(identifiers)
	if err != nil {
		return err
	}

	if len(p.allowedIdentifiers) > 0 {
		for _, id := range normalized {
			if _, ok := p.allowedIdentifiers[id]; !ok {
				return fmt.Errorf("%w: identifier %q is not in allowed_identifiers", ErrOrderPolicyDenied, id)
			}
		}
	}

	if len(p.allowedSets) > 0 {
		if _, ok := p.allowedSets[canonicalIdentifierSetKey(normalized)]; !ok {
			return fmt.Errorf("%w: identifier set [%s] does not match any allowed_identifier_sets entry", ErrOrderPolicyDenied, strings.Join(normalized, ", "))
		}
	}

	return nil
}

// ValidateExistingOrder ensures both the stored order identifiers and the
// certificate definition satisfy the policy and describe the exact same set
// of DNS identifiers.
func (p *orderPolicy) ValidateExistingOrder(order *Order) error {
	if p == nil {
		return nil
	}
	if order == nil {
		return fmt.Errorf("%w: order is nil", ErrOrderPolicyDenied)
	}
	if err := p.ValidateCertificate(&order.Certificate); err != nil {
		return err
	}
	return p.ValidateMatchingIdentifiers(order.DnsIdentifiers, certIdentifiers(&order.Certificate))
}

// ValidateMatchingIdentifiers enforces the policy on actualIdentifiers and
// verifies that actualIdentifiers and expectedIdentifiers form the exact same
// normalized DNS identifier set.
func (p *orderPolicy) ValidateMatchingIdentifiers(actualIdentifiers, expectedIdentifiers []string) error {
	if p == nil {
		return nil
	}

	actualNorm, err := normalizeAndValidateIdentifiers(actualIdentifiers)
	if err != nil {
		return err
	}
	expectedNorm, err := normalizeAndValidateIdentifiers(expectedIdentifiers)
	if err != nil {
		return err
	}

	if err := p.ValidateIdentifiers(actualNorm); err != nil {
		return err
	}
	if canonicalIdentifierSetKey(actualNorm) != canonicalIdentifierSetKey(expectedNorm) {
		return fmt.Errorf("%w: order identifiers [%s] do not match certificate identifiers [%s]",
			ErrOrderPolicyDenied, strings.Join(actualNorm, ", "), strings.Join(expectedNorm, ", "))
	}

	return nil
}

// ValidateCSR parses a DER-encoded CSR and verifies that it carries no non-DNS
// SANs, that its DNS names satisfy the policy, and that they exactly match
// expectedIdentifiers.
func (p *orderPolicy) ValidateCSR(csrDER []byte, expectedIdentifiers []string) error {
	if p == nil {
		return nil
	}

	csr, err := x509.ParseCertificateRequest(csrDER)
	if err != nil {
		return fmt.Errorf("%w: failed to parse CSR (%w)", ErrOrderPolicyDenied, err)
	}
	if len(csr.IPAddresses) > 0 || len(csr.EmailAddresses) > 0 || len(csr.URIs) > 0 {
		return fmt.Errorf("%w: CSR contains non-DNS subject alternative names", ErrOrderPolicyDenied)
	}

	if err := p.ValidateMatchingIdentifiers(csr.DNSNames, expectedIdentifiers); err != nil {
		return err
	}

	if csr.Subject.CommonName != "" {
		if err := p.ValidateIdentifiers(append(slices.Clone(csr.DNSNames), csr.Subject.CommonName)); err != nil {
			return err
		}
	}

	return nil
}

func normalizeAndValidateIdentifiers(identifiers []string) ([]string, error) {
	if len(identifiers) == 0 {
		return nil, fmt.Errorf("%w: order contains no identifiers", ErrOrderPolicyDenied)
	}

	seen := make(map[string]struct{}, len(identifiers))
	normalized := make([]string, 0, len(identifiers))
	for _, rawID := range identifiers {
		if !validation.DomainValid(rawID, true) {
			return nil, fmt.Errorf("%w: identifier %q is not a valid DNS identifier", ErrOrderPolicyDenied, rawID)
		}
		lowerID := strings.ToLower(rawID)
		if _, exists := seen[lowerID]; !exists {
			seen[lowerID] = struct{}{}
			normalized = append(normalized, lowerID)
		}
	}

	slices.Sort(normalized)
	return normalized, nil
}

func certIdentifiers(cert *certificates.Certificate) []string {
	if cert == nil {
		return nil
	}
	names := make([]string, 0, 1+len(cert.SubjectAltNames))
	names = append(names, cert.Subject)
	names = append(names, cert.SubjectAltNames...)
	return names
}

func canonicalIdentifierSetKey(sortedIdentifiers []string) string {
	return strings.Join(sortedIdentifiers, "\x00")
}

func isSubjectAltNameOID(oid asn1.ObjectIdentifier) bool {
	return oid.Equal(asn1.ObjectIdentifier{2, 5, 29, 17})
}
