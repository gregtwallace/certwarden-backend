package orders

import (
	"certwarden-backend/pkg/acme"
	"certwarden-backend/pkg/domain/certificates"
	"certwarden-backend/pkg/validation"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Config holds optional configuration for the orders service.
type Config struct {
	Policy PolicyConfig `yaml:"policy"`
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
	if len(identifiers) == 0 {
		return fmt.Errorf("%w: order contains no identifiers", ErrOrderPolicyDenied)
	}

	seen := make(map[string]struct{}, len(identifiers))
	normalized := make([]string, 0, len(identifiers))
	for _, rawID := range identifiers {
		if !validation.DomainValid(rawID, true) {
			return fmt.Errorf("%w: identifier %q is not a valid DNS identifier", ErrOrderPolicyDenied, rawID)
		}
		lowerID := strings.ToLower(rawID)
		if _, exists := seen[lowerID]; !exists {
			seen[lowerID] = struct{}{}
			normalized = append(normalized, lowerID)
		}
	}

	slices.Sort(normalized)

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

func (p *orderPolicy) ValidateExistingOrder(order *Order) error {
	if p == nil {
		return nil
	}
	if order == nil {
		return fmt.Errorf("%w: order is nil", ErrOrderPolicyDenied)
	}
	if err := p.ValidateIdentifiers(order.DnsIdentifiers); err != nil {
		return err
	}
	return p.ValidateIdentifiers(certIdentifiers(&order.Certificate))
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
