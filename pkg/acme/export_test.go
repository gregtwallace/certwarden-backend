package acme

// export unexported but only for _test
var ErrorARIIdentifierFailed = errorARIIdentifierFailed

type JSONWebKey jsonWebKey

func (accountKey *AccountKey) JWK() (jwk *jsonWebKey, err error) {
	return accountKey.jwk()
}
