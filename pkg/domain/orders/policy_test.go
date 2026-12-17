package orders

import (
	"certwarden-backend/pkg/acme"
	"certwarden-backend/pkg/domain/acme_accounts"
	"certwarden-backend/pkg/domain/acme_servers"
	"certwarden-backend/pkg/domain/certificates"
	"certwarden-backend/pkg/domain/private_keys"
	"certwarden-backend/pkg/output"
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/julienschmidt/httprouter"
	"go.uber.org/zap"
	"gopkg.in/yaml.v3"
)

func TestNewOrderPolicyValidation(t *testing.T) {
	tests := []struct {
		name      string
		cfg       *PolicyConfig
		wantNil   bool
		wantError bool
	}{
		{
			name:    "nil config disables policy",
			cfg:     nil,
			wantNil: true,
		},
		{
			name:    "empty config disables policy",
			cfg:     &PolicyConfig{},
			wantNil: true,
		},
		{
			name: "valid exact identifier sets",
			cfg: &PolicyConfig{
				AllowedIdentifierSets: [][]string{
					{"Example.COM", "*.example.com", "*.app.example.com"},
					{"other.example.org"},
				},
			},
		},
		{
			name: "valid allowed identifiers",
			cfg: &PolicyConfig{
				AllowedIdentifiers: []string{"example.com", "*.example.com"},
			},
		},
		{
			name: "empty set in allowed_identifier_sets fails",
			cfg: &PolicyConfig{
				AllowedIdentifierSets: [][]string{{}},
			},
			wantError: true,
		},
		{
			name: "invalid domain in allowed_identifier_sets fails",
			cfg: &PolicyConfig{
				AllowedIdentifierSets: [][]string{{"not a domain"}},
			},
			wantError: true,
		},
		{
			name: "double wildcard in allowed_identifier_sets fails",
			cfg: &PolicyConfig{
				AllowedIdentifierSets: [][]string{{"*.*.example.com"}},
			},
			wantError: true,
		},
		{
			name: "duplicate identifier within set fails",
			cfg: &PolicyConfig{
				AllowedIdentifierSets: [][]string{{"example.com", "EXAMPLE.COM"}},
			},
			wantError: true,
		},
		{
			name: "invalid domain in allowed_identifiers fails",
			cfg: &PolicyConfig{
				AllowedIdentifiers: []string{"example.com."},
			},
			wantError: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			policy, err := newOrderPolicy(tc.cfg)
			if tc.wantError {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				if !errors.Is(err, ErrOrderPolicyInvalid) {
					t.Fatalf("expected ErrOrderPolicyInvalid, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.wantNil && policy != nil {
				t.Fatalf("expected nil policy, got %+v", policy)
			}
			if !tc.wantNil && policy == nil {
				t.Fatalf("expected non-nil policy, got nil")
			}
		})
	}
}

func TestOrderPolicyValidateOrderPayload(t *testing.T) {
	exactPolicy, err := newOrderPolicy(&PolicyConfig{
		AllowedIdentifierSets: [][]string{
			{
				"example.com",
				"*.example.com",
				"*.app.example.com",
			},
		},
	})
	if err != nil {
		t.Fatalf("failed to compile exact policy: %v", err)
	}

	listPolicy, err := newOrderPolicy(&PolicyConfig{
		AllowedIdentifiers: []string{"example.com", "*.example.com"},
	})
	if err != nil {
		t.Fatalf("failed to compile list policy: %v", err)
	}

	combinedPolicy, err := newOrderPolicy(&PolicyConfig{
		AllowedIdentifierSets: [][]string{
			{"example.com", "*.example.com"},
			{"other.example.org"},
		},
		AllowedIdentifiers: []string{"example.com", "*.example.com"},
	})
	if err != nil {
		t.Fatalf("failed to compile combined policy: %v", err)
	}

	makePayload := func(names ...string) *acme.NewOrderPayload {
		ids := make([]acme.Identifier, 0, len(names))
		for _, n := range names {
			ids = append(ids, acme.Identifier{Type: "dns", Value: n})
		}
		return &acme.NewOrderPayload{Identifiers: ids}
	}

	tests := []struct {
		name      string
		policy    *orderPolicy
		payload   *acme.NewOrderPayload
		wantError bool
	}{
		{
			name:    "nil policy allows any payload",
			policy:  nil,
			payload: makePayload("anything.example.net"),
		},
		{
			name:    "exact set matches case-insensitively and regardless of order",
			policy:  exactPolicy,
			payload: makePayload("*.APP.example.com", "EXAMPLE.com", "*.example.com"),
		},
		{
			name:      "exact set rejects extra SAN",
			policy:    exactPolicy,
			payload:   makePayload("example.com", "*.example.com", "*.app.example.com", "extra.example.com"),
			wantError: true,
		},
		{
			name:      "exact set rejects missing SAN",
			policy:    exactPolicy,
			payload:   makePayload("example.com", "*.example.com"),
			wantError: true,
		},
		{
			name:      "exact set rejects concrete subdomain when only wildcard is configured",
			policy:    exactPolicy,
			payload:   makePayload("example.com", "sub.example.com", "*.app.example.com"),
			wantError: true,
		},
		{
			name:    "allowed_identifiers allows subset",
			policy:  listPolicy,
			payload: makePayload("*.example.com"),
		},
		{
			name:      "allowed_identifiers treats wildcard literally",
			policy:    listPolicy,
			payload:   makePayload("foo.example.com"),
			wantError: true,
		},
		{
			name:      "combined policy requires both checks to pass",
			policy:    combinedPolicy,
			payload:   makePayload("other.example.org"),
			wantError: true,
		},
		{
			name:    "combined policy allows matching set in allowed_identifiers",
			policy:  combinedPolicy,
			payload: makePayload("example.com", "*.example.com"),
		},
		{
			name:      "non-dns identifier type rejected",
			policy:    listPolicy,
			payload:   &acme.NewOrderPayload{Identifiers: []acme.Identifier{{Type: "ip", Value: "192.0.2.1"}}},
			wantError: true,
		},
		{
			name:      "empty payload rejected",
			policy:    listPolicy,
			payload:   &acme.NewOrderPayload{},
			wantError: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			checkErr := tc.policy.ValidateOrderPayload(tc.payload)
			if tc.wantError {
				if checkErr == nil {
					t.Fatalf("expected policy denial, got nil")
				}
				if !errors.Is(checkErr, ErrOrderPolicyDenied) {
					t.Fatalf("expected ErrOrderPolicyDenied, got %v", checkErr)
				}
				return
			}
			if checkErr != nil {
				t.Fatalf("unexpected error: %v", checkErr)
			}
		})
	}
}

func TestOrderPolicyYAMLUnmarshal(t *testing.T) {
	rawYAML := `
orders:
  policy:
    allowed_identifier_sets:
      - - example.com
        - "*.example.com"
    allowed_identifiers:
      - example.com
      - "*.example.com"
`
	var cfg struct {
		Orders Config `yaml:"orders"`
	}
	if err := yaml.Unmarshal([]byte(rawYAML), &cfg); err != nil {
		t.Fatalf("failed to unmarshal yaml: %v", err)
	}

	policy, err := newOrderPolicy(&cfg.Orders.Policy)
	if err != nil {
		t.Fatalf("failed to compile unmarshaled policy: %v", err)
	}
	if err := policy.ValidateIdentifiers([]string{"*.example.com", "example.com"}); err != nil {
		t.Fatalf("expected identifiers to be allowed, got: %v", err)
	}
	if err := policy.ValidateIdentifiers([]string{"example.com"}); !errors.Is(err, ErrOrderPolicyDenied) {
		t.Fatalf("expected missing SAN to be denied, got: %v", err)
	}
}

type policyTestCertStorage struct {
	certificates.Storage

	cert *certificates.Certificate
}

func (s policyTestCertStorage) GetOneCertById(_ int) (*certificates.Certificate, error) {
	return s.cert, nil
}

type policyTestCertApp struct {
	logger  *zap.SugaredLogger
	output  *output.Service
	storage certificates.Storage
}

func (a policyTestCertApp) GetLogger() *zap.SugaredLogger                { return a.logger }
func (a policyTestCertApp) GetOutputter() *output.Service                { return a.output }
func (a policyTestCertApp) GetCertificatesStorage() certificates.Storage { return a.storage }
func (a policyTestCertApp) GetAcmeServerService() *acme_servers.Service {
	return &acme_servers.Service{}
}
func (a policyTestCertApp) GetKeysService() *private_keys.Service   { return &private_keys.Service{} }
func (a policyTestCertApp) GetAcctsService() *acme_accounts.Service { return &acme_accounts.Service{} }

type policyTestOrderStorage struct {
	Storage

	t                  *testing.T
	incompleteOrderID  int
	existingOrder      *Order
	postNewOrderCalled bool
}

func (s *policyTestOrderStorage) GetNewestIncompleteCertOrderId(_ int) (int, error) {
	if s.incompleteOrderID == 0 {
		return 0, sql.ErrNoRows
	}
	return s.incompleteOrderID, nil
}

func (s *policyTestOrderStorage) GetOneOrder(_ int) (*Order, error) {
	if s.existingOrder == nil {
		return nil, sql.ErrNoRows
	}
	return s.existingOrder, nil
}

func (s *policyTestOrderStorage) PostNewOrder(_ *NewOrderAcmePayload) (int, error) {
	s.postNewOrderCalled = true
	s.t.Errorf("PostNewOrder must not be called when order is denied by policy")
	return 0, errors.New("unexpected PostNewOrder call")
}

func newPolicyTestCertService(t *testing.T, cert *certificates.Certificate) *certificates.Service {
	t.Helper()
	logger := zap.NewNop().Sugar()
	outputService, err := output.NewService(workStatusOutputApp{logger: logger})
	if err != nil {
		t.Fatalf("failed to create output service: %v", err)
	}
	certSvc, err := certificates.NewService(policyTestCertApp{
		logger:  logger,
		output:  outputService,
		storage: policyTestCertStorage{cert: cert},
	})
	if err != nil {
		t.Fatalf("failed to create certificates service: %v", err)
	}
	return certSvc
}

func TestPlaceNewOrderAndFulfillBlockedBeforeACME(t *testing.T) {
	policy, err := newOrderPolicy(&PolicyConfig{
		AllowedIdentifierSets: [][]string{
			{"example.com", "*.example.com"},
		},
	})
	if err != nil {
		t.Fatalf("failed to compile policy: %v", err)
	}

	disallowedCert := &certificates.Certificate{
		ID:              1,
		Name:            "test-cert",
		Subject:         "example.com",
		SubjectAltNames: []string{"*.example.com", "extra.example.com"},
	}

	store := &policyTestOrderStorage{t: t}
	svc := &Service{
		logger:       zap.NewNop().Sugar(),
		storage:      store,
		certificates: newPolicyTestCertService(t, disallowedCert),
		// acmeServerService intentionally nil: reaching ACME would panic.
		orderPolicy: policy,
	}

	ord, outErr := svc.placeNewOrderAndFulfill(1, true)
	if ord != nil {
		t.Fatalf("expected nil order, got %+v", ord)
	}
	if outErr == nil {
		t.Fatalf("expected forbidden error, got nil")
	}
	if outErr.StatusCode != http.StatusForbidden {
		t.Fatalf("expected HTTP %d, got %d (%s)", http.StatusForbidden, outErr.StatusCode, outErr.Message)
	}
	if store.postNewOrderCalled {
		t.Fatalf("PostNewOrder should not have been called")
	}
}

func TestFulfillExistingOrderAndWorkerBlockedByPolicy(t *testing.T) {
	policy, err := newOrderPolicy(&PolicyConfig{
		AllowedIdentifierSets: [][]string{
			{"example.com", "*.example.com"},
		},
	})
	if err != nil {
		t.Fatalf("failed to compile policy: %v", err)
	}

	pendingOrder := &Order{
		ID:             42,
		Status:         "pending",
		DnsIdentifiers: []string{"example.com", "rogue.example.com"},
		Certificate: certificates.Certificate{
			ID:              1,
			Name:            "test-cert",
			Subject:         "example.com",
			SubjectAltNames: []string{"rogue.example.com"},
		},
	}

	store := &policyTestOrderStorage{
		t:                 t,
		incompleteOrderID: 42,
		existingOrder:     pendingOrder,
	}
	svc := &Service{
		logger:       zap.NewNop().Sugar(),
		storage:      store,
		certificates: newPolicyTestCertService(t, &pendingOrder.Certificate),
		// acmeServerService intentionally nil: reaching ACME would panic.
		orderPolicy: policy,
	}

	// 1. Retrying pending order via placeNewOrderAndFulfill is blocked with 403.
	ord, outErr := svc.placeNewOrderAndFulfill(1, true)
	if ord != nil || outErr == nil || outErr.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 on pending order retry, got ord=%+v err=%v", ord, outErr)
	}

	// 2. HTTP handler FulfillExistingOrder is blocked with 403.
	req := httptest.NewRequest(http.MethodPost, "/certwarden/api/v1/certificates/1/orders/42/fulfill", http.NoBody)
	ctx := context.WithValue(req.Context(), httprouter.ParamsKey, httprouter.Params{
		{Key: "certid", Value: "1"},
		{Key: "orderid", Value: "42"},
	})
	rec := httptest.NewRecorder()
	if handlerErr := svc.FulfillExistingOrder(rec, req.WithContext(ctx)); handlerErr == nil || handlerErr.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 from FulfillExistingOrder, got %v", handlerErr)
	}

	// 3. Background fulfill worker aborts cleanly without touching ACME.
	job := &orderFulfillJob{service: svc, orderID: 42}
	job.Do(0)
}
