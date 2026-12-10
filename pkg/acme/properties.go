package acme

import (
	"encoding/json"
)

// Values related to the properties of the ACME Server / Service

// Meta

// TermsOfServiceURLCached returns the URL for where the ToS are located
func (service *Service) TermsOfServiceURLCached() string {
	return service.dir.TermsOfServiceURLCached()
}

// RequiresEABCached returns if the acme server requires External Account Binding
func (service *Service) RequiresEABCached() bool {
	return service.dir.RequiresEABCached()
}

// Raw

// RawDirectoryCached returns the ACME Service's raw directory
func (service *Service) RawDirectoryCached() json.RawMessage {
	return service.dir.RawResponseCached()
}

// Extensions

// PublishedProfilesCached returns the map of available profiles for the ACME service, or nil if
// the profiles extension is not implemented (per the directory's meta response)
func (service *Service) PublishedProfilesCached() map[string]string {
	return service.dir.ProfilesCached()
}

// ProfileIsPublishedCached returns true if the specified profileName exists in the ACME
// service's directory's meta profile map. If the profile does not exist (including if there
// is no profile map at all), false is returned.
func (service *Service) ProfileIsPublishedCached(profileName string) bool {
	return service.dir.ProfileIsPublishedCached(profileName)
}

// SupportsARIExtensionCached returns true if the ACME Service supports ARI (ACME Renewal Info) extension
func (service *Service) SupportsARIExtensionCached() bool {
	return service.dir.SupportsRenewalInfoCached()
}
