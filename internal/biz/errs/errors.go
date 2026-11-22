package errs

import "errors"

// Case errors. ErrCaseNotFound and ErrVersionConflict live in errs.go
// so callers compare one sentinel.
var (
	ErrCaseAlreadyExists = errors.New("case already exists")
	ErrInvalidCaseState  = errors.New("invalid case state")
)

// Alert errors
var (
	ErrAlertNotFound      = errors.New("alert not found")
	ErrAlertAlreadyExists = errors.New("alert already exists")
)

// Evidence errors
var (
	ErrEvidenceNotFound = errors.New("evidence not found")
)

// Graph errors
var (
	ErrNodeNotFound = errors.New("graph node not found")
	ErrEdgeNotFound = errors.New("graph edge not found")
)

// Permission errors
var (
	ErrUnauthorized      = errors.New("unauthorized")
	ErrForbidden         = errors.New("forbidden")
	ErrInvalidPermission = errors.New("invalid permission")
)

// Validation errors
var (
	ErrInvalidInput     = errors.New("invalid input")
	ErrMissingParameter = errors.New("missing required parameter")
)
