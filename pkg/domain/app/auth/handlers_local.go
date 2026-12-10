package auth

import (
	"certwarden-backend/pkg/domain/app/auth/session_manager"
	"certwarden-backend/pkg/output"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// loginPayload is the payload client's send to login
type localLoginPayload struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// LocalPostLogin takes the loginPayload, looks up the username in storage
// and validates the password. If so, an Access Token is returned in JSON and a refresh
// token is sent in a cookie.
func (service *Service) LocalPostLogin(w http.ResponseWriter, r *http.Request) *output.JsonError {
	if !service.methodLocalEnabled() {
		return output.ErrorJsonErrNotFound(errors.New("auth: local login is not configured"))
	}

	// wrap handler to easily check err and delete cookies
	outErr := func() *output.JsonError {
		var payload localLoginPayload

		// log attempt
		service.logger.Infof("client %s: attempting login", r.RemoteAddr)

		// decode body into payload
		err := json.NewDecoder(r.Body).Decode(&payload)
		if err != nil {
			service.logger.Infof("client %s: login failed (payload error: %s)", r.RemoteAddr, err)
			return output.ErrJsonUnauthorized
		}

		// fetch the password hash from storage
		user, err := service.local.storage.GetOneUserByUsername(payload.Username)
		if err != nil {
			service.logger.Infof("client %s: login failed (bad username: %s)", r.RemoteAddr, err)
			return output.ErrJsonUnauthorized
		}

		// compare
		err = bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(payload.Password))
		if err != nil {
			service.logger.Infof("client %s: login failed (bad password: %s)", r.RemoteAddr, err)
			return output.ErrJsonUnauthorized
		}

		// user and password now verified
		// make extra func obj
		extraFuncs := &localExtraFuncs{
			dbUsername:     payload.Username,
			storageService: service.local.storage,
		}

		// make new session
		auth, err := service.sessionManager.NewSession(user.Username, session_manager.UserTypeLocal, extraFuncs)
		if err != nil {
			service.logger.Errorf("client %s: login failed (internal error: %s)", r.RemoteAddr, err)
			return output.ErrorJsonErrInternal(nil)
		}

		// return response to client
		response := &session_manager.AuthResponse{}
		response.StatusCode = http.StatusOK
		response.Message = fmt.Sprintf("user '%s' logged in", auth.UserTypeAndName())
		response.Authorization = auth

		// write response
		auth.WriteSessionCookie(w)
		err = service.output.WriteJSON(w, response)
		if err != nil {
			service.logger.Errorf("failed to write json (%s)", err)
			// detailed error is OK here because the user passed auth checks
			return output.ErrorJsonErrWriteJsonError(err)
		}

		// log success
		service.logger.Infof("client %s: user '%s' logged in", r.RemoteAddr, auth.UserTypeAndName())

		return nil
	}()

	// if err, delete session cookie and return err
	if outErr != nil {
		service.sessionManager.DeleteSessionCookie(w)
		return outErr
	}

	return nil
}

// passwordChangePayload contains the expected payload fields for
// a user changing their password
type passwordChangePayload struct {
	CurrentPassword    string `json:"current_password"`
	NewPassword        string `json:"new_password"`
	ConfirmNewPassword string `json:"confirm_new_password"`
}

// LocalChangePassword allows a user to change their password
func (service *Service) LocalChangePassword(w http.ResponseWriter, r *http.Request) *output.JsonError {
	if !service.methodLocalEnabled() {
		return output.ErrorJsonErrNotFound(errors.New("auth: change password if for local logins, which are not configured"))
	}

	// log attempt
	service.logger.Infof("client %s: attempting password change", r.RemoteAddr)

	// validate access token and get username
	auth, err := service.sessionManager.ValidateAuthHeader(r, w, "password change")
	if err != nil {
		service.logger.Infof("client %s: password change failed (bad auth header: %s)", r.RemoteAddr, err)
		return output.ErrJsonUnauthorized
	}

	// if not a local user, error
	if auth.UserType != session_manager.UserTypeLocal {
		err = fmt.Errorf("client %s: password change failed (user '%s' is not a local user)", r.RemoteAddr, auth.UserTypeAndName())
		service.logger.Info(err)
		return output.ErrorJsonErrValidationFailed(err)
	}

	// decode body into payload
	var payload passwordChangePayload
	err = json.NewDecoder(r.Body).Decode(&payload)
	if err != nil {
		err = fmt.Errorf("client %s: password change for user '%s' failed (payload error: %w)", r.RemoteAddr, auth.UserTypeAndName(), err)
		service.logger.Info(err)
		return output.ErrorJsonErrValidationFailed(err)
	}

	// fetch the password hash from storage
	user, err := service.local.storage.GetOneUserByUsername(auth.Username)
	if err != nil {
		// shouldn't be possible since header was valid
		err = fmt.Errorf("client %s: password change for user '%s' failed (bad username: %w)", r.RemoteAddr, auth.UserTypeAndName(), err)
		service.logger.Error(err)
		return output.ErrorJsonErrInternal(err)
	}

	// confirm current password is correct
	err = bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(payload.CurrentPassword))
	if err != nil {
		err = fmt.Errorf("client %s: password change for user '%s' failed (bad password: %w)", r.RemoteAddr, auth.UserTypeAndName(), err)
		service.logger.Info(err)
		return output.ErrorJsonErrValidationFailed(err)
	}

	// Auth confirmed OK

	// verify new password matches
	if payload.NewPassword != payload.ConfirmNewPassword {
		err = fmt.Errorf("client %s: password change for user '%s' failed (new password did not match confirmation)", r.RemoteAddr, auth.UserTypeAndName())
		service.logger.Info(err)
		return output.ErrorJsonErrValidationFailed(err)
	}

	// don't enforce any password requirements other than it needs to exist
	if len(payload.NewPassword) < 1 {
		err = fmt.Errorf("client %s: password change for user '%s' failed (new password not specified)", r.RemoteAddr, auth.UserTypeAndName())
		service.logger.Info(err)
		return output.ErrorJsonErrValidationFailed(err)
	}

	// generate new password hash
	newPasswordHash, err := bcrypt.GenerateFromPassword([]byte(payload.NewPassword), BcryptCost)
	if err != nil {
		err = fmt.Errorf("client %s: password change for user '%s' failed (internal error: %w)", r.RemoteAddr, auth.UserTypeAndName(), err)
		service.logger.Error(err)
		return output.ErrorJsonErrInternal(err)
	}

	// update password in storage
	userId, err := service.local.storage.PutUserPasswordHash(auth.Username, string(newPasswordHash), time.Now())
	if err != nil {
		err = fmt.Errorf("client %s: password change for user '%s' failed (storage error: %w)", r.RemoteAddr, auth.UserTypeAndName(), err)
		service.logger.Error(err)
		return output.ErrorJsonErrStorageGeneric(err)
	}

	// log success (before response since new pw already saved)
	service.logger.Infof("client %s: password change for user '%s' succeeded", r.RemoteAddr, auth.UserTypeAndName())

	// return response to client
	response := &output.JsonResponse{}
	response.StatusCode = http.StatusOK
	response.Message = fmt.Sprintf("password changed for user '%s' (id: %d)", auth.UserTypeAndName(), userId)

	err = service.output.WriteJSON(w, response)
	if err != nil {
		service.logger.Errorf("failed to write json (%s)", err)
		// detailed error is OK here because the user passed auth checks
		return output.ErrorJsonErrWriteJsonError(err)
	}

	return nil
}
