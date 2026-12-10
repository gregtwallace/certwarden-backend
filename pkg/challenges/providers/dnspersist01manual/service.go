package dnspersist01manual

import (
	"certwarden-backend/pkg/acme"
)

// App is an interface for needed components from app (here: none)
type App any

// Service struct doesn't need to do anything for dns persist
type Service struct{}

// AcmeChallengeType returns the ACME Challenge Type this provider uses, which
// is dns-persist-01
func (service *Service) AcmeChallengeType() acme.ChallengeType {
	return acme.ChallengeTypeDnsPersist01
}

// Stop - no-op.
func (service *Service) Stop() error { return nil }

// Config is used to configure the dns-persist-01 manual provider
type Config struct {
	// if config ever has anything, remove `unsafeAddProvider` in mgr package,
	// line `cfg = new(dnspersist01manual.Config)`
}

// NewService creates a new service
func NewService(app App, cfg *Config) (*Service, error) {
	// if no config, error
	// if cfg == nil {
	// 	return nil, errServiceComponent
	// }
	service := new(Service)

	return service, nil
}

// UpdateService updates the Service to use the new config
func (service *Service) UpdateService(app App, cfg *Config) error {
	// if no config, error
	// if cfg == nil {
	// 	return errServiceComponent
	// }

	return nil
}
