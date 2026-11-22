package errs

import kerr "github.com/go-kratos/kratos/v3/errors"

const (
	ReasonInvalidArgument        = "INVALID_ARGUMENT"
	ReasonInvalidAlert           = "INVALID_ALERT"
	ReasonQueryBudgetExceeded    = "QUERY_BUDGET_EXCEEDED"
	ReasonUnauthenticated        = "UNAUTHENTICATED"
	ReasonForbiddenCase          = "FORBIDDEN_CASE"
	ReasonRoleRequired           = "ROLE_REQUIRED"
	ReasonFourEyesViolation      = "FOUR_EYES_VIOLATION"
	ReasonCaseNotFound           = "CASE_NOT_FOUND"
	ReasonHitNotFound            = "HIT_NOT_FOUND"
	ReasonCaseVersionConflict    = "CASE_VERSION_CONFLICT"
	ReasonIllegalStateTransition = "ILLEGAL_STATE_TRANSITION"
	ReasonRadixUnavailable       = "RADIX_UNAVAILABLE"
	ReasonAgentUnavailable       = "AGENT_UNAVAILABLE"
	ReasonInternal               = "INTERNAL"
)

func InvalidArgument(message string) error {
	return kerr.BadRequest(ReasonInvalidArgument, message)
}

func InvalidAlert(message string) error {
	return kerr.BadRequest(ReasonInvalidAlert, message)
}

func NewInvalidAlert(message string) error {
	return kerr.BadRequest(ReasonInvalidAlert, message)
}

func QueryBudgetExceeded(message string) error {
	return kerr.BadRequest(ReasonQueryBudgetExceeded, message)
}

func Unauthenticated() error {
	return kerr.Unauthorized(ReasonUnauthenticated, "unauthenticated")
}

func ForbiddenCase() error {
	return kerr.Forbidden(ReasonForbiddenCase, "forbidden")
}

func RoleRequired() error {
	return kerr.Forbidden(ReasonRoleRequired, "role required")
}

func FourEyesViolation() error {
	return kerr.Forbidden(ReasonFourEyesViolation, "four eyes violation")
}

func CaseNotFound() error {
	return kerr.NotFound(ReasonCaseNotFound, "case not found")
}

func HitNotFound() error {
	return kerr.NotFound(ReasonHitNotFound, "hit not found")
}

func CaseVersionConflict() error {
	return ErrVersionConflict
}

// ErrVersionConflict is the optimistic-lock failure for a case update.
var ErrVersionConflict = kerr.Conflict(ReasonCaseVersionConflict, "case version conflict")

func RadixUnavailable() error {
	return kerr.ServiceUnavailable(ReasonRadixUnavailable, "radix unavailable")
}

func AgentUnavailable() error {
	return kerr.ServiceUnavailable(ReasonAgentUnavailable, "agent unavailable")
}

func IllegalStateTransition() error {
	return kerr.Conflict(ReasonIllegalStateTransition, "illegal state transition")
}

func Internal() error {
	return kerr.InternalServer(ReasonInternal, "internal error")
}

// Exported error variables for easy comparison
var (
	ErrCaseNotFound           = CaseNotFound()
	ErrIllegalStateTransition = IllegalStateTransition()
	ErrAgentUnavailable       = AgentUnavailable()
)

// Reason returns the stable Kratos reason string.
func Reason(err error) string {
	if err == nil {
		return ""
	}
	return kerr.FromError(err).Reason
}
