package orders

import (
	"certwarden-backend/pkg/acme"
	"certwarden-backend/pkg/randomness"
	"errors"
	"net/http"
	"time"
)

// Do executes the order fulfill job
func (j *orderFulfillJob) Do(workerID int) {
	// log end of Do (regardless of outcome)
	defer j.service.logger.Infof("orders: fulfilling worker %d: order %d done", workerID, j.orderID)

	// get the relevant order from db
	order, err := j.service.storage.GetOneOrder(j.orderID)
	if err != nil {
		j.service.logger.Errorf("orders: fulfilling worker %d: error: %s", workerID, err)
		return // done, failed
	}

	// always info log ordering
	j.service.logger.Infof("orders: fulfilling worker %d: ordering order id %d (certificate name: %s, subject: %s)", workerID, order.ID, order.Certificate.Name, order.Certificate.Subject)

	// enforce order identifier policy before performing ACME authorizations or CSR finalization
	if err := j.service.orderPolicy.ValidateExistingOrder(order); err != nil {
		j.service.logger.Errorf("orders: fulfilling worker %d: blocked order %d (%s)", workerID, order.ID, err)
		if order.Expires != nil && !time.Now().Before(*order.Expires) {
			if markErr := j.service.storage.PutOrderStatusInvalid(order.ID, time.Now()); markErr != nil {
				j.service.logger.Errorf("orders: fulfilling worker %d: failed to mark expired policy-blocked order %d invalid (%s)", workerID, order.ID, markErr)
			}
		}
		return // done, blocked by policy
	}

	// update certificate timestamp after fulfiller is done
	defer func() {
		err = j.service.storage.PutCertUpdatedAt(order.Certificate.ID, time.Now())
		if err != nil {
			j.service.logger.Errorf("orders: fulfilling worker %d: update cert time error: %s", workerID, err)
		}
	}()

	// get account key
	key, err := order.Certificate.Account.AcmeAccountKey()
	if err != nil {
		j.service.logger.Errorf("orders: fulfilling worker %d: get account key error: %s", workerID, err)
		return // done, failed
	}

	// make cert CSR
	csr, err := order.Certificate.MakeCsrDer()
	if err != nil {
		j.service.logger.Errorf("orders: fulfilling worker %d: make csr error: %s", workerID, err)
		return // done, failed
	}

	// verify generated CSR identifiers match the active order policy
	if err := j.service.orderPolicy.ValidateCSR(csr, certIdentifiers(&order.Certificate)); err != nil {
		j.service.logger.Errorf("orders: fulfilling worker %d: blocked order %d CSR (%s)", workerID, order.ID, err)
		return // done, blocked by policy
	}

	// acmeOrder to hold the Order responses and to later update storage
	var acmeOrder acme.Order

	// acmeService to avoid repeated logic
	acmeService, err := j.service.acmeServerService.AcmeService(order.Certificate.Account.AcmeServer.ID)
	if err != nil {
		j.service.logger.Errorf("orders: fulfilling worker %d: select acme service error: %s", workerID, err)
		return // done, failed
	}

	// Use loop to retry order. Cap loop at 2 hours to avoid indefinite loop if something unexpected
	// occurs (e.g., somethign broken with the acme server).
	startTime := time.Now()
	timeoutLength := 2 * time.Hour

	// exponential backoff for retrying while 'processing' (no max as outer loop will handle timeout)
	bo := randomness.BackoffACME(0, j.service.shutdownContext)

fulfillLoop:
	for time.Since(startTime) <= timeoutLength {
		// Get the order (for most recent Order object and Status)
		acmeOrder, err = acmeService.GetOrder(order.Location, key)
		if err != nil {
			// if ACME returned 404, the order object is now invalid;
			// assume the ACME server deleted it and update accordingly
			// see: RFC8555 7.4 ("If the client fails to complete the required
			// actions before the "expires" time, then the server SHOULD change the
			// status of the order to "invalid" and MAY delete the order resource.")
			acmeErr := new(acme.Error)
			if errors.As(err, &acmeErr) && acmeErr.Status == http.StatusNotFound {
				err := j.service.storage.PutOrderStatusInvalid(order.ID, time.Now())
				if err != nil {
					j.service.logger.Errorf("orders: fulfilling worker %d: failed to set order '%d' to invalid status (%s)", workerID, order.ID, err)
				}
				return // done, permanent status
			}

			j.service.logger.Errorf("orders: fulfilling worker %d: get order error: %s", workerID, err)
			return // done, failed
		}

		// if order is NOT processing, reset the backoff used when in processing; this ensures
		// that any given processing phase starts with a fresh backoff as opposed to including
		// time that elapsed during other statuses that were being worked on
		if acmeOrder.Status != "processing" {
			bo.Reset()
		}

		// verify live ACME order identifiers against the active order policy before authorizing or finalizing
		if err := j.service.orderPolicy.ValidateMatchingIdentifiers(acmeOrder.Identifiers.DnsIdentifiers(), certIdentifiers(&order.Certificate)); err != nil {
			j.service.logger.Errorf("orders: fulfilling worker %d: blocked live ACME order %d (%s)", workerID, order.ID, err)
			return // done, blocked by policy
		}

		// action depends on order's current Status
		switch acmeOrder.Status {

		case "pending": // needs to be authed
			err = j.service.authorizations.FulfillAuths(acmeOrder.Authorizations, key, acmeService)
			if err != nil {
				j.service.logger.Errorf("orders: fulfilling worker %d: fulfill auths error: %s", workerID, err)
				return // done, failed
			}

		case "ready": // needs to be finalized
			// save finalized_key_id in storage (if finalize ACME cmd below fails, this will save any key change
			// upon next attempt to finalize with ACME; therefore this should always occur BEFORE the ACME finalize
			// command)
			err = j.service.storage.PutOrderFinalizedKey(order.ID, order.Certificate.Key.ID, time.Now())
			if err != nil {
				j.service.logger.Errorf("orders: fulfilling worker %d: update finalized key error: %s", workerID, err)
				return // done, failed
			}

			// finalize the order
			_, err = acmeService.FinalizeOrder(acmeOrder.Finalize, csr, key)
			if err != nil {
				j.service.logger.Errorf("orders: fulfilling worker %d: finalize order error: %s", workerID, err)
				return // done, failed
			}

			// should be valid on next check (or maybe processing - sleep a little to try and avoid 'processing')
			time.Sleep(7 * time.Second)

		case "valid": // can be downloaded - final status
			// nil check (make sure there is a cert URL)
			if acmeOrder.Certificate == nil {
				// if cert url is missing (nil), sleep a little and loop again (which will refresh order info)
				time.Sleep(7 * time.Second)
				continue
			}

			cert, err := acmeService.DownloadCertificate(*acmeOrder.Certificate, key, order.Certificate.PreferredRootCN)
			if err != nil {
				j.service.logger.Errorf("orders: fulfilling worker %d: download cert error: %s", workerID, err)
				return // done, failed
			}

			// get ari, if supported
			var acmeARI *acme.ACMERenewalInfo
			if acmeService.SupportsARIExtensionCached() {
				var err error
				acmeARI, err = acmeService.GetACMERenewalInfo(cert.PEM())
				if err != nil {
					j.service.logger.Errorf("orders: fulfilling worker %d: failed to fetch ari info for newly completed order (%s)", workerID, err)
				}
			}

			// process pem and save to storage
			err = j.saveAcmeCert(order.ID, cert, acmeARI)
			if err != nil {
				j.service.logger.Errorf("orders: fulfilling worker %d: save pem error: %s", workerID, err)
				return // done, failed
			}

			// done
			break fulfillLoop

		case "processing":
			// check if timeout will be exceeded after next BO; if so don't wait and fail now
			nextBackoffDuration := bo.NextBackOff()
			if time.Now().Add(nextBackoffDuration).After(startTime.Add(timeoutLength)) {
				break
			}

			// sleep and loop again, ACME server is working on it
			select {
			// cancel on shutdown context
			case <-j.service.shutdownContext.Done():
				j.service.logger.Errorf("orders: fulfilling worker %d: order job canceled due to shutdown", workerID)
				return

			case <-time.After(nextBackoffDuration):
				// retry after exponential backoff
			}

		case "invalid": // break, irrecoverable - final status
			j.service.logger.Infof("orders: fulfilling worker %d: order status invalid; acme error: %s", workerID, acmeOrder.Error)
			break fulfillLoop

		// Note: there is no 'expired' Status case. If the order expires it simply moves to 'invalid'.

		// should never happen
		default:
			j.service.logger.Errorf("orders: fulfilling worker %d: error: order status unknown", workerID)
			return // done, failed
		}
	}

	// did loop timeout?
	loopTimedOut := time.Since(startTime) >= timeoutLength

	// update order in storage (regardless of loop outcome)
	err = j.service.storage.PutOrderACME(makeUpdateOrderAcmePayload(order.ID, &acmeOrder))
	if err != nil {
		j.service.logger.Errorf("orders: fulfilling worker %d: update order db error: %s", workerID, err)
	}

	// if loop timed out, log error and finish
	if loopTimedOut {
		j.service.logger.Errorf("orders: fulfilling worker %d: order id %d exhausted retry loop time and terminated with status %s (certificate name: %s, subject: %s)", workerID, order.ID, acmeOrder.Status, order.Certificate.Name, order.Certificate.Subject)
		return
	}

	// if order valid, do post processing
	if acmeOrder.Status == "valid" {
		// send to post-processing queue
		if order.hasPostProcessingToDo() {
			err = j.service.postProcess(j.orderID, j.IsHighPriority())
			if err != nil {
				j.service.logger.Errorf("orders: fulfilling worker %d: failed to add post process job (%s)")
			}
		}

		// also update Server Cert (if this order was for this app)
		if j.service.serverCertificateName != nil && *j.service.serverCertificateName == order.Certificate.Name {
			err = j.service.loadHttpsCertificateFunc()
			if err != nil {
				j.service.logger.Errorf("orders: fulfilling worker %d: failed to load app's new https certificate (%s)", workerID, err)
			} else {
				j.service.logger.Debugf("orders: fulfilling worker %d: new app https certificate loaded", workerID)
			}
		}
	}

	// success
	j.service.logger.Infof("orders: fulfilling worker %d: order id %d completed with status %s (certificate name: %s, subject: %s)", workerID, order.ID, acmeOrder.Status, order.Certificate.Name, order.Certificate.Subject)

}
