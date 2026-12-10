package helpers_test

import (
	"errors"
	"strings"
)

// testStringCompError is a special error type to check error text for a matching
// value (as opposed to a strict type match); this is useful when the exact type
// is not importable
type testStringCompError struct {
	Inner error
}

func (e testStringCompError) Error() string {
	return e.Inner.Error()
}

func (e testStringCompError) Unwrap() error {
	return e.Inner
}

// NewTestErrorStringComp wraps the provided error text in a special error type that
// will be parsed and compared when the custom ErrorsIs is called
func NewTestErrorStringComp(errText string) testStringCompError {
	return testStringCompError{Inner: errors.New(errText)}
}

// ErrorsIs is a custom implmentation of errors.Is. It behaves exactly as errors.Is unless
// the target error is of type `testStringCompError`. If the target is this custom type
// the string value of err is checked to see if it contains the string value of target and
// if so it returns true, otherwise false
func ErrorsIs(err, target error) bool {
	// check if target is our special error type and if not, just do a normal errors.Is()
	tError, isTestErrStringCmp := errors.AsType[testStringCompError](target)
	if !isTestErrStringCmp {
		return errors.Is(err, target)
	}

	// if one is nil but not the other, they are not the same, return false early
	// to avoid calls to nil value
	if (err == nil && target != nil) ||
		(err != nil && target == nil) {
		return false
	}

	// comparison is case-insensitive
	return strings.Contains(
		strings.ToLower(err.Error()),
		strings.ToLower(tError.Unwrap().Error()),
	)
}
