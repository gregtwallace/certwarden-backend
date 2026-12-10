package orders

import (
	"certwarden-backend/pkg/acme"
	"time"
)

// this relates to the order's issued certificate, not to be conflated with the 'certificates'
// package

// CertPayload is the data to store for an issued certificate
type CertPayload struct {
	AcmeCert    Cert
	RenewalInfo *RenewalInfo
	UpdatedAt   time.Time
}

// Cert is an interface to get relevant certificate data
// TODO: Get rid of this.
type Cert interface {
	PEM() string
	NotBefore() time.Time
	NotAfter() time.Time
	ChainRootCN() string
}

// savePemChain calls a func to determine the valid from and to dates for the issued pem chain
// and then saves the pem chain and valid dates to storage
func (j *orderFulfillJob) saveAcmeCert(orderId int, cert *acme.Certificate, acmeARI *acme.ACMERenewalInfo) (err error) {
	// if acme ARI is available, use it, else make a sane default
	var ari *RenewalInfo
	if acmeARI != nil {
		ari = &RenewalInfo{
			SuggestedWindow: struct {
				Start time.Time "json:\"start\""
				End   time.Time "json:\"end\""
			}{
				Start: acmeARI.SuggestedWindow.Start,
				End:   acmeARI.SuggestedWindow.End,
			},
			ExplanationURL: acmeARI.ExplanationURL,
			RetryAfter:     &acmeARI.RetryAfter,
		}
	} else {
		ari = MakeRenewalInfo(cert.NotBefore(), cert.NotAfter())
	}

	// payload to save
	payload := &CertPayload{
		AcmeCert:    cert,
		RenewalInfo: ari,
		UpdatedAt:   time.Now(),
	}

	// save to storage
	err = j.service.storage.PutOrderPemData(orderId, payload)
	if err != nil {
		return err
	}

	return nil
}
