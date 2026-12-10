package app

import (
	"bytes"
	"certwarden-backend/pkg/output"
	"certwarden-backend/pkg/randomness"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const frontendBuildDir = "./frontend_build"
const frontendEnvFile = frontendBuildDir + "/env.js"

// noncePlaceholder is the text to use in frontend to show server where to inject nonce
const noncePlaceholder = "{SERVER-CSP-NONCE}"

// setContentSecurityPolicy sets w's CSP to allow a very limited subset of content that the
// react app loads.
func setContentSecurityPolicy(w http.ResponseWriter, nonce []byte) {
	// app's security policy
	nonceString := string(nonce)
	var contentSecurityPolicy = []string{
		"default-src 'none'",
		"base-uri 'none'",
		"form-action 'none'",
		"frame-ancestors 'none'",

		// scripts
		"script-src 'self'",      // fallback csp v1
		"script-src-elem 'self'", // csp v3
		"script-src-attr 'none'", // csp v3

		// styles
		fmt.Sprintf("style-src 'self' 'nonce-%s' 'unsafe-inline'", nonceString),      // fallback csp v1, unsafe-inline is for browsers that don't support nonce
		fmt.Sprintf("style-src-elem 'self' 'nonce-%s' 'unsafe-inline'", nonceString), // csp v3, unsafe-inline is for browsers that don't support nonce
		"style-src-attr 'none'", // csp v3

		"img-src 'self'",
		"manifest-src 'self'",
		"font-src 'self'",
		"connect-src 'self'",
	}

	// make csp header value
	var csp strings.Builder
	for _, s := range contentSecurityPolicy {
		csp.WriteString(s)
		csp.WriteString("; ")
	}

	// set header (overwrites any other CSP header)
	w.Header().Set("Content-Security-Policy", csp.String())
}

// frontendFileHandler provides a handler for the frontend files
func (app *Application) frontendFileHandler(w http.ResponseWriter, r *http.Request) *output.JsonError {
	// remove the frontend URL root path (it is not used for the file path where frontend
	// is stored)
	fPathRel := strings.TrimPrefix(r.URL.Path, frontendUrlPath)

	// check file extension. if there is no extension, this is a path. always return index.html
	// for any path. react router will handle routing of the path from there.
	fExt := filepath.Ext(fPathRel)
	if fExt == "" {
		fPathRel = "/index.html"
		fExt = ".html"
	}

	// validate requested file is actually in the frontend path (i.e., block malicious payload)
	fPathAbs, err := filepath.Abs(filepath.Join(frontendBuildDir, fPathRel))
	if err != nil {
		err = fmt.Errorf("frontend: failed to get absolute path for request (%w)", err)
		app.logger.Error(err)
		return output.ErrorJsonErrInternal(err)
	}

	pathFrontendAbs, err := filepath.Abs(frontendBuildDir)
	if err != nil {
		err = fmt.Errorf("frontend: failed to get absolute path for frontend root (%w)", err)
		app.logger.Error(err)
		return output.ErrorJsonErrInternal(err)
	}

	// DO NOT REMOVE THIS CHECK -- security against path traversal
	if !strings.HasPrefix(fPathAbs, pathFrontendAbs) {
		app.logger.Errorf("frontend: failed to serve frontend file (malicious request url path? %s)", r.URL.Path)
		return output.ErrorJsonErrNotFound(errors.New(r.URL.Path))
	}

	// open requested file
	f, err := os.Open(fPathAbs)
	if err != nil {
		err = fmt.Errorf("frontend: failed to open frontend file %s (%w)", fPathRel, err)
		app.logger.Debug(err)
		return output.ErrorJsonErrNotFound(err)
	}
	defer f.Close()

	// get file info
	fInfo, err := f.Stat()
	if err != nil {
		err = fmt.Errorf("frontend: failed to stat frontend file %s (%w)", fPathRel, err)
		app.logger.Error(err)
		return output.ErrorJsonErrInternal(err)
	}

	// TODO: Remove when Vite/Emotion can properly handle this.
	// This modifies the code of the relevant module (emotion sheet) to inject the nonce from the
	// html meta tag.
	if strings.HasPrefix(fPathRel, "/assets/emotion_sheet-") && fExt == ".js" {
		// read in file to serve
		fBytes := make([]byte, fInfo.Size())
		_, err = f.Read(fBytes)
		if err != nil {
			err = fmt.Errorf("frontend: could not read frontend file %s into buffer for nonce injection (%w)", fPathRel, err)
			app.logger.Error(err)
			return output.ErrorJsonErrInternal(err)
		}

		// replace offending line of code to make it get the nonce from meta nonce
		// capture 1st, 2nd, and 3rd variable name
		// regex should cover all cases of the code, even if formatted or var names change
		// Note: Have to use this adding pattern to include all quote variants
		re := regexp.MustCompile(`,\s*([A-Za-z0-9]+)\.nonce.*!==.*void 0.*&&.*([A-Za-z0-9]+)\.setAttribute\(["'` + "`" + `]nonce["'` + "`" + `],.*([A-Za-z0-9]+)\.nonce\),`)
		// use 2nd variable name in new string
		fString := string(fBytes)
		fString = re.ReplaceAllString(fString, ",$2.setAttribute(`nonce`,document.querySelector(`meta[property='csp-nonce']`).nonce),")
		// orig:             ,e.nonce!==void 0&&t.setAttribute(`nonce`,e.nonce),
		// orig (formatted): , e.nonce !== void 0 && t.setAttribute(`nonce`, e.nonce),
		// modified:         ,t.setAttribute(`nonce`,document.querySelector('meta[property="csp-nonce"]').nonce),

		// serve modified file, and return
		http.ServeContent(w, r, fInfo.Name(), fInfo.ModTime(), strings.NewReader(fString))
		return nil
	}
	// END - TODO: Remove when Vite/Emotion can properly handle this.

	// if fExt is of an approved type, generate a nonce, do nonce injection, and set the CSP
	if fExt == ".html" {
		// generate nonce
		nonce, err := randomness.GenerateFrontendNonce()
		if err != nil {
			err = fmt.Errorf("frontend: failed to generate nonce for frontend (%w)", err)
			app.logger.Error(err)
			return output.ErrorJsonErrInternal(err)
		}

		// set CSP
		setContentSecurityPolicy(w, nonce)

		// read in file to serve
		fBytes := make([]byte, fInfo.Size())
		_, err = f.Read(fBytes)
		if err != nil {
			err = fmt.Errorf("frontend: failed to read frontend file %s into buffer for nonce injection (%w)", fPathRel, err)
			app.logger.Error(err)
			return output.ErrorJsonErrInternal(err)
		}

		// set nonce placeholders to the actual nonce value
		fBytes = bytes.ReplaceAll(fBytes, []byte(noncePlaceholder), nonce)

		// serve modified file, and return (modtime is now since nonce is always modified)
		http.ServeContent(w, r, fInfo.Name(), time.Now(), bytes.NewReader(fBytes))
		return nil
	}

	// serve file as-is if no nonce specified
	http.ServeContent(w, r, fInfo.Name(), fInfo.ModTime(), f)
	return nil
}

// redirectToFrontendHandler is a handler that redirects to the frontend app
func redirectToFrontendHandler(w http.ResponseWriter, r *http.Request) *output.JsonError {
	http.Redirect(w, r, frontendUrlPath, http.StatusPermanentRedirect)
	return nil
}

// setFrontendEnv creates the env.js file in the frontend build. This is used
// to set variables at server run time
func setFrontendEnv() error {
	// remove any old environment
	//nolint:errcheck // don't care, only care later if Create fails
	os.Remove(frontendEnvFile)

	// content of new environment file
	// api and & app on same server, so use path for api url
	envFileContent := `
	window.env = {
		API_URL: '` + apiUrlPath + `'
	};
	`

	file, err := os.Create(frontendEnvFile)
	if err != nil {
		return err
	}
	defer file.Close()

	_, err = file.WriteString(envFileContent)
	if err != nil {
		return err
	}

	return nil
}
