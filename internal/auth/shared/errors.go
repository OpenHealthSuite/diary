package shared

import "errors"

var (
	ErrNoUserIdentification = errors.New("missing user identification")
	ErrNoAuthConfigured     = errors.New("no authentication configured: set either OPENFOODDIARY_USERID or the OPENFOODDIARY_OAUTH2_* variables")
)
