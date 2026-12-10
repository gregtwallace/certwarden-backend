package directory

import (
	"certwarden-backend/pkg/validation"
	"context"
	"encoding/json"
	"io"
	"math/rand/v2"
	"net/http"
	"reflect"
	"time"
)

const dirUpdateInterval = 15 * time.Minute

func (dm *DirectoryMgr) updateDirectory(ctx context.Context) {
	// acquire semaphore lock w/ context
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := dm.semHttp.Acquire(ctx, 1); err != nil {
		// parent ctx aborted or child timer ran out
		return
	}
	defer dm.semHttp.Release(1)

	// no-op if update is not due
	if !time.Now().After(dm.nextFetchAt) {
		return
	}

	// prevent immediate back-to-back fetches (which would happen on quick failures)
	dm.nextFetchAt = time.Now().Add(2 * time.Second).Add(time.Duration(rand.IntN(300)) * time.Millisecond)

	dm.logger.Debug("attempting to run update")

	// require directory be validly formatted and start with https://
	if !validation.IsValidHTTPSURL(dm.dirURI) {
		dm.logger.Error("dirURI is invalid")
		return
	}

	// fetch directory
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dm.dirURI, http.NoBody)
	if err != nil {
		dm.logger.Errorf("failed to create http request (%s)", err)
		return
	}

	resp, err := dm.httpClient.Do(req)
	if err != nil {
		dm.logger.Errorf("failed to do http request (%s)", err)
		return
	}
	defer resp.Body.Close()

	// read and parse body
	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		dm.logger.Errorf("failed to read http response (%s)", err)
		return
	}

	var fetchedDir directory
	err = json.Unmarshal(bodyBytes, &fetchedDir)
	// check for Unmarshal error
	if err != nil {
		dm.logger.Errorf("failed to unmarshal json from http response (%s)", err)
		return
	}

	// add raw response to dir for storage
	fetchedDir.raw = bodyBytes

	// check for missing URLs in response
	if fetchedDir.NewNonce == "" {
		dm.logger.Error("failed to get 'newNonce' url from response")
		return
	}

	if fetchedDir.NewAccount == "" {
		dm.logger.Error("failed to get 'newAccount' url from response")
		return
	}

	if fetchedDir.NewOrder == "" {
		dm.logger.Error("failed to get 'newOrder' url from response")
		return
	}

	if fetchedDir.RevokeCert == "" {
		dm.logger.Error("failed to get 'revokeCert' url from response")
		return
	}

	// omit NewAuthz as it MUST be omitted if server does not implement pre-authorization
	// omit KeyChange (it isn't strictly required for ACME to work and some providers may not offer it (e.g., DigiCert))

	// Only update if the fetched directory content is different than current
	if !reflect.DeepEqual(fetchedDir, dm.directoryObj) {
		dm.muData.Lock()
		dm.directoryObj = fetchedDir
		dm.muData.Unlock()

		dm.logger.Info("directory fetched and updated")
	}

	// update next update time (+ some jitter)
	dm.nextFetchAt = time.Now().Add(dirUpdateInterval).Add(time.Duration(rand.IntN(60)) * time.Second)

	dm.logger.Debugf("update job complete, next run not until after %s", dm.nextFetchAt.Format(time.RFC3339))
}
