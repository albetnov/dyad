package coordination

import (
	"errors"
	"fmt"
)

// Failure carries a stable machine code and an actionable operator response.
type Failure struct {
	Code        string `json:"code"`
	Message     string `json:"message"`
	Remediation string `json:"remediation"`
}

// DescribeFailure translates coordinator errors into transport-neutral
// diagnostics without exposing SQL paths or internal database details.
func DescribeFailure(err error) Failure {
	switch {
	case errors.Is(err, ErrAcknowledgementRequired):
		return Failure{Code: "acknowledgement_required", Message: "an explicit operator confirmation is required", Remediation: "Rerun from a terminal and confirm the prompt, or pass the documented acknowledgement flag in non-interactive use."}
	case errors.Is(err, ErrBootstrapNeeded):
		return Failure{Code: "coordination_unavailable", Message: "local coordination has not been bootstrapped or needs recovery", Remediation: "Run `dyad-preview coord init` for first use or `dyad-preview coord recover` after checking that no prior worker remains."}
	case errors.Is(err, ErrUnavailable):
		return Failure{Code: "coordination_unavailable", Message: "local coordination state is missing, corrupt, or awaiting recovery", Remediation: "Inspect the current workspace, then run `dyad-preview coord recover` only after confirming no prior worker remains."}
	case errors.Is(err, ErrIdentityConflict):
		return Failure{Code: "coordination_identity_conflict", Message: "local Git identity is bound to a different repository location", Remediation: "Use `dyad-preview coord recover` to create a separate clone identity or explicitly rebind a moved repository."}
	case errors.Is(err, ErrConflict):
		return Failure{Code: "coordination_conflict", Message: "the task, lease, or document changed during this operation", Remediation: "Refresh the current workspace and lease, then retry with the current task revision."}
	case errors.Is(err, ErrLeaseRequired):
		return Failure{Code: "lease_required", Message: "a current task lease is required for this operation", Remediation: "Claim the task or use the current lease token from `dyad-preview coord status`."}
	case errors.Is(err, ErrInvalidTask):
		return Failure{Code: "invalid_document", Message: "the task or workspace does not pass current validation", Remediation: "Run `dyad-preview validate` and repair the reported source documents before guarded operations."}
	case errors.Is(err, ErrNotReady):
		return Failure{Code: "task_not_ready", Message: err.Error(), Remediation: "Complete dependencies, resolve validation diagnostics, or recover the existing lease before claiming or completing this task."}
	case errors.Is(err, ErrTransition):
		return Failure{Code: "lifecycle_invalid", Message: err.Error(), Remediation: "Use an allowed guarded transition for the task's current status."}
	default:
		return Failure{Code: "coordination_error", Message: fmt.Sprint(err), Remediation: "Inspect the current workspace and coordinator status, then retry."}
	}
}
